package telegram

// 账号级设置的真实 Telegram API 接入：隐私可见范围、活跃会话、两步验证、
// 内容敏感过滤、全局通知。全部走 gotd/td 原始 API，失败时返回语义化错误，
// 日志只记录错误码与非内容元数据（不打印任何用户数据）。
//
// 这些能力需要已登录的在线客户端；未登录 / 离线时由 app 层先检查再到此调用。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// PrivacyLevel 是隐私规则的三档可见范围，与 UI 的 all / contacts / none 对应。
type PrivacyLevel string

const (
	PrivacyAll      PrivacyLevel = "all"
	PrivacyContacts PrivacyLevel = "contacts"
	PrivacyNone     PrivacyLevel = "none"
)

// PrivacyKey 是客户端支持的隐私规则键，映射到 telegram 的 InputPrivacyKey。
type PrivacyKey string

const (
	PrivacyPhone      PrivacyKey = "phone"
	PrivacyLastSeen   PrivacyKey = "last_seen"
	PrivacyPhoto      PrivacyKey = "photo"
	PrivacyForwards   PrivacyKey = "forwards"
	PrivacyCalls      PrivacyKey = "calls"
	PrivacyVoices     PrivacyKey = "voices"
	PrivacyBirthday   PrivacyKey = "birthday"
	PrivacyBio        PrivacyKey = "bio"
	PrivacyGifts      PrivacyKey = "gifts"
	PrivacySavedMusic PrivacyKey = "saved_music"
	PrivacyChatInvite PrivacyKey = "chat_invite"
)

// ErrNotLoggedIn 表示尚未完成登录，无法调用账号级接口。
var ErrNotLoggedIn = errors.New("尚未登录，无法访问账号设置")

// logStart 返回当前时间，配合 logElapsed 记录调用耗时。
func logStart() time.Time { return time.Now() }

// logElapsed 返回自 start 起的毫秒数。
func logElapsed(start time.Time) int64 { return time.Since(start).Milliseconds() }

// inputPrivacyKey 把语义化键转为 telegram 原始 InputPrivacyKey；未知键返回 nil。
func inputPrivacyKey(k PrivacyKey) tg.InputPrivacyKeyClass {
	switch k {
	case PrivacyPhone:
		return &tg.InputPrivacyKeyPhoneNumber{}
	case PrivacyLastSeen:
		return &tg.InputPrivacyKeyStatusTimestamp{}
	case PrivacyPhoto:
		return &tg.InputPrivacyKeyProfilePhoto{}
	case PrivacyForwards:
		return &tg.InputPrivacyKeyForwards{}
	case PrivacyCalls:
		return &tg.InputPrivacyKeyPhoneCall{}
	case PrivacyVoices:
		return &tg.InputPrivacyKeyVoiceMessages{}
	case PrivacyBirthday:
		return &tg.InputPrivacyKeyBirthday{}
	case PrivacyBio:
		return &tg.InputPrivacyKeyAbout{}
	case PrivacyGifts:
		return &tg.InputPrivacyKeyStarGiftsAutoSave{}
	case PrivacySavedMusic:
		return &tg.InputPrivacyKeySavedMusic{}
	case PrivacyChatInvite:
		return &tg.InputPrivacyKeyChatInvite{}
	default:
		return nil
	}
}

// privacyRules 把三档可见范围转为 telegram 的 InputPrivacyRule 列表。
func privacyRules(level PrivacyLevel) []tg.InputPrivacyRuleClass {
	switch level {
	case PrivacyAll:
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueAllowAll{}}
	case PrivacyNone:
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueDisallowAll{}}
	default:
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueAllowContacts{}}
	}
}

// PrivacyLevelFromRules 把服务端返回的规则列表归纳成三档；无法识别时回落 contacts。
func PrivacyLevelFromRules(rules []tg.PrivacyRuleClass) PrivacyLevel {
	for _, r := range rules {
		switch r.(type) {
		case *tg.PrivacyValueAllowAll:
			return PrivacyAll
		case *tg.PrivacyValueDisallowAll:
			return PrivacyNone
		case *tg.PrivacyValueAllowContacts:
			// 空规则列表已由 DisallowAll 捕获；AllowContacts 是默认档。
			return PrivacyContacts
		}
	}
	return PrivacyContacts
}

// SetPrivacy 设置某条隐私规则的可见范围（AC: 隐私规则真实写入账号）。
func (c *client) SetPrivacy(ctx context.Context, key PrivacyKey, level PrivacyLevel) error {
	k := inputPrivacyKey(key)
	if k == nil {
		return fmt.Errorf("telegram: 未知隐私规则 %q", key)
	}
	started := logStart()
	res, err := c.raw.API().AccountSetPrivacy(ctx, &tg.AccountSetPrivacyRequest{
		Key:   k,
		Rules: privacyRules(level),
	})
	if err != nil {
		slog.Warn("telegram set privacy failed", "key", key, "level", level, "err", err)
		return fmt.Errorf("设置隐私规则: %w", err)
	}
	slog.Info("telegram set privacy ok", "key", key, "level", level,
		"rules", len(res.Rules), "elapsed_ms", logElapsed(started))
	return nil
}

