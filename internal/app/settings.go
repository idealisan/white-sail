package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/idealisan/white-sail/internal/view"
)

// OnThemeChanged 把主题写入 SQLite（AC-09）。
func (a *App) OnThemeChanged(theme view.ThemeMode) {
	settings := a.settings
	settings.Theme = string(theme)
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail("app.theme_changed", err, "保存主题失败")
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()
	a.setState(func(s *view.State) { s.Theme = theme; s.Error = "" })
	slog.Info("app theme changed", "action", "app.theme_changed", "theme", theme)
}

// OnNotificationsChanged 把通知开关写入 SQLite。
func (a *App) OnNotificationsChanged(enabled bool) {
	settings := a.settings
	settings.NotificationsEnabled = enabled
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail("app.notifications_changed", err, "保存通知设置失败")
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()
	a.setState(func(s *view.State) { s.NotificationsEnabled = enabled; s.Error = "" })
	slog.Info("app notifications changed", "action", "app.notifications_changed", "enabled", enabled)
}

// OnEditCredentials 进入凭据引导页；api_hash 脱敏后回显。
func (a *App) OnEditCredentials() {
	a.mu.RLock()
	id, hash := a.settings.APIID, a.settings.APIHash
	a.mu.RUnlock()
	a.setState(func(s *view.State) {
		s.Screen = view.ScreenCredentials
		s.APIID = strconv.FormatInt(id, 10)
		s.APIHash = maskSecret(hash)
		s.Error = ""
	})
}

// OnLogout 关闭客户端并清理本应用的登录 session，不删除 SQLite 缓存（AC-01 / AC-10）。
func (a *App) OnLogout() {
	start := time.Now()
	if err := a.closeClient(); err != nil {
		slog.Warn("close client on logout reported error", "action", "app.logout", "err", err)
	}
	sessionPath := filepath.Join(a.dataDir, "telegram.session")
	if err := os.Remove(sessionPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("remove telegram session failed", "action", "app.logout",
			"path", sessionPath, "err", err)
	}
	a.mu.Lock()
	a.phone, a.codeHash = "", ""
	a.mu.Unlock()
	a.setState(func(s *view.State) {
		s.Screen = view.ScreenLogin
		s.LoginStep = view.LoginPhone
		s.Connection = view.ConnectionOffline
		s.CodeSentTo = ""
		s.Account = view.Account{}
		s.Error = ""
	})
	slog.Info("app logged out", "action", "app.logout",
		"duration_ms", time.Since(start).Milliseconds())
}

// OnNavigate 切换顶层页面，凭据未配置时回到引导页。
func (a *App) OnNavigate(screen view.Screen) {
	if screen == view.ScreenCredentials {
		a.OnEditCredentials()
		return
	}
	a.mu.RLock()
	hasCredentials := a.settings.APIID > 0 && a.settings.APIHash != ""
	a.mu.RUnlock()
	if !hasCredentials {
		a.setState(func(s *view.State) {
			s.Screen = view.ScreenCredentials
			s.Error = "请先填写 Telegram API 凭据"
		})
		return
	}
	a.setState(func(s *view.State) { s.Screen = screen; s.Error = "" })
	if screen == view.ScreenMain || screen == view.ScreenSettings || screen == view.ScreenContacts {
		a.loadChats()
	}
}
