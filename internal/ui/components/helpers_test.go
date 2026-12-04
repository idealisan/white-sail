package components

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// scanPixels 在 img 中扫描 DIP 矩形 r（scale 为 tester scale）内满足 pred 的像素，
// 返回命中 bbox（DIP）与命中数。（从 internal/ui/ui_test.go 复制，组件包无法引用其私有助手。）
func scanPixels(img *image.RGBA, r ui.Rect, scale float32, pred func(r, g, b uint8) bool) (ui.Rect, int) {
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	x1, y1 := int((r.X+r.W)*scale), int((r.Y+r.H)*scale)
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if pred(c.R, c.G, c.B) {
				n++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if n == 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: float32(minX) / scale, Y: float32(minY) / scale,
		W: float32(maxX-minX+1) / scale, H: float32(maxY-minY+1) / scale}, n
}

// colorDist 计算两种 RGB 颜色的曼哈顿距离。（同上，复制自 internal/ui/ui_test.go。）
func colorDist(r1, g1, b1, r2, g2, b2 uint8) int {
	d := int(r1) - int(r2)
	if d < 0 {
		d = -d
	}
	d2 := int(g1) - int(g2)
	if d2 < 0 {
		d2 = -d2
	}
	d3 := int(b1) - int(b2)
	if d3 < 0 {
		d3 = -d3
	}
	return d + d2 + d3
}

// countText 统计 tester 最近一帧中等于 s 的文本节点个数。
func countText(t *ui.Tester, s string) int {
	n := 0
	for _, x := range t.Texts() {
		if x == s {
			n++
		}
	}
	return n
}
