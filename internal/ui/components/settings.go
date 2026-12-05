// Package components 把 internal/ui 的渲染拆成可复用的纯函数组件（docs/019）。
//
// 约定：组件 = func Xxx(c *ui.Context, p XxxProps)，不持有、不依赖 *App，
// 主题一律从 c.Theme() 取；跨帧可变状态（输入草稿等）不放在组件里，
// 由上层持有后经 props 传入（指针），用户意图通过 props 的 OnXxx 回调上抛。
package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// SettingsMenuEntry 是设置菜单的一个固定条目（标签 + 目标分节 + iOS 风格图标）。
type SettingsMenuEntry struct {
	Label      string
	Section    view.SettingsSection
	Group      string // 分组标题：账号 / 通用 / 高级 / 其他
	Glyph      string // 图标占位字符
	GlyphColor ui.Color
}

// SettingsMenuEntries 是设置菜单的固定条目顺序（第二列）。
var SettingsMenuEntries = []SettingsMenuEntry{
	{Label: "账号", Section: view.SettingsAccount, Group: "账号",
		Glyph: "人", GlyphColor: ui.RGB(52, 120, 246)},
	{Label: "外观", Section: view.SettingsAppearance, Group: "通用",
		Glyph: "日", GlyphColor: ui.RGB(245, 158, 11)},
	{Label: "通知", Section: view.SettingsNotifications, Group: "通用",
		Glyph: "铃", GlyphColor: ui.RGB(228, 75, 66)},
	{Label: "隐私与安全", Section: view.SettingsPrivacy, Group: "通用",
		Glyph: "锁", GlyphColor: ui.RGB(220, 38, 38)},
	{Label: "聊天设置", Section: view.SettingsChat, Group: "通用",
		Glyph: "聊", GlyphColor: ui.RGB(13, 148, 136)},
	{Label: "文件夹", Section: view.SettingsFolders, Group: "通用",
		Glyph: "夹", GlyphColor: ui.RGB(124, 58, 237)},
	{Label: "高级", Section: view.SettingsAdvanced, Group: "高级",
		Glyph: "高", GlyphColor: ui.RGB(120, 120, 128)},
	{Label: "设备与通话", Section: view.SettingsDevices, Group: "高级",
		Glyph: "设", GlyphColor: ui.RGB(10, 132, 255)},
	{Label: "省电模式", Section: view.SettingsPower, Group: "高级",
		Glyph: "电", GlyphColor: ui.RGB(234, 88, 12)},
	{Label: "Telegram API 凭据", Section: view.SettingsCredentials, Group: "高级",
		Glyph: "钥", GlyphColor: ui.RGB(120, 120, 128)},
	{Label: "网络代理", Section: view.SettingsProxy, Group: "高级",
		Glyph: "网", GlyphColor: ui.RGB(10, 132, 255)},
	{Label: "关于", Section: view.SettingsAbout, Group: "其他",
		Glyph: "i", GlyphColor: ui.RGB(120, 120, 128)},
}

// SettingsPanelProps 是第二列设置面板（SettingsPanel）的 props。
type SettingsPanelProps struct {
	Width    float32
	Section  view.SettingsSection               // 当前选中分节
	OnSelect func(section view.SettingsSection) // 点击菜单项
}

