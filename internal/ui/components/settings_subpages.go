package components

// 设置子页面分发（docs/033 叶子节点）。
//
// 团队在自己的文件里实现各 SubPage 组件；本文件只负责 id 到组件的路由、
// 返回按钮与标题。子页面统一用 SettingGroupProps 读写设置，通过
// OpenSubPage 可继续打开更深层子页（本轮叶子节点无更深层级）。
import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 子页面 id 常量（docs/033）。
const (
	subNotifyTypePrivate    = "notify-type-private"
	subNotifyTypeGroups     = "notify-type-groups"
	subNotifyTypeChannels   = "notify-type-channels"
	subNotifyReactions      = "notify-reactions"
	subPrivacyBlocked       = "privacy-blocked"
	subPrivacyWebsites      = "privacy-websites"
	subPrivacySessions      = "privacy-sessions"
	subPrivacyTTL           = "privacy-ttl"
	subPrivacyPasskeys      = "privacy-passkeys"
	subPrivacyCloudPass     = "privacy-cloud-password"
	subPrivacyLocalPass     = "privacy-local-passcode"
	subChatShortcuts        = "chat-shortcuts"
	subAdvancedStorage      = "advanced-storage"
	subAdvancedExperimental = "advanced-experimental"
	subAdvancedPower        = "advanced-power"
)

// subPageTitle 返回子页面标题。
func subPageTitle(id string) string {
	titles := map[string]string{
		subNotifyTypePrivate: "私聊通知", subNotifyTypeGroups: "群组通知",
		subNotifyTypeChannels: "频道通知", subNotifyReactions: "反应通知",
		subPrivacyBlocked: "屏蔽的用户", subPrivacyWebsites: "已登录的网站",
		subPrivacySessions: "活跃会话", subPrivacyTTL: "自动删除消息",
		subPrivacyPasskeys: "Passkeys", subPrivacyCloudPass: "云密码",
		subPrivacyLocalPass: "本地密码锁", subChatShortcuts: "键盘快捷键",
		subAdvancedStorage: "管理本地存储", subAdvancedExperimental: "实验性功能",
		subAdvancedPower: "省电模式",
	}
	if t, ok := titles[id]; ok {
		return t
	}
	return "设置"
}

// subPageBackButton 子页面左上角返回箭头，点击调用 onBack 返回分组主页。
func subPageBackButton(c *ui.Context, onBack func()) {
	t := c.Theme()
	b := ui.Box(c).Size(28, 28).Shrink(0).Cursor(ui.CursorPointer).Radius(6).
		AlignItems(ui.Center).Justify(ui.Center).Label("subpage-back")
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, backArrowSVG).Size(16, 16).TextColor(t.Accent)
	})
	if b.Clicked() && onBack != nil {
		onBack()
	}
}

// SettingsSubPage 根据 id 分发到团队实现的子页面组件。
func SettingsSubPage(c *ui.Context, id string, p SettingGroupProps) {
	switch {
	case strings.HasPrefix(id, "notify-type-") || id == subNotifyReactions:
		NotificationsSubPage(c, id, p)
	case strings.HasPrefix(id, "privacy-"):
		PrivacySubPage(c, id, p)
	case id == subChatShortcuts:
		ChatShortcutsSubPage(c, p)
	case id == subAdvancedPower:
		PowerSubPage(c, p)
	case strings.HasPrefix(id, "advanced-"):
		AdvancedSubPage(c, id, p)
	default:
		HintSetting(c, "子页面实现中："+id)
	}
}
