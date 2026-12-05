// Package components 把 internal/ui 的渲染拆成可复用的纯函数组件（docs/019）。
//
// 约定：组件 = func Xxx(c *ui.Context, p XxxProps)，不持有、不依赖 *App，
// 主题一律从 c.Theme() 取；跨帧可变状态（输入草稿等）不放在组件里，
// 由上层持有后经 props 传入（指针），用户意图通过 props 的 OnXxx 回调上抛。
package components

import (
	"fmt"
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
	{Label: "存储与缓存", Section: view.SettingsStorage, Group: "通用",
		Glyph: "存", GlyphColor: ui.RGB(88, 86, 214)},
	{Label: "通知", Section: view.SettingsNotifications, Group: "通用",
		Glyph: "铃", GlyphColor: ui.RGB(228, 75, 66)},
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
	case view.SettingsCredentials:
		return "Telegram API 凭据"
	case view.SettingsProxy:
		return "网络代理"
	case view.SettingsStorage:
		return "存储与缓存"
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
	AccountPhone, AccountPhoneFull      string
	AccountUsername, AccountDisplayName string
	ShowPhone                           bool
	OnTogglePhone                       func()
	OnLogout                            func()

	// 通知分节
	NotificationsEnabled   bool
	OnNotificationsChanged func(enabled bool)

	// 凭据分节
	APIID, APIHash    string
	OnEditCredentials func(field string) // field 为 api_id / api_hash

	// 代理分节：渲染器由上层注入，与登录前代理面板共用同一实现（015 AC-44）
	ProxySection func(c *ui.Context)

	// 存储与缓存分节（docs/026 §8）：Bytes 为当前占用，LimitBytes 为 0 时用默认上限。
	CacheBytes          int64
	CacheLimitBytes     int64
	OnCacheLimitChanged func(limitBytes int64)
	OnClearCache        func()

	// 关于分节
	Version string
}

// SettingsContent 渲染第三列设置内容页：标题 + 当前分节内容（现 settingsContent）。
func SettingsContent(c *ui.Context, p SettingsContentProps) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
			if p.Stacked && p.BackButton != nil {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					p.BackButton(c)
				})
			}
			ui.Text(c, SettingsTitle(p.Section)).FontSize(24).FontWeight(600).TextColor(t.Text)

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
			case view.SettingsStorage:
				StorageSection(c, StorageSectionProps{
					Bytes: p.CacheBytes, LimitBytes: p.CacheLimitBytes,
					OnLimitChanged: p.OnCacheLimitChanged, OnClear: p.OnClearCache,
				})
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
		settingsValueRow(c, "手机号", phone, func() {
			phoneEyeToggle(c, p.ShowPhone, p.OnTogglePhone)
		})
		settingsCardDivider(c, 142)
		settingsValueRow(c, "用户名", username, nil)
	})

	t := c.Theme()
	ui.Text(c, "手机号默认隐藏，点击眼睛按钮可在本机临时显示完整号码。").
		FontSize(12).TextColor(t.TextMuted)
	if ui.Button(c, "退出登录").Margin(6, 0, 0, 0).Clicked() && p.OnLogout != nil {
		p.OnLogout()
	}
}

// phoneEyeToggle 是手机号右侧的眼睛按钮：默认闭眼，点击切换显示/隐藏。
//
// 关键：mygo 只有在元素有子节点时才会执行 Draw 回调；纯 Draw 的 Box 不会
// 绘制任何东西，看起来就像按钮不存在。这里放一个透明占位子节点，
// 同时给按钮一个低对比度底和明确边框，确保在系统设置卡片里肉眼可见。
func phoneEyeToggle(c *ui.Context, visible bool, onToggle func()) {
	t := c.Theme()
	button := ui.Box(c).Size(30, 26).Radius(6).Cursor(ui.CursorPointer).
		Label("显示或隐藏完整手机号").AlignItems(ui.Center).Justify(ui.Center).
		BorderWidth(1).BorderColor(t.Border)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	} else {
		button.Background(t.Background)
	}
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		ink := t.Text
		var eye ui.Path
		eye.MoveTo(cx-9, cy).
			QuadTo(cx, cy-6.5, cx+9, cy).
			QuadTo(cx, cy+6.5, cx-9, cy)
		p.StrokePath(&eye, 1.6, ink)
		var pupil ui.Path
		pupil.MoveTo(cx, cy-3.2).
			QuadTo(cx+3.2, cy, cx, cy+3.2).
			QuadTo(cx-3.2, cy, cx, cy-3.2)
		p.FillPath(&pupil, ink)
		if !visible {
			var slash ui.Path
			slash.MoveTo(cx-9, cy+7).LineTo(cx+9, cy-7)
			p.StrokePath(&slash, 1.6, ink)
		}
	})
	// 透明占位子节点：让 mygo 执行上面的 Draw 回调。
	button.Children(func() {
		ui.Box(c).Size(1, 1).Background(ui.RGBA(0, 0, 0, 0))
	})
	if button.Clicked() && onToggle != nil {
		onToggle()
	}
}