// SettingsPanel 渲染第二列设置面板：标题 + 按 iOS 设置页风格分组的菜单。
func SettingsPanel(c *ui.Context, p SettingsPanelProps) {
	t := c.Theme()
	ui.Column(c).Width(p.Width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(18, 20, 12, 20).Gap(3).Children(func() {
			ui.Text(c, "设置").FontSize(22).FontWeight(600).TextColor(t.Text)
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

// SettingsMenu 渲染设置菜单项列表：按 Group 分组，每组前有分组标题。
func SettingsMenu(c *ui.Context, p SettingsMenuProps) {
	lastGroup := ""
	for _, e := range SettingsMenuEntries {
		if e.Group != lastGroup {
			settingsSectionHeader(c, e.Group)
			lastGroup = e.Group
		}
		SettingsMenuItem(c, SettingsMenuItemProps{
			Label: e.Label, Item: e.Section, Active: p.Section,
			Glyph: e.Glyph, GlyphColor: e.GlyphColor, OnSelect: p.OnSelect,
		})
	}
}

func settingsSectionHeader(c *ui.Context, label string) {
	t := c.Theme()
	ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(t.TextMuted).
		Padding(12, 20, 6, 20)
}

// SettingsMenuItemProps 是单个设置菜单项（SettingsMenuItem）的 props。
type SettingsMenuItemProps struct {
	Label      string
	Item       view.SettingsSection
	Active     view.SettingsSection
	Glyph      string
	GlyphColor ui.Color
	OnSelect   func(section view.SettingsSection)
}

// SettingsMenuItem 渲染一个设置菜单项：整栏矩形 + 底部分隔线，左侧彩色图标，
// 中间标题，右侧箭头；选中项用主题强调色底。
func SettingsMenuItem(c *ui.Context, p SettingsMenuItemProps) {
	t := c.Theme()
	selected := p.Item == p.Active
	row := ui.Box(c).Height(46).Padding(8, 16).Cursor(ui.CursorPointer).
		Label(p.Label).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	primary := t.Text
	secondary := t.TextMuted
	if selected {
		row.Background(t.Accent)
		primary, secondary = t.AccentText, t.AccentText.Alpha(0.8)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			if p.Glyph != "" {
				ui.Box(c).Size(26, 26).Radius(7).Background(p.GlyphColor).
					AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					ui.Text(c, p.Glyph).FontSize(12).FontWeight(600).TextColor(white)
				})
			}
			ui.Text(c, p.Label).FontSize(14).TextColor(primary).Grow(1).
				MaxLines(1).Ellipsis("...")
			ui.Text(c, "›").FontSize(18).TextColor(secondary)
		})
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
	case view.SettingsPrivacy:
		return "隐私与安全"
	case view.SettingsChat:
		return "聊天设置"
	case view.SettingsFolders:
		return "文件夹"
	case view.SettingsAdvanced:
		return "高级"
	case view.SettingsDevices:
		return "设备与通话"
	case view.SettingsPower:
		return "省电模式"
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

	// SettingValues / GetSetting / SetSetting 是 docs/033 新增分组的通用设置总线。
	// 团队组件只需用 key 读写，不碰 store/state 细节（docs/034）。
	SettingValues map[string]string
	GetSetting    func(key, defaultValue string) string
	SetSetting    func(key, value string)
	OpenSubPage   func(id string) // 打开 docs/033 叶子子页面
	SubPage       string          // 当前子页面 id，空为分组主页
	CloseSubPage  func()          // 返回分组主页

	// 账号级设置（真实接入网络层 / 操作系统层）。
	Account view.AccountSettingsView

	// 账号级操作回调。
	OnPrivacyLevel       func(key, level string)
	OnPrivacyRefresh     func()
	OnSessionsRefresh    func()
	OnTerminateSession   func(hash int64)
	OnSetCloudPassword   func(newPassword, oldPassword, hint string)
	OnSetSensitive       func(enabled bool)
	OnSavePasscode       func(secret string)
	OnVerifyPasscode     func(secret string) bool
	OnDisablePasscode    func()
	OnOpenAudioSettings  func()
	OnOpenNotifySettings func()
	OnTestNotification   func()
	OnOpenDownloadPath   func(path string)

	// 账号分节
	AccountPhone, AccountPhoneFull      string
	AccountUsername, AccountDisplayName string
	ShowPhone                           bool
	OnTogglePhone                       func()
	OnLogout                            func()

	// 通知分节
	NotificationsEnabled   bool
	OnNotificationsChanged func(enabled bool)

	// 外观分节
	Theme          view.ThemeMode
	OnThemeChanged func(theme view.ThemeMode)

	// 凭据分节
	APIID, APIHash    string
	OnEditCredentials func(field string)        // field 为 api_id / api_hash
	OnSaveCredential  func(field, value string) // 就地保存单个凭据字段（弹层用）

	// 代理分节：渲染器由上层注入，与登录前代理面板共用同一实现（015 AC-44）
	ProxySection func(c *ui.Context)

	// 关于分节
	Version string
}

// SettingsContent 渲染第三列设置内容页：标题 + 当前分节内容（现 settingsContent）。
func SettingsContent(c *ui.Context, p SettingsContentProps) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		// ContentColumn：宽窗口下内容限宽居中，窄屏 stacked 占满（docs/031）。
		ContentColumn(c, ContentColumnProps{Stacked: p.Stacked, Label: "content-column", Build: func(c *ui.Context) {
			ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
				if p.Stacked && p.BackButton != nil {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						p.BackButton(c)
					})
				}
				// 子页面模式：显示返回箭头 + 叶子子页面，不渲染分组主页。
				if p.SubPage != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						subPageBackButton(c, p.CloseSubPage)
						ui.Text(c, subPageTitle(p.SubPage)).FontSize(20).FontWeight(600).TextColor(t.Text)
					})
					SettingsSubPage(c, p.SubPage, settingGroupProps(p))
					return
				}
				ui.Text(c, SettingsTitle(p.Section)).FontSize(24).FontWeight(600).TextColor(t.Text)

				switch p.Section {
				case view.SettingsAppearance:
					AppearanceSection(c, AppearanceSectionProps{
						Theme: p.Theme, OnChanged: p.OnThemeChanged,
					})
				case view.SettingsNotifications:
					NotificationsGroupSection(c, settingGroupProps(p))
				case view.SettingsCredentials:
					CredentialsSection(c, CredentialsSectionProps{
						APIID: p.APIID, APIHash: p.APIHash, OnEdit: p.OnEditCredentials,
						OnSave: p.OnSaveCredential,
					})
				case view.SettingsProxy:
					SettingsProxySection(c, p.ProxySection)
				case view.SettingsPrivacy:
					PrivacyGroupSection(c, settingGroupProps(p))
				case view.SettingsChat:
					ChatGroupSection(c, settingGroupProps(p))
				case view.SettingsFolders:
					FoldersGroupSection(c, settingGroupProps(p))
				case view.SettingsAdvanced:
					AdvancedGroupSection(c, settingGroupProps(p))
				case view.SettingsDevices:
					DevicesGroupSection(c, settingGroupProps(p))
				case view.SettingsPower:
					PowerGroupSection(c, settingGroupProps(p))
				case view.SettingsAbout:
					AboutSection(c, AboutSectionProps{Version: p.Version})
				default:
					AccountSection(c, AccountSectionProps{
						Phone: p.AccountPhone, PhoneFull: p.AccountPhoneFull,
						Username: p.AccountUsername, DisplayName: p.AccountDisplayName,
						ShowPhone: p.ShowPhone, OnTogglePhone: p.OnTogglePhone,
						OnLogout: p.OnLogout,
					})
				}
			})
		}})
	})
}

