// Package components 把 internal/ui 的渲染抽成可复用的纯函数组件（docs/019 任务 A）：
//
// 组件 = func Xxx(c *ui.Context, p XxxProps)，不持有、不依赖 *App，
// 主题一律从 c.Theme() 取，无跨帧可变状态（草稿仍由 App 持有，经 props/回调传递）；
// props 里的回调一律命名 OnXxx。渲染数据类型（MessageRow、ChatRow…）直接用
// internal/view 的，渲染层不复制数据结构。
package components

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// MessageItemProps 是一条消息（列表项）的全部输入。
type MessageItemProps struct {
	Msg view.MessageRow
	// FindChat 解析 incoming 消息发送者所属的会话，用于画头像；
	// 返回 nil（或群组/频道）时头像保留空位，尖角仍指向该位置。
	FindChat func(chatID int64) *view.ChatRow
	// AvatarSource 是上层注入的本地头像加载器；nil 时回退首字母占位。
	AvatarSource func(path string) ui.ImageSource
	// ThumbnailSource 是上层注入的消息缩略图加载器；nil 时回退灰色占位。
	ThumbnailSource func(path string) ui.ImageSource
}

// usesMediaTime 判断媒体消息是否把时间画进媒体（胶囊 / 气泡内 Default 型），
// 不再使用外置时间（docs/034 §5.3）。
// 2026-12-05 修复：链接 / 位置 / 投票 / 联系人 / 其他也改为气泡内右下时间，
// 此前外置时间落在固定宽 240 的气泡下边缘之外，会悬在气泡外（纯文本消息不受影响）。
func usesMediaTime(k view.MessageKind) bool {
	switch k {
	case view.KindPhoto, view.KindGIF, view.KindVideo, view.KindVideoNote,
		view.KindVoice, view.KindAudio, view.KindFile, view.KindSticker,
		view.KindLink, view.KindLocation, view.KindContact, view.KindPoll,
		view.KindDice, view.KindGame, view.KindStory, view.KindOther:
		return true
	}
	return false
}

// MessageItem 渲染整条消息：一个长方形区域 = 头像 + Bubble（真气泡）+ 外置时间。
// 命名铁律（019 §3）：MessageItem 是列表项，内部真正的气泡叫 Bubble。
// 布局保持 016 第二轮：文本消息时间放在气泡外部、下对齐；媒体消息（034 P1）
// 把时间收进媒体时间胶囊或气泡内右下，不再外置。
func MessageItem(c *ui.Context, p MessageItemProps) {
	msg := p.Msg
	externalTime := !usesMediaTime(msg.Kind)
	row := ui.Row(c).AlignItems(ui.Start).Gap(10).
		Label(fmt.Sprintf("消息条目：#%d", msg.ID)).Role(ui.RoleGroup)
	row.Children(func() {
		if msg.Outgoing {
			ui.Spacer(c).Grow(1)
			if externalTime {
				messageTime(c, msg.TimeLabel)
			}
		} else {
			MessageAvatar(c, p)
		}

		if isMediaKind(msg.Kind) {
			messageMedia(c, msg, p.ThumbnailSource)
		} else {
			Bubble(c, BubbleProps{Text: msg.Text, Outgoing: msg.Outgoing, Status: msg.Status})
		}

		if msg.Outgoing {
			MessageAvatar(c, p)
		} else {
			if externalTime {
				messageTime(c, msg.TimeLabel)
			}
			ui.Spacer(c).Grow(1)
		}
	})
}

// messageTime 渲染文本消息的外置时间：11 DIP、下对齐，label 供布局抓取。
func messageTime(c *ui.Context, text string) {
	ui.Box(c).Label("消息时间").AlignSelf(ui.End).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(c.Theme().TextMuted)
	})
}

// messageMedia 按类型选择媒体容器（docs/034 §5.1）：
// 封面类无 caption、圆形视频、贴纸 → 无气泡直接放消息区；
// 封面类有 caption、条状类 → 圆角 16 的满宽贴边气泡；
// 链接 / 位置 / 投票 / 联系人等 → 固定宽 240 的旧气泡，时间收进气泡内右下。
func messageMedia(c *ui.Context, msg view.MessageRow, thumbnailSource func(string) ui.ImageSource) {
	p := MediaProps{
		Kind: msg.Kind, Media: msg.Media, Caption: msg.Text,
		TimeLabel: msg.TimeLabel, Outgoing: msg.Outgoing, Status: msg.Status,
		ThumbnailSource: thumbnailSource,
	}
	switch {
	case msg.Kind == view.KindSticker:
		p.CaptionColor = c.Theme().Text
		messageSticker(c, p)
	case msg.Kind == view.KindVideoNote:
		p.CaptionColor = c.Theme().Text
		MediaBlock(c, p)
	case isCoverKind(msg.Kind) && msg.Text == "":
		p.CaptionColor = c.Theme().Text
		MediaBlock(c, p)
	case isCoverKind(msg.Kind):
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			Radius: mediaRadiusLarge, Flush: true, HideTicks: true,
			Content: func(c *ui.Context) { MediaBlock(c, p) },
		})
	case isBarKind(msg.Kind):
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			Radius: mediaRadiusLarge, Flush: true,
			// 条状类时间 + 勾在气泡内右下（Default 型，无底色）。
			TimeLabel: msg.TimeLabel,
			Content:   func(c *ui.Context) { MediaBlock(c, p) },
		})
	default:
		// 链接 / 位置 / 投票 / 联系人等未纳入 P1 的类型：固定宽 240 气泡。
		// 时间改到气泡内右下（此前外置时间落在气泡下边缘之外，2026-12-05 修复）。
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			FixedWidth: mediaCardWidth,
			TimeLabel:  msg.TimeLabel,
			Content:    func(c *ui.Context) { MediaBlock(c, p) },
		})
	}
}

