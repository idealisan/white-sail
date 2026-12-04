package components

import "github.com/egoist/mygo/ui"

// TimeLabel 渲染 11 DIP 的时间文字（从 messageBubble 外置时间与 chatRow 右侧
// 时间提炼，docs/019 §5-1）：默认用主题 TextMuted，props.Color 非零时用指定
// 颜色（会话行选中态为 AccentText）。纵向对齐（如 AlignSelf(End)）由调用方
// 决定，本组件只负责文字与颜色。
func TimeLabel(c *ui.Context, p TimeLabelProps) {
	color := p.Color
	if color == ui.Transparent {
		color = c.Theme().TextMuted
	}
	ui.Text(c, p.Text).FontSize(11).TextColor(color)
}