// AccountSectionProps 是「账号」分节的 props。
type AccountSectionProps struct {
	Phone, PhoneFull      string
	Username, DisplayName string
	ShowPhone             bool
	OnTogglePhone         func()
	OnLogout              func()
}

// AccountSection 渲染「账号」分节：系统设置式信息卡 + 手机号眼睛开关。
func AccountSection(c *ui.Context, p AccountSectionProps) {
	t := c.Theme()
	phone := p.Phone
	if p.ShowPhone && p.PhoneFull != "" {
		phone = p.PhoneFull
	}
	if phone == "" {
		phone = "未设置"
	}
	username := strings.TrimSpace(p.Username)
	if username == "" {
		username = strings.TrimSpace(p.DisplayName)
	}
	if username == "" {
		username = "未设置"
	}

	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "手机号", Subtitle: "登录所用号码",
			Control: func(c *ui.Context) {
				ui.Text(c, phone).FontSize(14).TextColor(c.Theme().TextMuted)
				phoneEyeToggle(c, p.ShowPhone, p.OnTogglePhone)
			},
		})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title: "用户名", Subtitle: "他人可见的标识", Trailing: username,
		})
	})

	HintSetting(c, "手机号默认隐藏，点击眼睛按钮可在本机临时显示完整号码。")

	// iOS 风格危险操作：独立的 Surface 卡片行，居中红色文字，整行可点。
	logout := ui.Row(c).Fill().Height(52).Margin(10, 0, 0, 0).Radius(10).
		Background(t.Surface).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label("退出登录")
	if logout.Hovered() {
		logout.Background(t.SurfaceHover)
	}
	logout.Children(func() {
		ui.Text(c, "退出登录").FontSize(15).TextColor(t.Danger)
	})
	// 退出登录需二次确认：误触会清除本机登录态且不可撤销（审计报告 A3）。
	confirmOpen := ui.Local(logout, "logout-confirm", func() bool { return false })
	if logout.Clicked() && p.OnLogout != nil {
		*confirmOpen = true
	}
	ui.Modal(c, confirmOpen, func() {
		ui.Column(c).Width(360).Gap(14).Children(func() {
			ui.Text(c, "退出登录").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "退出后本机的登录状态将被清除，重新使用需要再次登录。").FontSize(13).TextColor(t.TextMuted)
			ui.Row(c).Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "取消").Label("logout-cancel").Clicked() {
					*confirmOpen = false
				}
				if ui.Button(c, "退出登录").Label("logout-confirm-button").Clicked() {
					*confirmOpen = false
					p.OnLogout()
				}
			})
		})
	})
}

