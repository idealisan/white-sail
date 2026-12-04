// Package components 把 internal/ui 的渲染拆成可复用的纯函数组件（docs/019）。
//
// 约定：组件 = func Xxx(c *ui.Context, p XxxProps)，不持有、不依赖 *App；
// 主题一律从 c.Theme() 取；跨帧可变状态（输入草稿等）不放在组件里，
// 由上层持有后经 props 传入（指针），用户意图通过 props 的 OnXxx 回调上抛。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// SettingsMenuEntry 是设置菜单的一个固定条目（标签 + 目标分节）。
type SettingsMenuEntry struct {
	Label   string
	Section view.SettingsSection
}

// SettingsMenuEntries 是设置菜单的固定条目顺序（第二列）。
var SettingsMenuEntries = []SettingsMenuEntry{
	{Label: "账号", Section: view.SettingsAccount},
	{Label: "外观", Section: view.SettingsAppearance},
	{Label: "通知", Section: view.SettingsNotifications},
	{Label: "Telegram API 凭据", Section: view.SettingsCredentials},
	{Label: "网络代理", Section: view.SettingsProxy},
	{Label: "关于", Section: view.SettingsAbout},
}

// SettingsPanelProps 是第二列设置面板（SettingsPanel）的 props。
type SettingsPanelProps struct {
	Width    float32
	Section  view.SettingsSection               // 当前选中分节
	OnSelect func(section view.SettingsSection) // 点击菜单项
}

// SettingsPanel 渲染第二列设置面板：标题 + 菜单（现 settingsPane）。
func SettingsPanel(c *ui.Context, p SettingsPanelProps) {
	t := c.Theme()
	ui.Column(c).Width(p.Width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(16, 18).Gap(3).Children(func() {
			ui.Text(c, "设置").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "选择要查看或修改的设置项").FontSize(11).TextColor(t.TextMuted)
		})
		SettingsMenu(c, SettingsMenuProps{Section: p.Section, OnSelect: p.OnSelect})
	})
}

// SettingsMenuProps 是设置菜单（SettingsMenu）的 props。
type SettingsMenuProps struct {
	Section  view.SettingsSection               // 当前选中分节
	OnSelect func(section view.SettingsSection) // 点击菜单项
}

// SettingsMenu 渲染设置菜单项列表（现 settingsPane 内的菜单列）。
func SettingsMenu(c *ui.Context, p SettingsMenuProps) {
	ui.Column(c).Padding(8, 8).Gap(2).Children(func() {
		for _, e := range SettingsMenuEntries {
			SettingsMenuItem(c, SettingsMenuItemProps{
				Label: e.Label, Item: e.Section, Active: p.Section, OnSelect: p.OnSelect,
			})
		}
	})
}

// SettingsMenuItemProps 是单个设置菜单项（SettingsMenuItem）的 props。
type SettingsMenuItemProps struct {
	Label    string
	Item     view.SettingsSection
	Active   view.SettingsSection
	OnSelect func(section view.SettingsSection)
}

// SettingsMenuItem 渲染一个设置菜单项；选中项用主题强调色底（现 settingsMenuItem）。
func SettingsMenuItem(c *ui.Context, p SettingsMenuItemProps) {
	t := c.Theme()
	selected := p.Item == p.Active
	row := ui.Box(c).Height(38).Padding(8, 12).Radius(8).Cursor(ui.CursorPointer).
		Label(p.Label)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		textColor := t.Text
		if selected {
			textColor = t.AccentText
		}
		ui.Text(c, p.Label).FontSize(13).FontWeight(600).TextColor(textColor)
	})
	if row.Clicked() && p.OnSelect != nil {
		p.OnSelect(p.Item)
	}
}

// SettingsTitle 返回分节标题（现 settingsTitle）。
func SettingsTitle(section view.SettingsSection) string {
	switch section {
	case view.SettingsAppearance:
		return "外观"
	case view.SettingsNotifications:
		return "通知"
	case view.SettingsCredentials:
		return "Telegram API 凭据"
	case view.SettingsProxy:
		return "网络代理"
	case view.SettingsAbout:
		return "关于"
	default:
		return "账号"
	}
}

// SettingsContentProps 是第三列设置内容页（SettingsContent）的 props。
// 各分节需要的数据与回调都平铺在这里，由 SettingsContent 按 Section 分支。
type SettingsContentProps struct {
	Section    view.SettingsSection
	Stacked    bool                // 窄屏覆盖页：顶部显示返回箭头（AC-39）
	BackButton func(c *ui.Context) // Stacked 时渲染返回按钮（栈式返回逻辑由上层注入）

	// 账号分节
	AccountPhone, AccountUsername string
	OnLogout                      func()

	// 通知分节
	NotificationsEnabled   bool
	OnNotificationsChanged func(enabled bool)

	// 凭据分节
	APIID, APIHash    string
	OnEditCredentials func(field string) // field 为 api_id / api_hash

	// 代理分节：渲染器由上层注入，与登录前代理面板共用同一实现（015 AC-44）
	ProxySection func(c *ui.Context)

	// 关于分节
	Version string
}