// AppearanceSection 渲染「外观」分节（现 settingsAppearance，纯展示）。
func AppearanceSection(c *ui.Context) {
	t := c.Theme()
	settingsCard(c, func() {
		settingsValueRow(c, "主题", "跟随系统", nil)
	})
	ui.Text(c, "浅色 / 深色外观由系统设置决定，界面配色会自动适配。").
		FontSize(12).TextColor(t.TextMuted)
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
	settingsCard(c, func() {
		ui.Row(c).MinHeight(48).Padding(10, 16).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c, &notify, "允许新消息系统通知").OnChange(func() {
				if p.OnChanged != nil {
					p.OnChanged(notify)
				}
			})
		})
	})
}

// CredentialsSectionProps 是「Telegram API 凭据」分节的 props。
type CredentialsSectionProps struct {
	APIID, APIHash string
	OnEdit         func(field string) // field 为 api_id / api_hash
}

// CredentialsSection 渲染「凭据」分节（现 settingsCredentials）。
func CredentialsSection(c *ui.Context, p CredentialsSectionProps) {
	editButton := func(field string) {
		if ui.Button(c, "修改").Clicked() && p.OnEdit != nil {
			p.OnEdit(field)
		}
	}
	settingsCard(c, func() {
		settingsValueRow(c, "api_id", p.APIID, func() { editButton("api_id") })
		settingsCardDivider(c, 142)
		settingsValueRow(c, "api_hash", p.APIHash, func() { editButton("api_hash") })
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
		settingsValueRow(c, "版本", "White Sail "+version, nil)
		settingsCardDivider(c, 142)
		settingsValueRow(c, "数据", "仅保存在本机 SQLite", nil)
		settingsCardDivider(c, 142)
		settingsValueRow(c, "界面", "mygo 原生 UI", nil)
	})
}

// StorageSectionProps 是「存储与缓存」分节的 props（docs/026 §8.2）。
type StorageSectionProps struct {
	// Bytes 是缓存当前占用（cache.db + files/ 合计）。
	Bytes int64
	// LimitBytes 是用户设定的上限；0 表示默认 500 MB。
	LimitBytes int64
	// OnLimitChanged 在拖动结束后上抛新上限（字节，已对齐 100 MB 步进）。
	OnLimitChanged func(limitBytes int64)
	// OnClear 是「清理缓存」按钮的回调。
	OnClear func()
}

// 缓存上限滑动条的取值范围与步进（docs/026 §8.2）：100 MB ~ 5 GB，步进 100 MB。
const (
	storageStepMB  = 100
	storageMinMB   = 100
	storageMaxMB   = 5000
	storageDefault = 500
)

// StorageSection 渲染「存储与缓存」分节：当前占用 + 清理按钮，上限滑动条。
func StorageSection(c *ui.Context, p StorageSectionProps) {
	t := c.Theme()
	limit := p.LimitBytes
	if limit <= 0 {
		limit = storageDefault << 20
	}
	usage := formatCacheSize(p.Bytes) + " / " + formatCacheSize(limit)
	// 滑动条的值放持有型变量：整行重新构建时以当前上限初始化（不受 Text 覆盖影响）。
	limitMB := float64(limit >> 20)
	labelValue := formatCacheSize(int64(limitMB) << 20)
	settingsCard(c, func() {
		ui.Row(c).MinHeight(48).Padding(10, 16).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "当前占用").FontSize(14).TextColor(t.Text).Width(110)
			ui.Text(c, usage).FontSize(14).TextColor(t.TextMuted).Grow(1).MaxLines(1)
			clearCacheButton(c, p.OnClear)
		})
		settingsCardDivider(c, 142)
		ui.Row(c).MinHeight(56).Padding(10, 16).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "缓存上限").FontSize(14).TextColor(t.Text).Width(110)
			slider := ui.StepSlider(c, &limitMB, storageMinMB, storageMaxMB, storageStepMB).
				Grow(1).Label("缓存上限数值")
			ui.Text(c, labelValue).FontSize(13).TextColor(t.TextMuted).Width(72)
			slider.OnChange(func() {
				labelValue = formatCacheSize(int64(limitMB) << 20)
				if p.OnLimitChanged != nil {
					p.OnLimitChanged(int64(limitMB) << 20)
				}
			})
		})
	})
	ui.Text(c, "缓存可随时删除，删除后会自动从服务器重新下载。").
		FontSize(12).TextColor(t.TextMuted)
	ui.Text(c, "缓存上限范围 100 MB ~ 5 GB；超出后自动淘汰最久未访问的内容。").
		FontSize(12).TextColor(t.TextMuted)
}

// clearCacheButton 是「清理缓存」按钮，带无障碍标签便于截图与测试定位。
func clearCacheButton(c *ui.Context, onClear func()) {
	if ui.Button(c, "清理缓存").Label("清理缓存").Clicked() && onClear != nil {
		onClear()
	}
}

// formatCacheSize 把字节数格式化成「312 MB / 1.2 GB」这类展示文本。
func formatCacheSize(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	kb := float64(bytes) / unit
	if kb < unit {
		return fmt.Sprintf("%.0f KB", kb)
	}
	mb := kb / unit
	if mb < unit {
		return fmt.Sprintf("%.0f MB", mb)
	}
	return fmt.Sprintf("%.1f GB", mb/unit)
}

// settingsCard 是 iOS 设置页式分组卡片：一行行信息，底部用细分隔线切分。
func settingsCard(c *ui.Context, rows func()) {
	t := c.Theme()
	ui.Column(c).Width(620).Background(t.Surface).Radius(10).Border(1, t.Border).
		Children(rows)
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
