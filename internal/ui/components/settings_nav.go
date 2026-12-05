// 设置页的子页面导航模型（iOS 风格 Drill-down）。
//
// 设置里凡是「点开一个选择 / 输入 / 详情」的交互，都进入同一内容列的新一层页面，
// 而不是弹出对话框：页面顶部是返回按钮 + 标题，下面是完整的使用整列宽度的内容。
// 这条约定对应用户明确要求（AC）：
//   - 选择对话、选择群组等动态大量数据用独立列表页，不用对话框；
//   - 单选、多选一律用新页面勾选，不用简陋弹层；
//   - 只有「退出登录」需要危险确认，其它操作不做危险提示弹窗。
package components

import (
	"github.com/egoist/mygo/ui"
)

// 导航层级最大深度：设置内容列上最多叠两层卡片页（例如隐私设置 → 选择对话）。
// 超出时不再继续压栈，避免状态字段无限增长。
const settingsNavMaxDepth = 3

// SettingsNavState 是设置内容列的子页面导航栈。
// 帧内只更新一次（页面渲染期间），由骨架在渲染结束后写回。
type SettingsNavState struct {
	Depth  int                                    // 当前深度，0 表示分组主页
	Frames [settingsNavMaxDepth]SettingsNavFrame // 各层页面
	// OnChoice 在单选页点选后调用，用于把选择同步给网络层（如隐私可见范围）；
	// 本地设置仍会照常写入。
	OnChoice func(key, value string)
}

// SettingsNavFrame 描述一层页面。
type SettingsNavFrame struct {
	Kind  SettingsNavKind // 页面类型
	Title string          // 页面标题
	Value string          // 页面参数（选中值 / 列表 id / 字段名）
}

// SettingsNavKind 是子页面类型。
type SettingsNavKind int

const (
	// navKindNone 表示空层（未使用）。
	navKindNone SettingsNavKind = iota
	// navKindChoice 单选列表页：逐项勾选，点选即生效并返回。
	navKindChoice
	// navKindMulti 多选列表页：多行勾选 + 右上角「完成」。
	navKindMulti
	// navKindPicker 对话 / 群组 / 联系人选择页：大数据量、可搜索、多选。
	navKindPicker
	// navKindInput 单行输入页：就地填写一个值，右上角「保存」。
	navKindInput
	// navKindText 详情说明页：只读长文本（替代原本的「知道了」提示弹层）。
	navKindText
	// navKindShortcut 快捷键录制页：点开条目后按组合键即可重录。
	navKindShortcut
)

// navFrame 返回第 depth 层的页面（depth 从 1 开始）。
func (n *SettingsNavState) navFrame(depth int) SettingsNavFrame {
	if depth < 1 || depth > settingsNavMaxDepth || depth > n.Depth {
		return SettingsNavFrame{}
	}
	return n.Frames[depth-1]
}

// navPushChoice 打开单选列表页。
func (n *SettingsNavState) navPushChoice(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindChoice, Title: title, Value: value})
}

// navPushMulti 打开多选列表页。
func (n *SettingsNavState) navPushMulti(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindMulti, Title: title, Value: value})
}

// navPushPicker 打开对话选择页。
func (n *SettingsNavState) navPushPicker(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindPicker, Title: title, Value: value})
}

// navPushInput 打开输入页。
func (n *SettingsNavState) navPushInput(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindInput, Title: title, Value: value})
}

// navPushText 打开说明页。
func (n *SettingsNavState) navPushText(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindText, Title: title, Value: value})
}

// navPushShortcut 打开快捷键录制页。
func (n *SettingsNavState) navPushShortcut(title, value string) {
	n.navPush(SettingsNavFrame{Kind: navKindShortcut, Title: title, Value: value})
}

// navPush 压入一层页面；超过最大深度时先丢弃最底层。
func (n *SettingsNavState) navPush(f SettingsNavFrame) {
	if n.Depth < 1 {
		n.Depth = 0
	}
	if n.Depth >= settingsNavMaxDepth {
		copy(n.Frames[:], n.Frames[1:])
		n.Depth = settingsNavMaxDepth - 1
	}
	n.Frames[n.Depth] = f
	n.Depth++
}

// navPop 返回上一层；已在分组主页时返回 false。
func (n *SettingsNavState) navPop() bool {
	if n.Depth <= 0 {
		return false
	}
	n.Frames[n.Depth-1] = SettingsNavFrame{}
	n.Depth--
	return true
}

// navPopAll 回到分组主页。
func (n *SettingsNavState) navPopAll() {
	for n.Depth > 0 {
		n.navPop()
	}
}

// navTop 返回当前最上层页面；在分组主页时返回零值。
func (n *SettingsNavState) navTop() SettingsNavFrame {
	if n.Depth <= 0 {
		return SettingsNavFrame{}
	}
	return n.Frames[n.Depth-1]
}

// settingsNavPageFrame 渲染一层子页面：顶部是「‹ 返回」+ 标题 + 可选右侧按钮，
// 下面是调用方提供的页面正文（Cell 使用整列宽度，贴近 iOS 设置页）。
func settingsNavPageFrame(c *ui.Context, title, actionLabel string, onBack, onAction, build func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(0, 0, 0, 6).Children(func() {
		back := ui.Row(c).Shrink(0).Height(30).Padding(0, 8).Radius(8).
			AlignItems(ui.Center).Gap(3).Cursor(ui.CursorPointer).Label("nav-back")
		if back.Hovered() {
			back.Background(t.SurfaceHover)
		}
		back.Children(func() {
			ui.Icon(c, backArrowSVG).Size(15, 15).TextColor(t.Accent)
			ui.Text(c, "返回").FontSize(13).TextColor(t.Accent)
		})
		if back.Clicked() && onBack != nil {
			onBack()
		}
		ui.Text(c, title).FontSize(20).FontWeight(600).TextColor(t.Text).
			MaxLines(1).Ellipsis("…").Grow(1)
		if actionLabel != "" {
			act := ui.Row(c).Shrink(0).Height(30).Padding(0, 10).Radius(8).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("nav-action")
			if act.Hovered() {
				act.Background(t.SurfaceHover)
			}
			act.Children(func() {
				ui.Text(c, actionLabel).FontSize(14).FontWeight(600).TextColor(t.Accent)
			})
			if act.Clicked() && onAction != nil {
				onAction()
			}
		}
	})
	build()
}

// settingsNavCheckRow 渲染列表页里的一行可选条目。
// selected 为 true 时右侧显示勾；点击整行调用 onClick。
// 右侧可以放副标题（trailing），用于选项说明。
func settingsNavCheckRow(c *ui.Context, label, title, subtitle, trailing string, selected bool, onClick func()) {
	t := c.Theme()
	row := ui.Row(c).Fill().MinHeight(46).Padding(8, 14).AlignItems(ui.Center).
		Gap(10).Cursor(ui.CursorPointer).Label(label)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).TextColor(t.Text).MaxLines(1).Ellipsis("…")
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11).TextColor(t.TextMuted).MaxLines(2).Ellipsis("…")
			}
		})
		if trailing != "" {
			ui.Text(c, trailing).FontSize(12).TextColor(t.TextMuted).Shrink(0).
				MaxLines(1).Ellipsis("…")
		}
		if selected {
			ui.Icon(c, navCheckSVG).Size(16, 16).TextColor(t.Accent).Shrink(0).Label("nav-check")
		}
	})
	if row.Clicked() && onClick != nil {
		onClick()
	}
}

// navCheckSVG 是列表选中态的对勾图标（与系统设置一致）。
var navCheckSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 12.5l5 5 10-11"/></svg>`))
