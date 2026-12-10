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
	"github.com/idealisan/white-sail/pkg/media"
)

// MessageItemProps 是一条消息（列表项）的全部输入。
type MessageItemProps struct {
	Msg view.MessageRow
	// FindChat 解析 incoming 消息发送者所属的会话，用于画头像；
	// 返回 nil（或群组/频道）时头像保留空位，尖角仍指向该位置。
	FindChat func(chatID int64) *view.ChatRow
	// AvatarSource 是上层注入的本地头像加载器；nil 时回退首字母占位。
	AvatarSource func(path string) ui.ImageSource
	// OnMediaPlay 在媒体消息气泡被点击时触发，由上层使用 pkg.media 播放。
	// 圆形视频（KindVideoNote）在 message block 内播放；普通视频（KindVideo）
	// 在单独窗口播放。
	OnMediaPlay func(info *media.MediaInfo)
	// MediaState 媒体播放状态；非 nil 时在气泡内渲染播放器 UI（播放/暂停、进度条、时间）。
	MediaState *media.PlayerState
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

		if isMediaKind(msg.Kind) {
			// 富媒体消息（018-B / 019 §7）：气泡内渲染媒体块 + caption，气泡宽度
			// 固定为 卡片宽 + 左右 padding（不走文本气泡的自动占宽）；气泡背景、
			// 尖角、外置时间与状态勾逻辑与纯文本完全一致（复用 BubbleShape）。
			captionColor := t.Text
			if msg.Outgoing {
				captionColor = t.AccentText
			}
			// 构造媒体信息，用于点击播放。本地文件路径由上层在 OnMediaPlay 中
			// 填入（媒体下载/缓存是后续任务，当前 view 层尚未提供本地路径）。
			// msg.Media 可能为 nil（如纯文本但 Kind 被设为媒体类型），需做空保护。
			var mimeType string
			var sizeBytes int64
			var durationSec int
			var width, height int
			var thumbHint string
			if msg.Media != nil {
				mimeType = msg.Media.MimeType
				sizeBytes = msg.Media.SizeBytes
				durationSec = int(msg.Media.DurationSec)
				width = int(msg.Media.Width)
				height = int(msg.Media.Height)
				thumbHint = msg.Media.ThumbHint
			}
			mediaInfo := &media.MediaInfo{
				Kind:        media.ExtToKind(string(msg.Kind)),
				MimeType:    mimeType,
				SizeBytes:   sizeBytes,
				DurationSec: durationSec,
				Width:       width,
				Height:      height,
				ThumbHint:   thumbHint,
			}
			Bubble(c, BubbleProps{
				Outgoing: msg.Outgoing,
				Status:   msg.Status,
				// mygo 的 Width 是 border-box（含 padding）：FixedWidth 传气泡总宽
				// = 卡片 240 + 左 padding 14 + 右 padding（bubblePadR），
				// 再加尖角 6，像素 bbox ≈ 274 DIP（018-B，media_test 断言）。
				// 2026-12-07 修正：误以为 Width 是内容盒曾传 mediaCardWidth，
				// 实测气泡被压到 240，卡片被挤窄。
				FixedWidth: mediaCardWidth + 14 + bubblePadR(msg.Outgoing),
				Content: func(c *ui.Context) {
					MediaBlock(c, MediaProps{
						Kind: msg.Kind, Media: msg.Media,
						Caption: msg.Text, CaptionColor: captionColor,
					})
					// 有播放状态时，在媒体占位下方渲染播放器 UI。
					if p.MediaState != nil {
						MediaPlayer(c, MediaPlayerProps{
							MediaInfo: mediaInfo,
							State:     p.MediaState,
							OnPlayPause: func() {
								if p.OnMediaPlay != nil {
									p.OnMediaPlay(mediaInfo)
								}
							},
							OnSeek: func(seconds int) {
								// 拖拽进度由上层处理，当前仅占位。
								_ = seconds
							},
						})
					}
				},
				OnClick: func() {
					if p.OnMediaPlay != nil {
						p.OnMediaPlay(mediaInfo)
					}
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

// MessageAvatar 显示消息头像。
// 自己的消息用自己头像；对方消息用发送者头像（群聊里是发言成员，不是群头像）。
// 已注销用户绘制空白头像；频道消息通过 FindChat 回退到会话（频道）头像占位。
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
	// 已注销/不存在的用户：绘制空白头像，不显示首字。
	if msg.SenderDeleted {
		Avatar(c, AvatarProps{
			Initial: "",
			Color:   avatarColor(msg.SenderColor),
			Size:    34,
			Source:  nil,
			Label:   "头像：已注销用户",
		})
		return
	}
	initial := msg.SenderInitial
	if initial == "" {
		// 兼容旧 view 数据：回退到会话头像占位（频道消息用频道头像）。
		if p.FindChat != nil {
			if chat := p.FindChat(msg.ChatID); chat != nil {
				initial = chat.Initial
			}
		}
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
		MessageItem(c, MessageItemProps{Msg: msg, FindChat: p.FindChat, AvatarSource: p.AvatarSource})
	}).Grow(1).Padding(10, 18).Gap(10)
	if p.Scroll != nil {
		list.TrackScroll(p.Scroll)
	}
}
