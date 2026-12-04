package components

import "github.com/egoist/mygo/ui"

// 包内共享小助手集中放在这里（docs/019 §5-6 清理：各组件文件曾各自复制
// 了一份同名实现，合并期统一收口到本文件，避免包级重名）。

// white 用于头像占位文字。
var white = ui.RGB(255, 255, 255)

// settingRow 渲染「标签 + 值」行，与 internal/ui settings.go 的 settingRow 像素一致。
func settingRow(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, value).FontSize(13).TextColor(t.Text)
	})
}

// avatarColor 把 0xRRGGBB 转成 mygo 颜色；0 表示未指定，用默认头像色（与 ui 包 colorFromRGB 一致）。
func avatarColor(v uint32) ui.Color {
	if v == 0 {
		return ui.RGB(123, 167, 232)
	}
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}
