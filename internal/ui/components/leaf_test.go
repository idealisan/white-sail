package components

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 组件级测试（docs/019 §6）：每个叶子组件用 ui.NewTesterWith 单独渲染，
// 做像素 / 几何断言。scanPixels / colorDist 从 internal/ui 的 ui_test.go 复制
// 到本文件，避免依赖另一个包的测试文件。数据全部为合成数据。

// scanPixels 在 img 中扫描 DIP 矩形 r（scale 为 tester scale）内满足 pred 的像素，
// 返回命中 bbox（DIP）与命中数。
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

// renderLeaf 用无窗口 Tester 渲染一个视图两帧（scale 2，像素 = DIP × 2）。
func renderLeaf(t *testing.T, viewFn func(c *ui.Context), w, h int, dark bool) (*ui.Tester, *image.RGBA) {
	t.Helper()
	tester := ui.NewTesterWith(viewFn, w, h, ui.TesterOptions{Dark: dark})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester, tester.Image()
}

// leafView 给叶子组件包一层带主题背景的整窗容器，让背景色可断言。
func leafView(dark bool, fn func(c *ui.Context)) func(c *ui.Context) {
	th := ui.LightTheme()
	if dark {
		th = ui.DarkTheme()
	}
	bg := th.Background
	return func(c *ui.Context) {
		ui.Column(c).Fill().AlignItems(ui.Start).Background(bg).Children(func() { fn(c) })
	}
}

func themeOf(dark bool) *ui.Theme {
	if dark {
		return ui.DarkTheme()
	}
	return ui.LightTheme()
}

// at 取 DIP 坐标处的像素颜色（scale 2）。
func at(img *image.RGBA, x, y float32) ui.Color {
	c := img.RGBAAt(int(x*2), int(y*2))
	return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func eqColor(t *testing.T, name string, got, want ui.Color) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got #%02x%02x%02x%02x want #%02x%02x%02x%02x",
			name, got.R, got.G, got.B, got.A, want.R, want.G, want.B, want.A)
	}
}

func countText(texts []string, s string) int {
	n := 0
	for _, x := range texts {
		if x == s {
			n++
		}
	}
	return n
}

// Avatar 应渲染为纯色圆 + 居中的白色首字：圆内（避开字墨水）= 底色，
// 圆外（角落）= 背景，首字文本框在 Size 正方形内。
func TestAvatarCircleAndInitial(t *testing.T) {
	color := ui.RGB(0x4a, 0x90, 0xd9)
	for _, dark := range []bool{false, true} {
		th := themeOf(dark)
		tester, img := renderLeaf(t, leafView(dark, func(c *ui.Context) {
			Avatar(c, AvatarProps{Initial: "张", Color: color, Size: 40})
		}), 100, 100, dark)
		if !tester.HasText("张") {
			t.Fatalf("dark=%v 头像应渲染首字母，实际文本: %v", dark, tester.Texts())
		}
		txt, ok := tester.Find("张")
		if !ok {
			t.Fatalf("dark=%v 找不到首字母: %v", dark, tester.Texts())
		}
		if txt.X < -1 || txt.Y < -1 || txt.X+txt.W > 41 || txt.Y+txt.H > 41 {
			t.Fatalf("dark=%v 首字应在 40×40 头像框内: %+v", dark, txt)
		}
		// 头像框在容器左上角（0,0,40,40），圆心 (20,20) 半径 20。
		eqColor(t, "圆内", at(img, 6, 20), color)
		eqColor(t, "圆外", at(img, 1, 1), th.Background)
	}
}

// avatarFontSize 必须匹配现有各头像调用点的字号（40→16、38→15、34→13、72→28）。
func TestAvatarFontSizeMatchesCallSites(t *testing.T) {
	cases := map[float32]float32{40: 16, 38: 15, 34: 13, 72: 28}
	for size, want := range cases {
		if got := avatarFontSize(size); got != want {
			t.Fatalf("avatarFontSize(%v) = %v, want %v", size, got, want)
		}
	}
}

