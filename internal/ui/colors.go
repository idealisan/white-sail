package ui

import "github.com/egoist/mygo/ui"

// colorFromRGB 把 0xRRGGBB 转成 mygo 颜色；0 表示未指定，用默认头像色。
func colorFromRGB(v uint32) ui.Color {
	if v == 0 {
		return ui.RGB(123, 167, 232)
	}
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

// white 用于头像占位文字。
var white = ui.RGB(255, 255, 255)
