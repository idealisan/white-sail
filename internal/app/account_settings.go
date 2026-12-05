package app

// 设置页账号级操作的网络层 / 操作系统层接线（AC: 设置项不只弹框，真实写到账号与系统）。
//
//   - 隐私可见范围：写入 Telegram 账号（AccountSetPrivacy），成功后回显；
//   - 活跃会话：拉取 / 终止（AccountGetAuthorizations / AccountResetAuthorization）；
//   - 两步验证：读取状态、设置 / 关闭密码（auth.UpdatePassword，密码只走一次性 SRP）；
//   - 敏感内容开关：AccountSetContentSettings；
//   - 本地密码：写入系统钥匙串（osapi），不入 SQLite；
//   - 打开系统设置 / 发送系统通知：走 osapi，UI 不直接碰系统。
//
// 约束：所有密码、私密值都不进 State、不写日志；日志只记录 key、是否成功、耗时。

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/idealisan/white-sail/internal/osapi"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// 设置页隐私规则 key 到 telegram.PrivacyKey 的映射。
var privacyKeyMap = map[string]telegram.PrivacyKey{
	"privacy_phone":          telegram.PrivacyPhone,
	"privacy_last_seen":      telegram.PrivacyLastSeen,
	"privacy_photo":          telegram.PrivacyPhoto,
	"privacy_forwards":       telegram.PrivacyForwards,
	"privacy_calls":          telegram.PrivacyCalls,
	"privacy_voices":         telegram.PrivacyVoices,
	"privacy_birthday":       telegram.PrivacyBirthday,
	"privacy_bio":            telegram.PrivacyBio,
	"privacy_gifts":          telegram.PrivacyGifts,
	"privacy_saved_music":    telegram.PrivacySavedMusic,
	"privacy_groups_invites": telegram.PrivacyChatInvite,
}

// 本地密码在钥匙串中的服务名与账号名。
const (
	passcodeKeychainService = "com.white-sail.app"
	passcodeKeychainAccount = "local-passcode"
)

// capabilitiesView 把 osapi 能力映射成 view 层结构。
func (a *App) capabilitiesView() map[string]view.CapabilityView {
	if a.os == nil {
		return nil
	}
	out := map[string]view.CapabilityView{}
	for k, c := range a.os.Capabilities() {
		out[k] = view.CapabilityView{Available: c.Available, Reason: c.Reason}
	}
	return out
}

// OnPrivacyLevelChanged 把隐私规则写入账号；成功后才回显，失败保留旧值并提示。
func (a *App) OnPrivacyLevelChanged(key, level string) {
	pk, ok := privacyKeyMap[key]
	if !ok || strings.TrimSpace(level) == "" {
		return
	}
	a.setState(func(s *view.State) {
		if s.AccountSettings.PrivacyLevels == nil {
			s.AccountSettings.PrivacyLevels = map[string]string{}
		}
		s.AccountSettings.PrivacyBusy = key
		s.Error = ""
	})
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.clearPrivacyBusy(key)
			a.setError("无法连接账号，隐私设置暂未保存")
			slog.Warn("app privacy change no client", "action", "app.privacy_change", "key", key, "err", err)
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		if err := client.SetPrivacy(ctx, pk, telegram.PrivacyLevel(level)); err != nil {
			a.clearPrivacyBusy(key)
			a.setError("隐私设置保存失败：" + err.Error())
			slog.Warn("app privacy change failed", "action", "app.privacy_change", "key", key,
				"level", level, "err", err)
			return
		}
		a.setState(func(s *view.State) {
			if s.AccountSettings.PrivacyLevels == nil {
				s.AccountSettings.PrivacyLevels = map[string]string{}
			}
			s.AccountSettings.PrivacyLevels[key] = level
			s.AccountSettings.PrivacyBusy = ""
			s.Error = ""
		})
		a.persistSetting(key, level)
		slog.Info("app privacy change ok", "action", "app.privacy_change", "key", key, "level", level)
	}()
}

// clearPrivacyBusy 结束提交态。
func (a *App) clearPrivacyBusy(key string) {
	a.setState(func(s *view.State) {
		if s.AccountSettings.PrivacyBusy == key {
			s.AccountSettings.PrivacyBusy = ""
		}
	})
}

// OnPrivacyRefresh 拉取全部隐私规则当前生效值（离线时静默）。
func (a *App) OnPrivacyRefresh() {
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		levels := make(map[string]string, len(privacyKeyMap))
		for key, pk := range privacyKeyMap {
			lv, err := client.GetPrivacy(ctx, pk)
			if err != nil {
				continue
			}
			levels[key] = string(lv)
		}
		a.setState(func(s *view.State) {
			s.AccountSettings.PrivacyLevels = levels
		})
		slog.Info("app privacy refresh", "action", "app.privacy_refresh", "count", len(levels))
	}()
}

