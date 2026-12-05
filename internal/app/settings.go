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
	a.setState(func(s *view.State) {
		s.Screen = screen
		s.Error = ""
		// 第四列详情层属于当前内容区，切换导航时自动收起。
		s.ChatInfoPanel = false
	})
	if screen == view.ScreenMain || screen == view.ScreenSettings || screen == view.ScreenContacts {
		a.loadChats()
	}
}

// OnSelectContact 只更新第三列的联系人详情，不自动进入会话（AC-31）。
func (a *App) OnSelectContact(id int64) {
	a.setState(func(s *view.State) {
		s.SelectedContactID = id
		s.Error = ""
	})
	slog.Info("app select contact", "action", "app.select_contact", "chat_id", id)
}

// OnSettingsSection 切换设置菜单项，只改变第三列内容（AC-32）。
func (a *App) OnSettingsSection(section view.SettingsSection) {
	a.setState(func(s *view.State) {
		s.SettingsSection = section
		s.Error = ""
	})
	slog.Info("app select settings section", "action", "app.settings_section",
		"section", section)
	if section == view.SettingsStorage {
		// 打开分节时刷新占用，避免显示过期的体积。
		a.refreshCacheSize()
	}
}

// OnOpenChatInfo 打开覆盖第三列的会话详情层（AC-33）。
func (a *App) OnOpenChatInfo() {
	a.mu.RLock()
	chatID := a.state.SelectedChatID
	a.mu.RUnlock()
	if chatID == 0 {
		return
	}
	a.setState(func(s *view.State) { s.ChatInfoPanel = true })
	slog.Info("app open chat info", "action", "app.chat_info_open", "chat_id", chatID)
}

// OnCloseChatInfo 收起会话详情层，回到原内容。
func (a *App) OnCloseChatInfo() {
	a.setState(func(s *view.State) { s.ChatInfoPanel = false })
	slog.Info("app close chat info", "action", "app.chat_info_close")
}
