package components

import (
	"github.com/egoist/mygo/ui"
)

// Bubble 渲染真正的气泡区域（从 messageBubble 的气泡 Column 提炼，docs/019 §5-1）：
// 气泡 + 尖角是同一条路径（BubbleShape），填充和描边各一次，边框沿尖角连续，
// 不会断。outgoing 气泡右 padding 从 14 加到 34，给内部右下角的状态勾留出
// 空间，避免遮挡正文；正文 13 DIP 可选中。
// 宽度策略（2026-12-04 用户要求）：不再固定 MaxWidth 460——短消息按内容包裹，
// 长消息时 MaxWidthPercent(100) + Shrink(1) 让气泡自动吃满 MessageItem 行内
// 剩余宽度（头像/时间之外的全部），像图片一样随窗口变宽，不再浪费宽度。
// 富媒体气泡（018-B）传 FixedWidth 固定总宽度，不走自动占宽。
// 媒体气泡（docs/034 §5）：p.Flush 时 padding 归零、媒体满宽贴边、圆角 16；
// p.HideTicks 时不在气泡右下画勾（勾画在气泡外的时间后面）。
//
// 时间位置（2026-12-05 用户要求，全部回到气泡外）：文案由 MessageItem 用
// messageTimeBelow 渲染——incoming 在气泡右下角、outgoing 在气泡左下角；
// 媒体气泡内的时间胶囊 / 气泡内角落时间一律不再画。
func Bubble(c *ui.Context, p BubbleProps) {
	t := c.Theme()
	bubbleBackground := t.Surface
	bubbleBorder := t.Border
	textColor := t.Text
	if p.Outgoing {
		// 自己消息使用主题强调色，浅色 / 深色下都与系统主题保持一致，
		// 不再硬编码浅蓝底色（AC: 气泡使用 Accent / AccentText）。
		bubbleBackground = t.Accent
		bubbleBorder = t.AccentHover
		textColor = t.AccentText
	}

	radius := float32(10)
	if p.Radius > 0 {
		radius = p.Radius
	}
	bubble := ui.Column(c).Radius(radius)
	if p.Flush {
		bubble.Padding(0)
	} else {
		bubble.Padding(9, bubblePadR(p.Outgoing), 9, 14)
	}
	if p.FixedWidth > 0 {
		bubble.Width(p.FixedWidth)
	} else {
		// 行内气泡只按内容包裹，不参与收缩：行内还有头号 / 时间时若允许收缩，
		// 弹性 Spacer 与气泡会按比例分掉剩余宽度，气泡变得比内容窄、
		// 长消息也不换行（2026-12-05 时间移出气泡后暴露）。
		bubble.MaxWidthPercent(100).Shrink(0)
	}
	bubble.Label("气泡")
	bubble.Role(ui.RoleGroup)
	bubble.Draw(func(painter *ui.Painter, r ui.Rect) {
		shape := BubbleShape(r, radius, p.Outgoing)
		painter.FillPath(shape, bubbleBackground)
		painter.StrokePath(shape, 1, bubbleBorder)
	})
	bubble.Children(func() {
		if p.Content != nil {
			p.Content(c)
		} else {
			ui.Text(c, p.Text).FontSize(13).Selectable().TextColor(textColor)
		}
		// 纯文本消息的状态勾仍在气泡内右下；媒体消息的勾统一画在气泡外的
		// 时间后面（MediaTicks / HideTicks），气泡内不再重复画。
		if p.HideTicks || p.MediaTicks {
			return
		}
		StatusTicks(c, StatusTicksProps{
			Outgoing: p.Outgoing, Status: p.Status, Dark: t.Dark, Label: "状态勾",
		})
	})
}

// bubblePadR 是气泡右 padding：outgoing 34（给内部右下角的状态勾留出空间），
// 否则 14。MessageItem 计算富媒体气泡 FixedWidth 时复用，避免重复散落数值。
func bubblePadR(outgoing bool) float32 {
	if outgoing {
		return 34
	}
	return 14
}

// BubbleShape 生成“圆角矩形 + 指向头像的尖角”的单一路径（从 mainwindow.go 的
// bubbleShape 原样提炼，docs/019 §5-1）。
// 尖角在朝向头像的竖边上（outgoing 为右边，否则左边），其中心与头像
// 中心平齐：头像 34×34 且顶部对齐（AlignItems Start），故尖角中心在
// y+17。尖端水平伸出 tip（落在 10 DIP 头像间隔内，与头像留 4 DIP 缝隙），
// 底边沿竖边高 2*half。路径整体闭合，FillPath 填充、StrokePath 描边后
// 边框沿尖角连续不断。
//
// 注意：edge（尖角侧竖边）和 far（远侧竖边）必须同时随 outgoing 镜像。
// 017 事故：此前只镜像了 edge，incoming 的顶边/底边/远侧竖边坐标仍按
// 「尖角在右」计算，整条路径塌陷成左缘一条带+尖角，Fill/Stroke 只画出
// 尖角三角、气泡主体完全透明（像素实测见 docs/017）。
func BubbleShape(r ui.Rect, radius float32, outgoing bool) *ui.Path {
	const (
		tip  = 6 // 尖角伸出长度（行内 Gap 10，与头像留 4 DIP 缝隙）
		half = 5 // 尖角底边半高（整高 10）
	)
	x, y, w, h := r.X, r.Y, r.W, r.H
	edge, far := x+w, x // edge = 朝向头像的竖边，far = 远离头像的竖边
	sign := float32(1)
	if !outgoing {
		edge, far = x, x+w
		sign = -1
	}
	dir := float32(-1) // far 处圆角切线方向（far 在右侧时向左画）
	if far == x {
		dir = 1
	}
	startX := far + dir*radius
	cy := y + 17 // 头像中心高度
	// 气泡太矮时尖角底边压到下角，收敛到底边圆角之上。
	baseLo, baseHi := cy-half, cy+half
	if baseHi > y+h-radius {
		baseHi = y + h - radius
	}
	path := new(ui.Path)
	path.MoveTo(startX, y).
		LineTo(edge-sign*radius, y)
	path.QuadTo(edge, y, edge, y+radius).
		LineTo(edge, baseLo).
		LineTo(edge+sign*tip, cy). // 尖端，与头像中心平齐
		LineTo(edge, baseHi).
		LineTo(edge, y+h-radius)
	path.QuadTo(edge, y+h, edge-sign*radius, y+h).
		LineTo(startX, y+h)
	path.QuadTo(far, y+h, far, y+h-radius).
		LineTo(far, y+radius)
	path.QuadTo(far, y, startX, y).
		Close()
	return path
}