// OnSessionsRefresh 拉取活跃会话列表。
func (a *App) OnSessionsRefresh() {
	a.setState(func(s *view.State) { s.AccountSettings.SessionsBusy = true; s.Error = "" })
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setSessionsBusy(false)
			a.setError("无法连接账号，活跃会话暂不可用")
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		list, err := client.ListSessions(ctx)
		if err != nil {
			a.setSessionsBusy(false)
			a.setError("读取活跃会话失败：" + err.Error())
			return
		}
		rows := make([]view.SessionRow, 0, len(list))
		for _, s := range list {
			rows = append(rows, view.SessionRow{
				Hash: s.Hash, Current: s.Current, Device: s.Device, Platform: s.Platform,
				AppName: s.AppName, Location: s.Location, IP: s.IP,
				Active: formatUnixTime(s.DateActive),
			})
		}
		a.setState(func(st *view.State) {
			st.AccountSettings.Sessions = rows
			st.AccountSettings.SessionsBusy = false
			st.Error = ""
		})
		slog.Info("app sessions refresh ok", "action", "app.sessions_refresh", "count", len(rows))
	}()
}

func (a *App) setSessionsBusy(v bool) {
	a.setState(func(s *view.State) { s.AccountSettings.SessionsBusy = v })
}

// OnTerminateSession 终止单个会话（hash>0）或其它全部会话（hash==0），成功后刷新列表。
func (a *App) OnTerminateSession(hash int64) {
	a.setState(func(s *view.State) { s.AccountSettings.SessionsBusy = true; s.Error = "" })
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setSessionsBusy(false)
			a.setError("无法连接账号，无法终止会话")
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
		defer cancel()
		if hash == 0 {
			n, err := client.ResetOtherSessions(ctx)
			if err != nil {
				a.setSessionsBusy(false)
				a.setError("终止其它会话失败：" + err.Error())
				return
			}
			slog.Info("app terminate other sessions ok", "action", "app.terminate_sessions", "count", n)
		} else {
			if err := client.ResetSession(ctx, hash); err != nil {
				a.setSessionsBusy(false)
				a.setError("终止会话失败：" + err.Error())
				return
			}
			slog.Info("app terminate session ok", "action", "app.terminate_session")
		}
		a.OnSessionsRefresh()
	}()
}

// OnSetCloudPassword 设置 / 修改两步验证密码。newPassword 为空表示关闭（需提供旧密码）。
// 密码只在瞬时使用，不落库、不入日志。
func (a *App) OnSetCloudPassword(newPassword, oldPassword, hint string) {
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setError("无法连接账号，两步验证暂不可用")
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		var opErr error
		if strings.TrimSpace(newPassword) == "" {
			opErr = client.DisableCloudPassword(ctx, oldPassword)
		} else {
			opErr = client.SetCloudPassword(ctx, newPassword, oldPassword, hint)
		}
		if opErr != nil {
			a.setError("两步验证操作失败：" + opErr.Error())
			slog.Warn("app cloud password failed", "action", "app.cloud_password",
				"disable", newPassword == "", "err", opErr)
			return
		}
		state, stateErr := client.PasswordState(ctx)
		a.setState(func(s *view.State) {
			if stateErr == nil {
				s.AccountSettings.CloudPassword = view.CloudPasswordView{
					Enabled: state.Enabled, Hint: state.Hint,
				}
			}
			s.Error = ""
		})
		slog.Info("app cloud password ok", "action", "app.cloud_password", "enabled", state.Enabled)
	}()
}

// OnSetSensitiveContent 切换账号敏感内容开关。
func (a *App) OnSetSensitiveContent(enabled bool) {
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setError("无法连接账号，内容过滤暂不可用")
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		if err := client.SetSensitiveContent(ctx, enabled); err != nil {
			a.setError("内容过滤保存失败：" + err.Error())
			return
		}
		a.setState(func(s *view.State) {
			s.AccountSettings.SensitiveContent = enabled
			s.Error = ""
		})
		a.persistSetting("advanced_show_sensitive", boolString(enabled))
		slog.Info("app sensitive content ok", "action", "app.sensitive_content", "enabled", enabled)
	}()
}

// OnRefreshAccountSettings 一次性拉取账号级只读状态。
func (a *App) OnRefreshAccountSettings() {
	a.OnPrivacyRefresh()
	a.OnSessionsRefresh()
	go func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setState(func(s *view.State) { s.AccountSettings.Capabilities = a.capabilitiesView() })
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		pw, _ := client.PasswordState(ctx)
		content, _ := client.ContentSettings(ctx)
		a.setState(func(s *view.State) {
			s.AccountSettings.CloudPassword = view.CloudPasswordView{Enabled: pw.Enabled, Hint: pw.Hint}
			s.AccountSettings.SensitiveContent = content.SensitiveEnabled
			s.AccountSettings.Capabilities = a.capabilitiesView()
		})
	}()
}

