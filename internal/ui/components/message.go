// Package components 把 internal/ui 的渲染抽成可复用的纯函数组件（docs/019 任务 A）：
//
// 组件 = func Xxx(c *ui.Context, p XxxProps)，不持有、不依赖 *App，
// 主题一律从 c.Theme() 取，无跨帧可变状态（草稿仍由 App 持有，经 props/回调传递）；
// props 里的回调一律命名 OnXxx。渲染数据类型（MessageRow、ChatRow…）直接用
// internal/view 的，渲染层不复制数据结构。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// MessageItemProps 是一条消息（列表项）的全部输入。
type MessageItemProps struct {
	Msg view.MessageRow
	// FindChat 解析 incoming 消息发送者所属的会话，用于画头像；
	// 返回 nil（或群组/频道）时头像保留空位，尖角仍指向该位置。
	FindChat func(chatID int64) *view.ChatRow
}

// MessageItem 渲染整条消息：一个长方形区域 = 头像 + Bubble（真气泡）+ 外置时间。
// 命名铁律（019 §3）：MessageItem 是列表项，内部真正的气泡叫 Bubble。
// 布局保持 016 第二轮：时间放在气泡外部、下对齐（对方在气泡右 / 自己在气泡左），
// 状态勾在气泡内部右下角（见 Bubble）。
func MessageItem(c *ui.Context, p MessageItemProps) {
	t := c.Theme()
	msg := p.Msg
	// 自己的消息：头像在气泡右侧；对方的消息：头像在气泡左侧。
	// 头像与气泡间隔 10 DIP，尖端伸出 6 DIP，与头像之间留 4 DIP 缝隙
	// （2026-12-04 修订：原 Gap 8 + tip 7 只剩 1 DIP，看着太紧）。
	ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
		if msg.Outgoing {
			ui.Spacer(c).Grow(1)
			ui.Text(c, msg.TimeLabel).FontSize(11).TextColor(t.TextMuted).AlignSelf(ui.End)
		} else {
			MessageAvatar(c, p)
		}

		Bubble(c, BubbleProps{Text: msg.Text, Outgoing: msg.Outgoing, Status: msg.Status})

		if msg.Outgoing {
			MessageAvatar(c, p)
		} else {
			ui.Text(c, msg.TimeLabel).FontSize(11).TextColor(t.TextMuted).AlignSelf(ui.End)
			ui.Spacer(c).Grow(1)
		}
	})
}

// MessageAvatar 显示消息头像；群组/频道省略头像但保留空位，尖角仍指向该位置。
func MessageAvatar(c *ui.Context, p MessageItemProps) {
	msg := p.Msg
	if msg.Outgoing {
		ui.Box(c).Size(34, 34).Radius(17).Background(ui.RGB(74, 144, 217)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "我").FontSize(13).TextColor(white)
		})
		return
	}
	var chat *view.ChatRow
	if p.FindChat != nil {
		chat = p.FindChat(msg.ChatID)
	}
	if chat == nil || chat.IsGroup {
		ui.Box(c).Size(34, 34).Shrink(0)
		return
	}
	ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(chat.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, chat.Initial).FontSize(13).TextColor(white)
	})
}

// BubbleProps 是真气泡的输入：正文、方向与发送状态（勾只显示在 outgoing 上）。
type BubbleProps struct {
	Text     string
	Outgoing bool
	Status   view.MessageStatus
}