// SettingsContent 渲染第三列设置内容页：标题 + 当前分节内容（现 settingsContent）。
func SettingsContent(c *ui.Context, p SettingsContentProps) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		ui.Column(c).Fill().Padding(28, 32).Gap(12).Children(func() {
			if p.Stacked && p.BackButton != nil {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					p.BackButton(c)
				})
			}
			ui.Text(c, SettingsTitle(p.Section)).FontSize(20).FontWeight(600).TextColor(t.Text)

			switch p.Section {
			case view.SettingsAppearance:
				AppearanceSection(c)
			case view.SettingsNotifications:
				NotificationsSection(c, NotificationsSectionProps{
					Enabled: p.NotificationsEnabled, OnChanged: p.OnNotificationsChanged,
				})
			case view.SettingsCredentials:
				CredentialsSection(c, CredentialsSectionProps{
					APIID: p.APIID, APIHash: p.APIHash, OnEdit: p.OnEditCredentials,
				})
			case view.SettingsProxy:
				SettingsProxySection(c, p.ProxySection)
			case view.SettingsAbout:
				AboutSection(c, AboutSectionProps{Version: p.Version})
			default:
				AccountSection(c, AccountSectionProps{
					Phone: p.AccountPhone, Username: p.AccountUsername, OnLogout: p.OnLogout,
				})
			}
		})
	})
}

// AccountSectionProps 是「账号」分节的 props。
type AccountSectionProps struct {
	Phone, Username string
	OnLogout        func()
}

// AccountSection 渲染「账号」分节（现 settingsAccount）。
func AccountSection(c *ui.Context, p AccountSectionProps) {
	SettingRow(c, SettingRowProps{Label: "手机号", Value: p.Phone})
	SettingRow(c, SettingRowProps{Label: "用户名", Value: p.Username})
	if ui.Button(c, "退出登录").Margin(6, 0, 0, 0).Clicked() && p.OnLogout != nil {
		p.OnLogout()
	}
}

// AppearanceSection 渲染「外观」分节（现 settingsAppearance，纯展示）。
func AppearanceSection(c *ui.Context) {
	t := c.Theme()
	SettingRow(c, SettingRowProps{Label: "主题", Value: "跟随系统"})
	ui.Text(c, "浅色 / 深色外观由系统设置决定。").
		FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
}

// NotificationsSectionProps 是「通知」分节的 props。
type NotificationsSectionProps struct {
	Enabled   bool
	OnChanged func(enabled bool)
}

// NotificationsSection 渲染「通知」分节（现 settingsNotifications）。
// 复选框的值在组件内复制一份（与原实现一致），变化时通过 OnChanged 上抛。
func NotificationsSection(c *ui.Context, p NotificationsSectionProps) {
	notify := p.Enabled
	ui.Checkbox(c, &notify, "允许新消息系统通知").OnChange(func() {
		if p.OnChanged != nil {
			p.OnChanged(notify)
		}
	})
}

// CredentialsSectionProps 是「Telegram API 凭据」分节的 props。
type CredentialsSectionProps struct {
	APIID, APIHash string
	OnEdit         func(field string) // field 为 api_id / api_hash
}

// CredentialsSection 渲染「凭据」分节（现 settingsCredentials）。
func CredentialsSection(c *ui.Context, p CredentialsSectionProps) {
	onEdit := func(field string) func() {
		if p.OnEdit == nil {
			return nil
		}
		return func() { p.OnEdit(field) }
	}
	SettingRow(c, SettingRowProps{Label: "api_id", Value: p.APIID, OnEdit: onEdit("api_id")})
	SettingRow(c, SettingRowProps{Label: "api_hash", Value: p.APIHash, OnEdit: onEdit("api_hash")})
}

// SettingsProxySection 渲染「网络代理」分节：直接调用上层注入的渲染器（现 settingsProxy）。
// 登录前面板与设置页共用同一套代理区实现（015 AC-44），这里只做包装，
// 不改变渲染器的调用方式。（命名避开 proxy.go 的 ProxySection 组件）
func SettingsProxySection(c *ui.Context, render func(c *ui.Context)) {
	if render != nil {
		render(c)
	}
}

// AboutSectionProps 是「关于」分节的 props。
type AboutSectionProps struct {
	Version string
}

// AboutSection 渲染「关于」分节（现 settingsAbout）。
func AboutSection(c *ui.Context, p AboutSectionProps) {
	t := c.Theme()
	version := p.Version
	if version == "" {
		version = "v0.1.0"
	}
	ui.Text(c, "White Sail "+version).FontSize(13).TextColor(t.Text)
	ui.Text(c, "基于 mygo 原生 UI；设置与缓存仅保存在本机 SQLite。").
		FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
}

// SettingRowProps 是设置行（SettingRow）的 props；OnEdit 非空时行尾带「修改」按钮。
type SettingRowProps struct {
	Label, Value string
	OnEdit       func()
}

// SettingRow 渲染一行「标签 + 值」（现 settingRow）；
// OnEdit 非空时渲染为带「修改」按钮的行（现 settingRowWithEdit）。
func SettingRow(c *ui.Context, p SettingRowProps) {
	t := c.Theme()
	if p.OnEdit == nil {
		ui.Row(c).Gap(16).Children(func() {
			ui.Text(c, p.Label).FontSize(13).TextColor(t.TextMuted).Width(90)
			ui.Text(c, p.Value).FontSize(13).TextColor(t.Text)
		})
		return
	}
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, p.Label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, p.Value).FontSize(13).TextColor(t.Text).Grow(1)
		if ui.Button(c, "修改").Clicked() {
			p.OnEdit()
		}
	})
}