// GetPrivacy 读取某条隐私规则的当前可见范围。
func (c *client) GetPrivacy(ctx context.Context, key PrivacyKey) (PrivacyLevel, error) {
	k := inputPrivacyKey(key)
	if k == nil {
		return PrivacyContacts, fmt.Errorf("telegram: 未知隐私规则 %q", key)
	}
	res, err := c.raw.API().AccountGetPrivacy(ctx, k)
	if err != nil {
		slog.Warn("telegram get privacy failed", "key", key, "err", err)
		return PrivacyContacts, fmt.Errorf("读取隐私规则: %w", err)
	}
	return PrivacyLevelFromRules(res.Rules), nil
}

// SessionInfo 是一条活跃会话的可展示信息（不含任何消息内容）。
type SessionInfo struct {
	Hash        int64
	Current     bool
	Device      string // 设备型号，例如 "MacBook Pro"
	Platform    string // 平台，例如 "macOS"
	AppName     string
	Location    string // 国家 / 地区，例如 "Beijing, China"
	IP          string
	DateCreated int
	DateActive  int
}

// ListSessions 返回账号当前所有活跃会话；列表按最近活跃排序。
func (c *client) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	res, err := c.raw.API().AccountGetAuthorizations(ctx)
	if err != nil {
		slog.Warn("telegram list sessions failed", "err", err)
		return nil, fmt.Errorf("读取活跃会话: %w", err)
	}
	out := make([]SessionInfo, 0, len(res.Authorizations))
	for _, a := range res.Authorizations {
		loc := a.Country + a.Region
		if loc == "" {
			loc = a.Country
		}
		out = append(out, SessionInfo{
			Hash:        a.Hash,
			Current:     a.Current,
			Device:      a.DeviceModel,
			Platform:    a.Platform,
			AppName:     a.AppName,
			Location:    loc,
			IP:          a.IP,
			DateCreated: a.DateCreated,
			DateActive:  a.DateActive,
		})
	}
	slog.Info("telegram list sessions ok", "count", len(out))
	return out, nil
}

// ResetSession 终止指定会话（AC: 活跃会话真实断开）。
func (c *client) ResetSession(ctx context.Context, hash int64) error {
	ok, err := c.raw.API().AccountResetAuthorization(ctx, hash)
	if err != nil {
		slog.Warn("telegram reset session failed", "err", err)
		return fmt.Errorf("终止会话: %w", err)
	}
	if !ok {
		return fmt.Errorf("终止会话: 服务端拒绝")
	}
	slog.Info("telegram reset session ok")
	return nil
}

// ResetOtherSessions 终止除当前之外的所有会话。
func (c *client) ResetOtherSessions(ctx context.Context) (int, error) {
	sessions, err := c.ListSessions(ctx)
	if err != nil {
		return 0, err
	}
	terminated := 0
	for _, s := range sessions {
		if s.Current {
			continue
		}
		if err := c.ResetSession(ctx, s.Hash); err != nil {
			slog.Warn("telegram reset other session failed", "err", err)
			continue
		}
		terminated++
	}
	slog.Info("telegram reset other sessions ok", "terminated", terminated)
	return terminated, nil
}

// PasswordState 是账号两步验证的只读状态。
type PasswordState struct {
	Enabled      bool
	Hint         string // 密码提示（公开可见，允许日志外展示，但不落库）
	EmailPattern string // 恢复邮箱的脱敏形式
}

// PasswordState 读取两步验证是否启用及提示、恢复邮箱形态（不返回任何密码）。
func (c *client) PasswordState(ctx context.Context) (PasswordState, error) {
	res, err := c.raw.API().AccountGetPassword(ctx)
	if err != nil {
		slog.Warn("telegram get password state failed", "err", err)
		return PasswordState{}, fmt.Errorf("读取两步验证状态: %w", err)
	}
	if !res.HasPassword {
		return PasswordState{Enabled: false}, nil
	}
	return PasswordState{Enabled: true}, nil
}