// Bubble 渲染真正的气泡区域：bubbleShape 一体路径（填充 + 描边各一次，
// 边框沿尖角连续不会断）+ 正文文本 + 气泡内部右下角的状态勾。
func Bubble(c *ui.Context, p BubbleProps) {
	t := c.Theme()
	bubbleBackground := t.Surface
	bubbleBorder := t.Border
	if p.Outgoing {
		if t.Dark {
			bubbleBackground = ui.RGB(43, 82, 120)
			bubbleBorder = ui.RGB(58, 104, 148)
		} else {
			bubbleBackground = ui.RGBA(220, 240, 255, 1)
			bubbleBorder = ui.RGB(185, 217, 245)
		}
	}

	// 我的消息的状态勾放在气泡内部右下角（Absolute 脱离布局流，不再单独一行）；
	// outgoing 气泡右 padding 从 14 加到 34，给勾留出空间，避免遮挡正文。
	padR := float32(14)
	if p.Outgoing {
		padR = 34
	}
	bubble := ui.Column(c).MaxWidth(460).Padding(9, padR, 9, 14).Radius(10)
	bubble.Draw(func(painter *ui.Painter, r ui.Rect) {
		shape := BubbleShape(r, 10, p.Outgoing)
		painter.FillPath(shape, bubbleBackground)
		painter.StrokePath(shape, 1, bubbleBorder)
	})
	bubble.Children(func() {
		ui.Text(c, p.Text).FontSize(13).Selectable().TextColor(t.Text)
		// 状态勾只显示在自己发出的消息上，对方消息不显示（2026-12-04 用户要求）。
		// 已读双勾 = 两个 Text，第二个负左 Margin -13 DIP：像素实测 11px「✓」的
		// box 宽（advance）≈11 DIP、勾墨水宽≈4 DIP、行 Gap=4，故 -13 后两勾中心距
		// = 11+4-13 = 2 DIP = 勾宽的一半，即相互重叠 1/2。注意 Margin 是 CSS 顺序
		// (top,right,bottom,left)，负值要写在第四个参数（此前写成第一个曾只向上偏移）。
		// 勾用浅绿色，深色主题换亮绿（2026-12-04 用户要求）。
		if p.Outgoing {
			tick := ui.Hex("#22c55e") // 浅绿（浅色主题）
			if t.Dark {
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
	})
}

// MessageListProps 是消息虚拟列表的输入；List/Scroll 由调用方（App）持有，
// 组件只负责每帧设置 Key 并渲染列表项与日期分隔行。
type MessageListProps struct {
	List     *ui.ListState
	Scroll   *ui.ScrollState // 非 nil 时接住列表滚动位置（到顶加载更早由调用方处理）
	Msgs     []view.MessageRow
	FindChat func(chatID int64) *view.ChatRow
}

// MessageList 渲染消息虚拟列表：日期分隔行 + MessageItem ×N。
func MessageList(c *ui.Context, p MessageListProps) {
	t := c.Theme()
	if p.List != nil {
		p.List.Key = func(i int) any {
			if i < len(p.Msgs) {
				return p.Msgs[i].ID
			}
			return i
		}
	}
	list := ui.List(c, p.List, len(p.Msgs), func(i int) {
		if i >= len(p.Msgs) {
			return
		}
		msg := p.Msgs[i]
		if msg.DateLabel != "" {
			// 日期行不再自带上下内边距，行间距统一交给列表的 Gap（2026-12-04 修订）。
			ui.Row(c).Justify(ui.Center).Padding(2, 0).Children(func() {
				ui.Text(c, msg.DateLabel).FontSize(11).TextColor(t.TextMuted)
			})
		}
		MessageItem(c, MessageItemProps{Msg: msg, FindChat: p.FindChat})
	}).Grow(1).Padding(10, 18).Gap(10)
	if p.Scroll != nil {
		list.TrackScroll(p.Scroll)
	}
}

// BubbleShape 生成“圆角矩形 + 指向头像的尖角”的单一路径。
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

// colorFromRGB 把 0xRRGGBB 转成 mygo 颜色；0 表示未指定，用默认头像色。
// （与 internal/ui 的同名私有助手保持一致，组件包无法引用 ui 包的未导出标识符。）
func colorFromRGB(v uint32) ui.Color {
	if v == 0 {
		return ui.RGB(123, 167, 232)
	}
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

// white 用于头像占位文字。
var white = ui.RGB(255, 255, 255)
