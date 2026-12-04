package components

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// InputPanelProps 是底部输入区的输入；草稿字符串由调用方持有（Value 指向它），
// 组件不留跨帧状态。
type InputPanelProps struct {
	Value *string
	// OnSend 在点击发送或回车时触发（已去空格、非空）；清空草稿由调用方在回调里做。
	OnSend func(text string)
}

// InputPanel 渲染底部输入区：多行输入与发送按钮（019 §5-4）。
func InputPanel(c *ui.Context, p InputPanelProps) {
	t := c.Theme()
	value := p.Value
	if value == nil {
		value = new(string)
	}
	// 顶部 1 DIP 分隔线，与消息区分层（2026-12-04 修订）。
	ui.Row(c).Height(64).AlignItems(ui.Center).Gap(10).Padding(10, 16).Background(t.Background).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		// 输入框与发送键等高 40 DIP、垂直对齐（2026-12-04 修订：之前高度不一致）。
		// 输入框同样 Padding 上下 5/7，文字纵向居中（同搜索框，2026-12-04 修订）。
		in := ui.TextInput(c, value).Placeholder("输入消息...").Grow(1).Height(40).
			Padding(5, 10, 7, 10).Label("消息")
		// 发送键为圆角矩形，箭头用 SVG 绘制（方案 A：线性圆头，线宽 2），
		// 不再使用字符；无障碍名称仍为「发送」。
		// Padding 左右 12（默认 14）：按钮内容区宽 44-24=20，恰好放下 20px 箭头；
		// 默认 14 时内容区只剩 16，箭头溢出，justify center 在溢出时退化为 start，
		// 箭头整体右偏 2 DIP（2026-12-04 像素实测 dx=+2.00），改窄 padding 后居中。
		send := ui.PrimaryButton(c, "").Width(44).Height(40).Radius(t.Radius).Padding(6, 12).
			AlignItems(ui.Center).Justify(ui.Center).
			Label("发送").Tooltip("发送").Disabled(strings.TrimSpace(*value) == "")
		send.Children(func() {
			ui.Icon(c, sendArrowSVG).Size(20, 20)
		})
		if send.Clicked() || in.Submitted() {
			text := strings.TrimSpace(*value)
			if text != "" && p.OnSend != nil {
				p.OnSend(text)
			}
		}
	})
}

// ConversationHeaderProps 是会话头部的输入。
type ConversationHeaderProps struct {
	// Stacked 为 true 时是窄屏覆盖页，左侧显示返回箭头（AC-39）。
	Stacked bool
	// BackLabel 是返回按钮的无障碍名称（如「返回会话列表」）；OnBack 在点击时触发，
	// 日志与栈关闭动画由调用方在回调里接线。
	BackLabel string
	OnBack    func()

	AvatarColor uint32
	Initial     string
	Title       string
	Connection  view.ConnectionState

	// OnOpenInfo 在右上角「···」菜单按钮点击时触发。
	OnOpenInfo func()
}

// ConversationHeader 渲染右栏头部：返回箭头（窄屏）/头像 + 标题 + 连接状态 + 菜单按钮
// （019 §5-4）。头部下方 1 DIP 分隔线，与消息区、输入区分层（2026-12-04 修订）。
func ConversationHeader(c *ui.Context, p ConversationHeaderProps) {
	t := c.Theme()
	ui.Row(c).Height(56).AlignItems(ui.Center).Gap(10).Padding(0, 18).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		if p.Stacked {
			backButton(c, p.BackLabel, p.OnBack)
		}
		ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(p.AvatarColor)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, p.Initial).FontSize(13).TextColor(white)
		})
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, p.Title).FontSize(15).FontWeight(600).TextColor(t.Text)
			// 连接状态按实际状态着色：在线绿、连接中橙、离线灰（2026-12-04 修订，
			// 之前一律绿色，离线也显示绿字）。
			statusColor := t.Success
			switch p.Connection {
			case view.ConnectionConnecting:
				statusColor = t.Warning
			case view.ConnectionOffline:
				statusColor = t.TextMuted
			}
			ui.Text(c, connectionLabel(p.Connection)).FontSize(11).TextColor(statusColor)
		})
		ui.Spacer(c).Grow(1)
		info := ui.Box(c).Padding(4, 10).Radius(8).Cursor(ui.CursorPointer).
			Label("聊天信息菜单")
		if info.Hovered() {
			info.Background(t.SurfaceHover)
		}
		info.Children(func() {
			ui.Text(c, "···").FontSize(18).TextColor(t.TextMuted)
		})
		if info.Clicked() && p.OnOpenInfo != nil {
			p.OnOpenInfo()
		}
	})
}

// backButton 是栈式覆盖页左上角的返回箭头按钮（AC-39）：28×28 圆角格内放
// 向左折线箭头（SVG，不用字符），点击回调由调用方接线（栈关闭动画）。
func backButton(c *ui.Context, label string, onClick func()) {
	t := c.Theme()
	b := ui.Box(c).Size(28, 28).Shrink(0).Cursor(ui.CursorPointer).Radius(6).
		AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Tooltip("返回")
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, backArrowSVG).Size(16, 16).TextColor(t.Accent)
	})
	if b.Clicked() && onClick != nil {
		onClick()
	}
}

// 向左返回箭头（折线 SVG，不用字符）。与 internal/ui/layout.go 的同名变量保持一致。
var backArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`))

// 发送按钮的向上箭头（方案 A：线性圆头，线宽 2）。与 internal/ui/layout.go 的同名变量保持一致。
var sendArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5M5 12l7-7 7 7"/></svg>`))

// connectionLabel 把连接状态转成文案。（与 internal/ui 的同名私有函数保持一致。）
func connectionLabel(s view.ConnectionState) string {
	switch s {
	case view.ConnectionConnecting:
		return "连接中"
	case view.ConnectionOnline:
		return "在线"
	default:
		return "离线"
	}
}