// captionOnBubble 返回气泡内 caption 的颜色：outgoing 用 AccentText。
func captionOnBubble(c *ui.Context, outgoing bool) ui.Color {
	if outgoing {
		return c.Theme().AccentText
	}
	return c.Theme().Text
}

// messageSticker 渲染贴纸：永远无气泡。outgoing 的时间胶囊叠右下内侧
// （由 MediaSticker 画），incoming 排在贴纸右下外侧（docs/034 §5.4.5）。
func messageSticker(c *ui.Context, p MediaProps) {
	ui.Column(c).Gap(mediaCaptionSkip).AlignItems(ui.Start).Children(func() {
		if p.Outgoing {
			MediaSticker(c, p)
		} else {
			ui.Row(c).AlignItems(ui.End).Gap(6).Children(func() {
				MediaSticker(c, p)
				mediaTimeCapsule(c, mediaTimeCapsuleProps{
					TimeLabel: p.TimeLabel, Outgoing: false,
					Dark: c.Theme().Dark, Inside: false,
				})
			})
		}
		mediaCaption(c, p)
	})
}

// MessageAvatar 显示消息头像。
// 自己的消息用自己头像；对方消息用发送者头像（群聊里是发言成员，不是群头像）。
// app 已把发送者昵称、首字、颜色、头像路径投影到 MessageRow，这里只渲染。
func MessageAvatar(c *ui.Context, p MessageItemProps) {
	msg := p.Msg
	if msg.Outgoing {
		Avatar(c, AvatarProps{
			Initial: "我",
			Color:   ui.RGB(74, 144, 217),
			Size:    34,
			Source:  loadAvatar(p.AvatarSource, msg.AvatarPath),
			Label:   "头像：我",
		})
		return
	}
	initial := msg.SenderInitial
	if initial == "" {
		// 兼容旧 view 数据：回退到会话头像占位。
		if p.FindChat != nil {
			if chat := p.FindChat(msg.ChatID); chat != nil {
				initial = chat.Initial
			}
		}
	}
	if initial == "" {
		initial = "?"
	}
	Avatar(c, AvatarProps{
		Initial: initial,
		Color:   avatarColor(msg.SenderColor),
		Size:    34,
		Source:  loadAvatar(p.AvatarSource, msg.AvatarPath),
		Label:   "头像：" + msg.SenderName,
	})
}

// MessageListProps 是消息虚拟列表的输入；List/Scroll 由调用方（App）持有，
// 组件只负责每帧设置 Key 并渲染列表项与日期分隔行。
type MessageListProps struct {
	List     *ui.ListState
	Scroll   *ui.ScrollState // 非 nil 时接住列表滚动位置（到顶加载更早由调用方处理）
	Msgs     []view.MessageRow
	FindChat func(chatID int64) *view.ChatRow
	// AvatarSource 是上层注入的本地头像加载器。
	AvatarSource func(path string) ui.ImageSource
	// ThumbnailSource 是上层注入的消息缩略图加载器。
	ThumbnailSource func(path string) ui.ImageSource
	// OnRetry / OnDiscard 用于发送失败的消息（docs/026 §3 outbox）：在气泡下方
	// 显示「重试 / 丢弃」两个文字按钮，未设置回调时不渲染。
	OnRetry   func(messageID int64)
	OnDiscard func(messageID int64)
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
		MessageItem(c, MessageItemProps{Msg: msg, FindChat: p.FindChat,
			AvatarSource: p.AvatarSource, ThumbnailSource: p.ThumbnailSource})
		if msg.Status == view.MessageFailed && (p.OnRetry != nil || p.OnDiscard != nil) {
			failedActions(c, msg, p.OnRetry, p.OnDiscard)
		}
	}).Grow(1).Padding(10, 18).Gap(10)
	if p.Scroll != nil {
		list.TrackScroll(p.Scroll)
	}
}

// failedActions 在发送失败的气泡下方渲染「重试 / 丢弃」：
// 失败消息已写入主库 outbox，重启后仍会以同样的形态出现，用户可在此处理。
func failedActions(c *ui.Context, msg view.MessageRow, onRetry, onDiscard func(int64)) {
	t := c.Theme()
	row := ui.Row(c).Justify(ui.End).Gap(12).Padding(0, bubblePadR(true), 0, 18)
	row.Label("发送失败操作")
	row.Children(func() {
		if onRetry != nil {
			btn := ui.Text(c, "重试").FontSize(11).TextColor(t.Accent)
			btn.Label("重试发送").Role(ui.RoleButton)
			if btn.Clicked() {
				onRetry(int64(msg.ID))
			}
		}
		if onDiscard != nil {
			btn := ui.Text(c, "丢弃").FontSize(11).TextColor(t.TextMuted)
			btn.Label("丢弃未发送消息").Role(ui.RoleButton)
			if btn.Clicked() {
				onDiscard(int64(msg.ID))
			}
		}
	})
}