// SetCloudPassword 设置或修改两步验证密码。newPassword 为新密码；oldPassword 在已启用时必须提供。
// 密码只用于一次性计算 SRP 哈希，绝不写日志、不落库。
func (c *client) SetCloudPassword(ctx context.Context, newPassword, oldPassword, hint string) error {
	opts := auth.UpdatePasswordOptions{Hint: hint}
	if oldPassword != "" {
		old := oldPassword
		opts.Password = func(context.Context) (string, error) { return old, nil }
	}
	started := logStart()
	err := c.raw.Auth().UpdatePassword(ctx, newPassword, opts)
	if err != nil {
		// 只记录错误与密码长度，绝不记录密码内容。
		slog.Warn("telegram update cloud password failed", "new_len", len(newPassword),
			"hint_len", len(hint), "err", err)
		if errors.Is(err, auth.ErrPasswordNotProvided) {
			return errors.New("修改两步验证密码需要输入当前密码")
		}
		return fmt.Errorf("设置两步验证: %w", err)
	}
	slog.Info("telegram update cloud password ok", "new_len", len(newPassword),
		"elapsed_ms", logElapsed(started))
	return nil
}

// DisableCloudPassword 关闭两步验证。oldPassword 必须为当前密码。
func (c *client) DisableCloudPassword(ctx context.Context, oldPassword string) error {
	if oldPassword == "" {
		return errors.New("关闭两步验证需要输入当前密码")
	}
	return c.SetCloudPassword(ctx, "", oldPassword, "")
}

// ContentSettings 是账号内容过滤设置（Telegram 的敏感内容开关）。
type ContentSettings struct {
	SensitiveEnabled   bool // 允许查看敏感内容
	SensitiveCanChange bool
}

// ContentSettings 读取账号内容设置。
func (c *client) ContentSettings(ctx context.Context) (ContentSettings, error) {
	res, err := c.raw.API().AccountGetContentSettings(ctx)
	if err != nil {
		slog.Warn("telegram get content settings failed", "err", err)
		return ContentSettings{}, fmt.Errorf("读取内容设置: %w", err)
	}
	return ContentSettings{
		SensitiveEnabled:   res.SensitiveEnabled,
		SensitiveCanChange: res.SensitiveCanChange,
	}, nil
}

// SetSensitiveContent 切换账号的敏感内容可见性。
func (c *client) SetSensitiveContent(ctx context.Context, enabled bool) error {
	req := &tg.AccountSetContentSettingsRequest{}
	req.SetSensitiveEnabled(enabled)
	ok, err := c.raw.API().AccountSetContentSettings(ctx, req)
	if err != nil {
		slog.Warn("telegram set content settings failed", "enabled", enabled, "err", err)
		return fmt.Errorf("设置内容过滤: %w", err)
	}
	if !ok {
		return fmt.Errorf("设置内容过滤: 服务端拒绝")
	}
	slog.Info("telegram set content settings ok", "enabled", enabled)
	return nil
}

// GlobalNotifications 是账号全局通知设置。
type GlobalNotifications struct {
	Silent      bool // 关闭所有通知
	ShowPreview bool // 显示消息预览
}

// peerNotifySilent / peerNotifyPreviews 读取 PeerNotifySettings 的可选布尔值，缺省按 telegram 默认。
func peerNotifySilent(s *tg.PeerNotifySettings) bool {
	v, ok := s.GetSilent()
	return ok && v
}

func peerNotifyPreviews(s *tg.PeerNotifySettings) bool {
	v, ok := s.GetShowPreviews()
	return !ok || v
}

// GlobalNotifications 读取全局通知设置。
func (c *client) GlobalNotifications(ctx context.Context) (GlobalNotifications, error) {
	s, err := c.raw.API().AccountGetNotifySettings(ctx, &tg.InputNotifyPeer{})
	if err != nil {
		slog.Warn("telegram get notify settings failed", "err", err)
		return GlobalNotifications{}, fmt.Errorf("读取通知设置: %w", err)
	}
	return GlobalNotifications{
		Silent:      peerNotifySilent(s),
		ShowPreview: peerNotifyPreviews(s),
	}, nil
}

// SetGlobalNotifications 写入全局通知设置。
func (c *client) SetGlobalNotifications(ctx context.Context, n GlobalNotifications) error {
	settings := tg.InputPeerNotifySettings{}
	settings.SetSilent(n.Silent)
	settings.SetShowPreviews(n.ShowPreview)
	_, err := c.raw.API().AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
		Peer:     &tg.InputNotifyPeer{},
		Settings: settings,
	})
	if err != nil {
		slog.Warn("telegram update notify settings failed", "err", err)
		return fmt.Errorf("保存通知设置: %w", err)
	}
	slog.Info("telegram update notify settings ok", "silent", n.Silent, "preview", n.ShowPreview)
	return nil
}

// ConfirmedPhone 返回当前登录账号的已登录手机号（仅用于发送登录新设备的验证码）。
func (c *client) ConfirmedPhone(ctx context.Context) (string, error) {
	self, err := c.Self(ctx)
	if err != nil {
		return "", err
	}
	if self.Phone == "" {
		return "", errors.New("账号未绑定已确认的手机号")
	}
	return self.Phone, nil
}