// StatusTicks 仅 outgoing 渲染；已读两个 ✓、已发送一个 ✓、发送中 …、失败 !。
func TestStatusTicksOnlyOnOutgoing(t *testing.T) {
	render := func(p StatusTicksProps) []string {
		tester, _ := renderLeaf(t, leafView(false, func(c *ui.Context) {
			ui.Box(c).Size(300, 100).Children(func() { StatusTicks(c, p) })
		}), 300, 100, false)
		return tester.Texts()
	}
	if n := countText(render(StatusTicksProps{Outgoing: false, Status: view.MessageRead}), "✓"); n != 0 {
		t.Fatalf("对方消息不应显示状态勾，实际 %d 个", n)
	}
	if n := countText(render(StatusTicksProps{Outgoing: true, Status: view.MessageRead}), "✓"); n != 2 {
		t.Fatalf("已读应显示两个勾，实际 %d 个", n)
	}
	if n := countText(render(StatusTicksProps{Outgoing: true, Status: view.MessageSent}), "✓"); n != 1 {
		t.Fatalf("已发送应显示一个勾，实际 %d 个", n)
	}
	if texts := render(StatusTicksProps{Outgoing: true, Status: view.MessageSending}); countText(texts, "…") != 1 || countText(texts, "✓") != 0 {
		t.Fatalf("发送中应只显示 …，实际 %v", texts)
	}
	if texts := render(StatusTicksProps{Outgoing: true, Status: view.MessageFailed}); countText(texts, "!") != 1 || countText(texts, "✓") != 0 {
		t.Fatalf("失败应只显示 !，实际 %v", texts)
	}
}

// 已读双勾应重叠成一团绿色（1 段、跨度 <= 10 DIP），且锚定在容器右下角
// （Absolute Right 8 Bottom 5）。浅 / 深色主题都断言。
func TestStatusTicksReadOverlapPixels(t *testing.T) {
	for _, dark := range []bool{false, true} {
		_, img := renderLeaf(t, leafView(dark, func(c *ui.Context) {
			ui.Box(c).Size(300, 100).Children(func() {
				StatusTicks(c, StatusTicksProps{Outgoing: true, Status: view.MessageRead, Dark: dark})
			})
		}), 300, 100, dark)
		zone := ui.Rect{X: 0, Y: 0, W: 300, H: 100}
		green := func(r, g, b uint8) bool {
			return g > 150 && int(g)-int(r) > 60 && int(g)-int(b) > 30
		}
		gb, n := scanPixels(img, zone, 2, green)
		if n == 0 {
			t.Fatalf("dark=%v 找不到绿色勾像素", dark)
		}
		// 按 x 列分段，间隙 > 3px（1.5 DIP）断开
		x0, x1 := int(zone.X*2), int((zone.X+zone.W)*2)
		y0, y1 := int(zone.Y*2), int((zone.Y+zone.H)*2)
		colHit := map[int]bool{}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				if green(c.R, c.G, c.B) {
					colHit[x] = true
				}
			}
		}
		segs, start, last := 0, -1, -1
		for x := x0; x <= x1; x++ {
			hit := colHit[x]
			if hit && start < 0 {
				start = x
			}
			if !hit && start >= 0 && (last < 0 || x-last > 3) {
				segs++
				start = -1
			}
			if hit {
				last = x
			}
		}
		if start >= 0 {
			segs++
		}
		if segs != 1 || gb.W > 10 {
			t.Fatalf("dark=%v 双勾应重叠成 1 段且跨度<=10 DIP，实际段数=%d 跨度=%.2f bbox=%+v", dark, segs, gb.W, gb)
		}
		// 勾应落在容器右下角区域（Right 8 Bottom 5 附近），而不是居中
		if gb.X+gb.W < 280 || gb.Y+gb.H < 88 {
			t.Fatalf("dark=%v 勾应锚定在容器右下角（Right 8 Bottom 5），实际 bbox=%+v", dark, gb)
		}
	}
}