// eyeOpenSVG / eyeClosedSVG 是 iOS 风格的眼睛图标（Feather 线框，等比 currentColor）。
// 闭眼在睁眼基础上加一条斜线，语义清晰、与系统设置图标风格一致。
var eyeOpenSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 12S5 5.5 12 5.5 22.5 12 22.5 12 19 18.5 12 18.5 1.5 12 1.5 12z"/><circle cx="12" cy="12" r="3"/></svg>`))
var eyeClosedSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 12S5 5.5 12 5.5c2.2 0 4.1.7 5.7 1.8M22.5 12S19 18.5 12 18.5c-2.2 0-4.1-.7-5.7-1.8"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/><path d="M3 3l18 18"/></svg>`))

// phoneEyeToggle 是手机号右侧的眼睛按钮：无边框、透明底，就是一个图标，
// 点击切换显示/隐藏完整手机号。默认闭眼（隐藏）。
func phoneEyeToggle(c *ui.Context, visible bool, onToggle func()) {
	t := c.Theme()
	button := ui.Box(c).Size(28, 28).Radius(6).Cursor(ui.CursorPointer).
		Label("显示或隐藏完整手机号").AlignItems(ui.Center).Justify(ui.Center)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		icon := eyeClosedSVG
		if visible {
			icon = eyeOpenSVG
		}
		ui.Icon(c, icon).Size(18, 18).TextColor(t.TextMuted)
	})
	if button.Clicked() && onToggle != nil {
		onToggle()
	}
}

// AppearanceSectionProps 是「外观」分节的 props。
type AppearanceSectionProps struct {
	Theme     view.ThemeMode
	OnChanged func(theme view.ThemeMode)
}

// AppearanceSection 渲染「外观」分节。
// 用 ChoiceSetting（多选一：Segmented）接真实主题状态，切换经 OnChanged 上抛写 SQLite。
func AppearanceSection(c *ui.Context, p AppearanceSectionProps) {
	sel := 0 // 0 浅色 / 1 深色 / 2 跟随系统
	switch p.Theme {
	case view.ThemeDark:
		sel = 1
	case view.ThemeSystem:
		sel = 2
	}
	settingsCard(c, func() {
		ChoiceSetting(c, ChoiceSettingProps{
			Title:    "主题模式",
			Subtitle: "选择界面外观",
			Options:  []string{"浅色", "深色", "跟随系统"},
			Selected: &sel,
			OnChanged: func(i int) {
				if p.OnChanged == nil {
					return
				}
				switch i {
				case 1:
					p.OnChanged(view.ThemeDark)
				case 2:
					p.OnChanged(view.ThemeSystem)
				default:
					p.OnChanged(view.ThemeLight)
				}
			},
		})
	})
	HintSetting(c, "跟随系统时，界面配色将自动适配系统外观。")
}