// OnSaveLocalPasscode 把本地密码写入系统钥匙串，并在设置里标记已启用。
func (a *App) OnSaveLocalPasscode(secret string) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		a.setError("本地密码不能为空")
		return
	}
	if a.os == nil {
		a.setError("当前平台不支持系统钥匙串，无法保存本地密码")
		return
	}
	go func() {
		if err := a.os.KeychainSet(passcodeKeychainService, passcodeKeychainAccount, secret); err != nil {
			a.setError("保存本地密码失败：" + err.Error())
			slog.Warn("app local passcode save failed", "action", "app.local_passcode_save", "err", err)
			return
		}
		a.persistSetting("privacy_local_passcode", "on")
		a.setState(func(s *view.State) {
			if s.SettingValues == nil {
				s.SettingValues = map[string]string{}
			}
			s.SettingValues["privacy_local_passcode"] = "on"
			s.Error = ""
		})
		slog.Info("app local passcode saved", "action", "app.local_passcode_save", "len", len(secret))
	}()
}

// OnVerifyLocalPasscode 校验本地密码（用于解锁 / 修改前确认）。
func (a *App) OnVerifyLocalPasscode(secret string) bool {
	if a.os == nil {
		return false
	}
	saved, err := a.os.KeychainGet(passcodeKeychainService, passcodeKeychainAccount)
	if err != nil {
		slog.Warn("app local passcode read failed", "action", "app.local_passcode_verify", "err", err)
		return false
	}
	ok := saved != "" && saved == strings.TrimSpace(secret)
	slog.Info("app local passcode verify", "action", "app.local_passcode_verify", "ok", ok)
	return ok
}

// OnDisableLocalPasscode 删除钥匙串条目并清除启用标记。
func (a *App) OnDisableLocalPasscode() {
	go func() {
		if a.os != nil {
			if err := a.os.KeychainDelete(passcodeKeychainService, passcodeKeychainAccount); err != nil {
				a.setError("关闭本地密码失败：" + err.Error())
				return
			}
		}
		a.persistSetting("privacy_local_passcode", "")
		a.setState(func(s *view.State) {
			if s.SettingValues != nil {
				delete(s.SettingValues, "privacy_local_passcode")
			}
			s.Error = ""
		})
		slog.Info("app local passcode disabled", "action", "app.local_passcode_disable")
	}()
}

// OnOpenSystemAudioSettings 打开系统声音设置。
func (a *App) OnOpenSystemAudioSettings() {
	a.withOS("app.open_audio_settings", "打开系统音频设置", func(svc osapi.Service) error {
		return svc.OpenSystemAudioSettings()
	})
}

// OnOpenNotificationsSettings 打开本应用的系统通知设置。
func (a *App) OnOpenNotificationsSettings() {
	a.withOS("app.open_notification_settings", "打开通知设置", func(svc osapi.Service) error {
		return svc.OpenNotificationsSettings()
	})
}

// OnTestNotification 发送一条系统测试通知，验证用户已授权。
func (a *App) OnTestNotification() {
	a.withOS("app.test_notification", "发送测试通知", func(svc osapi.Service) error {
		return svc.Notify("白帆已开启系统通知", "这是一条测试通知，说明系统通知工作正常。", false)
	})
}

// OnOpenDownloadPath 在文件管理器中打开并选中下载目录。
func (a *App) OnOpenDownloadPath(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = a.defaultDownloadPath()
	}
	a.withOS("app.open_download_path", "打开下载目录", func(svc osapi.Service) error {
		return svc.RevealPath(path)
	})
}

// withOS 在主 goroutine 之外执行一个操作系统动作，失败时给出可读提示。
func (a *App) withOS(action, friendly string, fn func(osapi.Service) error) {
	svc := a.os
	if svc == nil {
		a.setError(friendly + "：当前环境不支持")
		return
	}
	go func() {
		if err := fn(svc); err != nil {
			if errors.Is(err, osapi.ErrUnsupported) {
				a.setError(friendly + "：当前平台不支持该操作")
			} else {
				a.setError(friendly + "失败：" + err.Error())
			}
			slog.Warn("app os action failed", "action", action, "err", err)
			return
		}
		a.setState(func(s *view.State) { s.Error = "" })
		slog.Info("app os action ok", "action", action)
	}()
}

// persistSetting 把单个设置键写回 domain.Settings 与 SQLite（不触发额外重绘）。
func (a *App) persistSetting(key, value string) {
	a.mu.RLock()
	settings := a.settings
	a.mu.RUnlock()
	if settings.Extras == nil {
		settings.Extras = map[string]string{}
	}
	settings.Extras[key] = value
	if err := a.st.SaveSettings(settings); err != nil {
		slog.Warn("app persist setting failed", "action", "app.persist_setting", "key", key, "err", err)
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()
}

// defaultDownloadPath 返回默认下载目录（用户下载目录下的白帆子目录）。
func (a *App) defaultDownloadPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(a.dataDir, "downloads")
	}
	return filepath.Join(home, "Downloads", "WhiteSail")
}

// formatUnixTime 把 unix 秒格式化为本地时间短格式；0 返回空串。
func formatUnixTime(sec int) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(int64(sec), 0).Format("2006-01-02 15:04")
}

// boolString 把布尔值转成 "true"/"false"。
func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
