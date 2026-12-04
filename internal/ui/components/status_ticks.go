package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// StatusTicks 渲染消息状态勾（从 messageBubble 内的勾逻辑提炼，docs/019 §5-1）：
// 仅 outgoing 显示（对方消息不显示勾，2026-12-04 用户要求）；已读双勾 =
// 两个 Text，第二个负左 Margin -13 DIP：像素实测 11px「✓」的 box 宽（advance）
// ≈11 DIP、勾墨水宽≈4 DIP、行 Gap=4，故 -13 后两勾中心距 = 11+4-13 = 2 DIP =
// 勾宽的一半，即相互重叠 1/2。注意 Margin 是 CSS 顺序 (top,right,bottom,left)，
// 负值要写在第四个参数。勾用浅绿色，深色主题换亮绿。
// 位置固定在气泡内部右下角（Absolute Right 8 Bottom 5），由 Bubble 在其
// Children 里调用；单独渲染时锚定到最近的父容器。
func StatusTicks(c *ui.Context, p StatusTicksProps) {
	if !p.Outgoing {
		return
	}
	t := c.Theme()
	tick := ui.Hex("#22c55e") // 浅绿（浅色主题）
	if p.Dark {
		tick = ui.Hex("#4ade80") // 亮绿（深色主题）
	}
	ui.Row(c).Absolute().Right(8).Bottom(5).Gap(4).Children(func() {
		switch p.Status {
		case view.MessageRead:
			ui.Text(c, "✓").FontSize(11).TextColor(tick)
			ui.Text(c, "✓").FontSize(11).TextColor(tick).Margin(0, 0, 0, -13)
		case view.MessageSent:
			ui.Text(c, "✓").FontSize(11).TextColor(tick)
		case view.MessageSending:
			ui.Text(c, "…").FontSize(11).TextColor(t.TextMuted)
		case view.MessageFailed:
			ui.Text(c, "!").FontSize(11).TextColor(t.Danger)
		}
	})
}
