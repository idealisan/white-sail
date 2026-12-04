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

		if isMediaKind(msg.Kind) && msg.Media != nil {
			// 富媒体消息（018-B / 019 §7）：气泡内渲染媒体块 + caption，气泡宽度
			// 固定为 卡片宽 + 左右 padding（不走文本气泡的自动占宽）；气泡背景、
			// 尖角、外置时间与状态勾逻辑与纯文本完全一致（复用 BubbleShape）。
			Bubble(c, BubbleProps{
				Outgoing:   msg.Outgoing,
				Status:     msg.Status,
				FixedWidth: mediaCardWidth + 14 + bubblePadR(msg.Outgoing),
				Content: func(c *ui.Context) {
					MediaBlock(c, MediaProps{Kind: msg.Kind, Media: msg.Media, Caption: msg.Text})
				},
			})
		} else {
			Bubble(c, BubbleProps{Text: msg.Text, Outgoing: msg.Outgoing, Status: msg.Status})
		}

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
	ui.Box(c).Size(34, 34).Radius(17).Background(avatarColor(chat.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, chat.Initial).FontSize(13).TextColor(white)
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