// TimeLabel 默认用主题 TextMuted 渲染 11 DIP 文字；props.Color 非零时用指定颜色。
func TestTimeLabelTextAndColor(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := themeOf(dark)
		tester, img := renderLeaf(t, leafView(dark, func(c *ui.Context) {
			TimeLabel(c, TimeLabelProps{Text: "13:01"})
		}), 200, 60, dark)
		tm, ok := tester.Find("13:01")
		if !ok {
			t.Fatalf("dark=%v 找不到时间文本: %v", dark, tester.Texts())
		}
		base := at(img, 197, 57) // 远离文字的背景采样点
		rect := ui.Rect{X: tm.X - 1, Y: tm.Y - 1, W: tm.W + 2, H: tm.H + 2}
		_, n := scanPixels(img, rect, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, base.R, base.G, base.B) > 90
		})
		if n == 0 {
			t.Fatalf("dark=%v 时间文字应有可见像素: %+v", dark, tm)
		}
		found := false
		x0, y0 := int(rect.X*2), int(rect.Y*2)
		x1, y1 := int((rect.X+rect.W)*2), int((rect.Y+rect.H)*2)
		for y := y0; y < y1 && !found; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				if colorDist(c.R, c.G, c.B, th.TextMuted.R, th.TextMuted.G, th.TextMuted.B) < 60 {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("dark=%v 时间文字颜色应接近主题 TextMuted #%02x%02x%02x: %+v",
				dark, th.TextMuted.R, th.TextMuted.G, th.TextMuted.B, tm)
		}
	}
}

func TestTimeLabelCustomColor(t *testing.T) {
	red := ui.Hex("#dc2626")
	tester, img := renderLeaf(t, leafView(false, func(c *ui.Context) {
		TimeLabel(c, TimeLabelProps{Text: "23:59", Color: red})
	}), 200, 60, false)
	tm, ok := tester.Find("23:59")
	if !ok {
		t.Fatalf("找不到时间文本: %v", tester.Texts())
	}
	rect := ui.Rect{X: tm.X - 1, Y: tm.Y - 1, W: tm.W + 2, H: tm.H + 2}
	found := false
	x0, y0 := int(rect.X*2), int(rect.Y*2)
	x1, y1 := int((rect.X+rect.W)*2), int((rect.Y+rect.H)*2)
	for y := y0; y < y1 && !found; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if colorDist(c.R, c.G, c.B, red.R, red.G, red.B) < 60 {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("props.Color 非零时时间文字应用指定颜色 #dc2626: %+v", tm)
	}
}

