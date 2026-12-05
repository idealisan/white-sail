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

// MessageItem 渲染整条消息：一个长方形区域 = 头像 + Bubble（真气泡）+ 外置时间。
// 命名铁律（019 §3）：MessageItem 是列表项，内部真正的气泡叫 Bubble。
// 时间一律在气泡外（2026-12-05 用户要求）：incoming 在气泡右下角、
// outgoing 在气泡左下角，媒体消息同样如此；时间行右侧带上发送状态勾。
// 媒体封面上的时间胶囊只保留给无气泡的媒体（图片 / GIF / 视频无说明文字、
// 圆形视频消息、贴纸），气泡内的媒体不再叠胶囊。
func MessageItem(c *ui.Context, p MessageItemProps) {
	msg := p.Msg
	row := ui.Row(c).AlignItems(ui.Start).Gap(10).
		Label(fmt.Sprintf("消息条目：#%d", msg.ID)).Role(ui.RoleGroup)
	row.Children(func() {
		// 时间一律在气泡外（2026-12-05 用户要求）：outgoing 在气泡左下角、
		// incoming 在气泡右下角，与消息行底边对齐。媒体消息也一样，气泡 / 卡片
		// 内部不再出现消息时间（封面胶囊只留给无气泡的媒体）。
		if msg.Outgoing {
			ui.Spacer(c).Grow(1)
		} else {
			MessageAvatar(c, p)
		}

		// 气泡与时间放在同一个 Row 里，才能做到「时间紧贴气泡、与气泡底边平齐」：
		// 放在外层 Row 里时，气泡下方的状态勾在气泡内绝对定位，时间会落到勾下面。
		ui.Row(c).AlignItems(ui.End).Gap(10).Children(func() {
			if msg.Outgoing {
				messageTimeBelow(c, msg)
			}
			if isMediaKind(msg.Kind) {
				messageMedia(c, msg, p.ThumbnailSource)
			} else {
				// 纯文本消息的勾仍在气泡内右下，气泡外只放时间。
				Bubble(c, BubbleProps{Text: msg.Text, Outgoing: msg.Outgoing, Status: msg.Status})
			}
			if !msg.Outgoing {
				messageTimeBelow(c, msg)
			}
		})

		if msg.Outgoing {
			MessageAvatar(c, p)
		} else {
			ui.Spacer(c).Grow(1)
		}
	})
}

// messageTimeBelow 渲染气泡外的时间（2026-12-05 用户要求统一规则）：
// outgoing 在气泡左下角，后面跟发送状态勾；incoming 在气泡右下角，只有时间。
// 时间紧贴气泡外侧（不在中间空白里），与气泡底边平齐。
func messageTimeBelow(c *ui.Context, msg view.MessageRow) {
	if msg.TimeLabel == "" {
		return
	}
	// 底部留 1 DIP：中文字形的墨迹底边落在基线之上，留白后视觉上才与
	// 气泡（媒体封面）底边平齐；时间仍与气泡同行，不额外占纵向空间。
	box := ui.Box(c).Label("消息时间").AlignSelf(ui.End).Shrink(0).Padding(0, 0, 1, 0)
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, msg.TimeLabel).FontSize(11).TextColor(c.Theme().TextMuted)
			// 媒体消息的勾画在气泡外时间后面；纯文本的勾仍在气泡内，这里不重复。
			if msg.Outgoing && isMediaKind(msg.Kind) {
				StatusTicks(c, StatusTicksProps{
					Outgoing: true, Status: msg.Status, Dark: c.Theme().Dark, Inline: true,
				})
			}
		})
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
// 链接 / 位置 / 投票 / 联系人等 → 固定宽 240 的旧气泡。
// 所有有气泡的媒体都不在气泡内画时间（2026-12-05）：时间统一由
// MessageItem 的气泡外时间行承载；只有无气泡的媒体（封面无说明文字、
// 圆形视频消息、贴纸）保留封面右下角的时间胶囊。
func messageMedia(c *ui.Context, msg view.MessageRow, thumbnailSource func(string) ui.ImageSource) {
	p := MediaProps{
		Kind: msg.Kind, Media: msg.Media, Caption: msg.Text,
		Outgoing: msg.Outgoing, Status: msg.Status,
		ThumbnailSource: thumbnailSource,
		ShrinkToCover:   isCoverKind(msg.Kind) && msg.Text != "",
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
		// 带说明文字的封面：气泡收缩到封面同宽，caption 跟着同宽
		// （2026-12-05 用户要求，不再让封面在满宽气泡里左对齐留右空隙）。
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			Radius: mediaRadiusLarge, Flush: true, HideTicks: true,
			FixedWidth:    mediaCoverBubbleWidth(msg.Kind, msg.Media),
			ShrinkToCover: true,
			Content:       func(c *ui.Context) { MediaBlock(c, p) },
		})
	case isBarKind(msg.Kind):
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			Radius: mediaRadiusLarge, Flush: true, MediaTicks: true,
			Content: func(c *ui.Context) { MediaBlock(c, p) },
		})
	default:
		// 链接 / 位置 / 投票 / 联系人等未纳入 P1 的类型：固定宽 240 的气泡外框
		// （border-box，含左右 padding），内容撑满内容区，不允许越出气泡
		// （2026-12-05 修复：此前卡片又写死 240，加 padding 后右侧溢出）。
		p.CaptionColor = captionOnBubble(c, msg.Outgoing)
		Bubble(c, BubbleProps{
			Outgoing: msg.Outgoing, Status: msg.Status,
			FixedWidth: mediaCardWidth, MediaTicks: true,
			Content: func(c *ui.Context) { MediaBlock(c, p) },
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
