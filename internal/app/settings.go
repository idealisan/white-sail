package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

// OnProxyChanged 保存用户自备的代理配置（AC-19~AC-22）。
// 代理密码只在内存与 SQLite 中流转，绝不写入 view.State，也不写入日志。
func (a *App) OnProxyChanged(proxyType, addr, user, pass string) {
	start := time.Now()
	proxyType = strings.ToLower(strings.TrimSpace(proxyType))
	addr = strings.TrimSpace(addr)
	user = strings.TrimSpace(user)
	pass = strings.TrimSpace(pass)

	switch proxyType {
	case "", "none":
		proxyType, addr, user, pass = "none", "", "", ""
	case "socks5", "http":
		if addr == "" {
			slog.Warn("proxy address required", "action", "app.proxy_changed",
				"proxy_type", proxyType)
			a.setError("请填写代理地址（host:port）")
			return
		}
	default:
		slog.Warn("unsupported proxy type", "action", "app.proxy_changed", "proxy_type", proxyType)
		a.setError("不支持的代理类型，请选择 socks5、http 或无代理")
		return
	}

	settings := a.settings
	settings.ProxyType, settings.ProxyAddr = proxyType, addr
	settings.ProxyUser, settings.ProxyPass = user, pass
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail("app.proxy_changed", err, "保存代理设置失败")
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()

	a.setState(func(s *view.State) {
		s.ProxyType = settings.ProxyType
		s.ProxyAddr = settings.ProxyAddr
		s.ProxyUser = maskSecret(settings.ProxyUser)
		s.Error = "代理设置已保存，重启应用后生效"
	})
	attrs := append([]any{"action", "app.proxy_changed", "resolver", proxyResolverLabel(settings),
		"duration_ms", time.Since(start).Milliseconds()}, proxyLogAttrs(settings)...)
	slog.Info("proxy settings saved", attrs...)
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
	if screen == view.ScreenMain || screen == view.ScreenSettings {
		a.loadChats()
	}
}