// NotificationsSectionProps 是「通知」分节的 props。
type NotificationsSectionProps struct {
	Enabled   bool
	OnChanged func(enabled bool)
}

// NotificationsSection 渲染「通知」分节（现 settingsNotifications）。
// 用统一的 SwitchSetting 条目：标题 + 说明 + Switch；值经 props 持有并上抛。
func NotificationsSection(c *ui.Context, p NotificationsSectionProps) {
	enabled := p.Enabled
	settingsCard(c, func() {
		SwitchSetting(c, SwitchSettingProps{
			Title:    "系统通知",
			Subtitle: "接收新消息的桌面提醒",
			Value:    &enabled,
			OnChanged: func(on bool) {
				if p.OnChanged != nil {
					p.OnChanged(on)
				}
			},
		})
	})
}

// CredentialsSectionProps 是「Telegram API 凭据」分节的 props。
type CredentialsSectionProps struct {
	APIID, APIHash string
	OnEdit         func(field string)        // field 为 api_id / api_hash
	OnSave         func(field, value string) // 就地保存单个凭据字段
}

// CredentialsSection 渲染「凭据」分节。
// iOS 风格：右侧「›」箭头，整行可点，点击弹出 Modal 编辑层（不用「修改」按钮）。
func CredentialsSection(c *ui.Context, p CredentialsSectionProps) {
	settingsCard(c, func() {
		DetailSetting(c, DetailSettingProps{
			Title: "api_id", Subtitle: "Telegram 应用标识",
			Value: p.APIID, ValueLabel: "value-api_id", Placeholder: "输入 api_id",
			Validate: func(v string) string {
				n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
				if err != nil || n <= 0 {
					return "api_id 必须是正整数"
				}
				return ""
			},
			OnSave: func(v string) {
				if p.OnSave != nil {
					p.OnSave("api_id", strings.TrimSpace(v))
				} else if p.OnEdit != nil {
					p.OnEdit("api_id")
				}
			},
		})
		settingsCardDivider(c, 142)
		DetailSetting(c, DetailSettingProps{
			Title: "api_hash", Subtitle: "Telegram 应用密钥",
			Value: p.APIHash, ValueLabel: "value-api_hash", ValueMaxRunes: 20,
			Placeholder: "输入 api_hash",
			Validate: func(v string) string {
				if strings.TrimSpace(v) == "" {
					return "api_hash 不能为空"
				}
				return ""
			},
			OnSave: func(v string) {
				if p.OnSave != nil {
					p.OnSave("api_hash", strings.TrimSpace(v))
				} else if p.OnEdit != nil {
					p.OnEdit("api_hash")
				}
			},
		})
	})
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
	version := p.Version
	if version == "" {
		version = "v0.1.0"
	}
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{Title: "版本", Subtitle: "应用版本", Trailing: "White Sail " + version})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{Title: "数据", Subtitle: "存储位置", Trailing: "仅保存在本机 SQLite"})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{Title: "界面", Subtitle: "UI 框架", Trailing: "mygo 原生 UI"})
	})
}

// settingsCard 是 iOS 设置页式分组卡片：一行行信息，底部用细分隔线切分。
// 宽度 Fill 跟随 ContentColumn（不再固定 620），宽窗口下有上限、窄屏占满。
func settingsCard(c *ui.Context, rows func()) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Surface).Radius(10).Border(1, t.Border).
		Label("settings-card").Children(rows)
}

func settingsCardDivider(c *ui.Context, inset float32) {
	t := c.Theme()
	ui.Box(c).Height(1).Background(t.Border).Margin(0, 0, 0, inset)
}

func settingsValueRow(c *ui.Context, label, value string, trailing func()) {
	t := c.Theme()
	ui.Row(c).MinHeight(48).Padding(10, 16).AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(14).TextColor(t.Text).Width(110)
		ui.Text(c, value).FontSize(14).TextColor(t.TextMuted).Grow(1).
			MaxLines(1).Ellipsis("...")
		if trailing != nil {
			trailing()
		}
	})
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