// Bubble 组件级像素回归（对应整页的 TestBubblePathFilledAndStroked）：
// 填充中心 = 气泡底色；尖角内 = 底色；尖角外（间隔内）= 背景；
// 尖角侧竖边有描边。浅 / 深色 × incoming / outgoing 都断言；
// 状态勾只出现在 outgoing 气泡（已读两个 ✓）。
func TestBubbleFilledAndStroked(t *testing.T) {
	run := func(t *testing.T, dark, outgoing bool) {
		th := themeOf(dark)
		surface := th.Surface
		// 自己消息的气泡跟随主题强调色（AC: 气泡使用 Accent / AccentText）。
		outgoingBG := th.Accent
		wantFill := surface
		if outgoing {
			wantFill = outgoingBG
		}
		tester, img := renderLeaf(t, leafView(dark, func(c *ui.Context) {
			// 外包一层带 padding 的 Row，让气泡不在窗口最左缘，
			// incoming 尖角（向左伸出 6 DIP）的采样点不会落到图外。
			ui.Row(c).AlignItems(ui.Start).Padding(20, 20, 20, 20).Children(func() {
				Bubble(c, BubbleProps{Text: "你好", Outgoing: outgoing, Status: view.MessageRead})
			})
		}), 900, 700, dark)
		mt, ok := tester.Find("你好")
		if !ok {
			t.Fatalf("dark=%v out=%v 找不到正文: %v", dark, outgoing, tester.Texts())
		}
		// 气泡 rect = 文字 rect 外扩 padding(9, padR, 9, 14)；outgoing padR=34
		padR := float32(14)
		if outgoing {
			padR = 34
		}
		b := ui.Rect{X: mt.X - 14, Y: mt.Y - 9, W: mt.W + 14 + padR, H: mt.H + 18}
		// 填充中心采样取左内边距处（避开正文字墨水与尖角）
		eqColor(t, "填充中心", at(img, b.X+7, b.Y+b.H/2), wantFill)
		// 描边只有 1 DIP，2x 渲染下恰好在边缘像素上，单点采样会落到填充或背景；
		// 在边缘 ±1 DIP 内找与填充、背景都明显不同的颜色，才说明描边存在。
		edgeStroke := func(x, y float32) bool {
			for _, dx := range []float32{-1, -0.5, 0, 0.5, 1} {
				c := at(img, x+dx, y)
				if colorDist(c.R, c.G, c.B, wantFill.R, wantFill.G, wantFill.B) > 12 &&
					colorDist(c.R, c.G, c.B, th.Background.R, th.Background.G, th.Background.B) > 12 {
					return true
				}
			}
			return false
		}
		if outgoing {
			eqColor(t, "尖角内", at(img, b.X+b.W+3, b.Y+17), wantFill)
			eqColor(t, "尖角外", at(img, b.X+b.W+8, b.Y+17), th.Background)
			if !edgeStroke(b.X+b.W, b.Y+17+12) {
				t.Errorf("outgoing 尖角侧竖边应有描边，但边缘附近只有填充或背景色")
			}
		} else {
			eqColor(t, "尖角内", at(img, b.X-3, b.Y+17), wantFill)
			eqColor(t, "尖角外", at(img, b.X-8, b.Y+17), th.Background)
			if !edgeStroke(b.X, b.Y+17+12) {
				t.Errorf("incoming 尖角侧竖边应有描边，但边缘附近只有填充或背景色")
			}
		}
		n := countText(tester.Texts(), "✓")
		want := 0
		if outgoing {
			want = 2
		}
		if n != want {
			t.Fatalf("dark=%v out=%v 状态勾应为 %d 个，实际 %d: %v", dark, outgoing, want, n, tester.Texts())
		}
	}
	run(t, false, false)
	run(t, false, true)
	run(t, true, false)
	run(t, true, true)
}

// BubbleShape 纯几何断言：outgoing 尖角在右（Bounds 右缘 = x+w+6），
// incoming 尖角在左（左缘 = x-6）；尖角内点在路径内、尖角外点不在；
// 矮气泡（尖角底边收敛保护）主体仍被包含。
func TestBubbleShapeGeometry(t *testing.T) {
	r := ui.Rect{X: 100, Y: 50, W: 200, H: 60}
	out := BubbleShape(r, 10, true)
	if b := out.Bounds(); b.X != 100 || b.Y != 50 || b.W != 206 || b.H != 60 {
		t.Fatalf("outgoing Bounds = %+v, want {100 50 206 60}", b)
	}
	if !out.Contains(200, 80) {
		t.Fatal("outgoing 路径应包含主体中心点")
	}
	if !out.Contains(303, 67) {
		t.Fatal("outgoing 路径应包含尖角内点 (edge+3, cy)")
	}
	if out.Contains(308, 67) {
		t.Fatal("outgoing 路径不应包含尖角外点 (edge+8, cy)")
	}
	in := BubbleShape(r, 10, false)
	if b := in.Bounds(); b.X != 94 || b.Y != 50 || b.W != 206 || b.H != 60 {
		t.Fatalf("incoming Bounds = %+v, want {94 50 206 60}", b)
	}
	if !in.Contains(200, 80) {
		t.Fatal("incoming 路径应包含主体中心点")
	}
	if !in.Contains(97, 67) {
		t.Fatal("incoming 路径应包含尖角内点 (edge-3, cy)")
	}
	if in.Contains(92, 67) {
		t.Fatal("incoming 路径不应包含尖角外点 (edge-8, cy)")
	}
	// 矮气泡：尖角底边收敛到底边圆角之上，主体仍被包含
	short := BubbleShape(ui.Rect{X: 0, Y: 0, W: 100, H: 20}, 10, false)
	if !short.Contains(50, 10) {
		t.Fatal("矮气泡主体仍应被路径包含")
	}
}
