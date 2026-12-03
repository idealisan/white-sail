package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// main 渲染三栏主窗口：导航栏 + 会话列表 + 消息区（设置页替换消息区）。
func (a *App) main(c *ui.Context) {
	ui.Row(c).Fill().Grow(1).Children(func() {
		a.navBar(c)
		a.chatPane(c)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			switch a.state.Screen {
			case ScreenSettings:
				a.settings(c)
			case ScreenContacts:
				a.contacts(c)
			default:
				a.conversation(c)
			}
		})
	})
}

// navBar 是左侧固定宽度导航栏。
func (a *App) navBar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(72).FillHeight().Background(t.Surface).Padding(10, 6).Gap(6).Children(func() {
		navItem(c, "会话", a.state.Screen == ScreenMain, func() {
			logAction("navigate", "screen", ScreenMain)
			a.handler.OnNavigate(ScreenMain)
		})
		navItem(c, "联系人", a.state.Screen == ScreenContacts, func() {
			logAction("navigate", "screen", ScreenContacts)
			a.handler.OnNavigate(ScreenContacts)
		})
		navItem(c, "设置", a.state.Screen == ScreenSettings, func() {
			logAction("navigate", "screen", ScreenSettings)
			a.handler.OnNavigate(ScreenSettings)
		})

		ui.Spacer(c).Grow(1)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(6, 4, 0, 4).Children(func() {
			dot := t.TextMuted
			label := "离线"
			switch a.state.Connection {
			case ConnectionConnecting:
				dot, label = t.Warning, "连接中"
			case ConnectionOnline:
				dot, label = t.Success, "在线"
			case ConnectionOffline:
				dot, label = t.Danger, "离线"
			}
			ui.Box(c).Size(9, 9).Radius(5).Background(dot)
			ui.Text(c, label).FontSize(12).TextColor(dot)
		})
	})
}

func navItem(c *ui.Context, label string, active bool, onClick func()) {
	t := c.Theme()
	box := ui.Box(c).Padding(10, 8).Radius(8).Cursor(ui.CursorPointer)
	if active {
		box.Background(t.Accent)
	}
	box.Children(func() {
		textColor := t.Text
		if active {
			textColor = t.AccentText
		}
		ui.Text(c, label).FontSize(13).TextColor(textColor)
	})
	if box.Clicked() {
		onClick()
	}
}

// chatPane 是中栏：搜索、过滤标签与会话虚拟列表。
func (a *App) chatPane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(380).FillHeight().Background(t.Background).Children(func() {
		ui.Row(c).Padding(10, 10, 6, 10).Children(func() {
			search := ui.TextInput(c, &a.d.search).Placeholder("搜索会话...").Grow(1).Label("搜索会话")
			if search.Changed() {
				logAction("chat_search", "query_len", len(a.d.search))
				a.handler.OnSearch(a.d.search)
			}
		})
		ui.Row(c).Padding(0, 10, 10, 10).Children(func() {
			filter := ui.Segmented(c, &a.d.filter, "全部", "未读", "群组").Label("会话过滤")
			if filter.Changed() {
				logAction("chat_filter", "filter", a.d.filter)
				a.handler.OnFilter(ChatFilter(a.d.filter))
			}
		})

		a.chatList.Key = func(i int) any {
			if i < len(a.state.Chats) {
				return a.state.Chats[i].ID
			}
			return i
		}
		ui.List(c, &a.chatList, len(a.state.Chats), func(i int) {
			if i >= len(a.state.Chats) {
				return
			}
			a.chatRow(c, a.state.Chats[i])
		}).Grow(1)
	})
}

// chatRow 是一行会话：左侧头像；中间标题（末尾跟免打扰图标）与摘要；
// 右侧上下两行分别是未读数量和时间。
func (a *App) chatRow(c *ui.Context, chat ChatRow) {
	t := c.Theme()
	selected := chat.ID == a.state.SelectedChatID
	row := ui.Box(c).Height(60).Padding(9, 12).Cursor(ui.CursorPointer).Label(chat.Title)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			avatarColor := colorFromRGB(chat.AvatarColor)
			avatar := ui.Box(c).Size(38, 38).Radius(19).Background(avatarColor).
				AlignItems(ui.Center).Justify(ui.Center)
			avatar.Children(func() {
				ui.Text(c, chat.Initial).FontSize(15).FontWeight(600).TextColor(white)
			})

			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					titleColor := t.Text
					if selected {
						titleColor = t.AccentText
					}
					ui.Text(c, chat.Title).FontSize(14).FontWeight(600).TextColor(titleColor).
						MaxLines(1).Ellipsis("...").Shrink(1).MinWidth(0)
					mutedIcon(c, chat.Muted)
					if chat.IsGroup {
						ui.Box(c).Padding(1, 5).Radius(4).Background(t.SurfaceHover).Shrink(0).Children(func() {
							ui.Text(c, "群").FontSize(10).TextColor(t.TextMuted)
						})
					}
				})
				ui.Text(c, chat.LastMessage).FontSize(12).TextColor(t.TextMuted).
					MaxLines(1).Ellipsis("...")
			})

			ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
				if chat.UnreadCount > 0 {
					badgeBackground := t.Danger
					badgeText := white
					if chat.Muted {
						badgeBackground = t.TextMuted
						badgeText = t.Background
					}
					ui.Box(c).Width(30).Padding(2, 5).Radius(10).Background(badgeBackground).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, formatCount(chat.UnreadCount)).FontSize(11).TextColor(badgeText)
					})
				} else {
					// 保留未读徽标的高度，让时间始终贴在右下角。
					ui.Box(c).Height(17)
				}
				timeColor := t.TextMuted
				if selected {
					timeColor = t.AccentText
				}
				ui.Text(c, chat.TimeLabel).FontSize(11).TextColor(timeColor)
			})
		})
	})
	if row.Clicked() {
		logAction("chat_select", "chat_id", chat.ID)
		a.handler.OnSelectChat(chat.ID)
	}
}

func formatCount(n int) string {
	if n < 0 {
		return ""
	}
	switch {
	case n >= 1_000_000_000:
		return formatCompact(n, 1_000_000_000, "B")
	case n >= 1_000_000:
		return formatCompact(n, 1_000_000, "M")
	case n >= 10_000:
		return formatCompact(n, 1_000, "K")
	}
	return itoa(n)
}

// mutedIcon 在标题末尾绘制带斜线的铃铛；非免打扰会话不占位。
func mutedIcon(c *ui.Context, muted bool) {
	if !muted {
		return
	}
	t := c.Theme()
	icon := ui.Box(c).Size(16, 16).Shrink(0)
	icon.Draw(func(p *ui.Painter, r ui.Rect) {
		var bell ui.Path
		bell.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.72).
			LineTo(r.X+r.W*0.30, r.Y+r.H*0.54).
			QuadTo(r.X+r.W*0.34, r.Y+r.H*0.22, r.X+r.W*0.50, r.Y+r.H*0.22).
			QuadTo(r.X+r.W*0.66, r.Y+r.H*0.22, r.X+r.W*0.70, r.Y+r.H*0.54).
			LineTo(r.X+r.W*0.78, r.Y+r.H*0.72).
			Close()
		p.StrokePath(&bell, 1.3, t.TextMuted)
		var clapper ui.Path
		clapper.MoveTo(r.X+r.W*0.43, r.Y+r.H*0.82).
			QuadTo(r.X+r.W*0.50, r.Y+r.H*0.90, r.X+r.W*0.57, r.Y+r.H*0.82)
		p.StrokePath(&clapper, 1.3, t.TextMuted)
		var slash ui.Path
		slash.MoveTo(r.X+r.W*0.16, r.Y+r.H*0.88).
			LineTo(r.X+r.W*0.84, r.Y+r.H*0.12)
		p.StrokePath(&slash, 1.5, t.TextMuted)
	})
}

func formatCompact(n, unit int, suffix string) string {
	whole := n / unit
	remainder := n % unit
	if remainder > 0 && whole < 10 {
		decimal := remainder * 10 / unit
		if decimal > 0 {
			return itoa(whole) + "." + itoa(decimal) + suffix
		}
	}
	return itoa(whole) + suffix
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// conversation 渲染右栏：会话头部、消息虚拟列表与输入区。
func (a *App) conversation(c *ui.Context) {
	t := c.Theme()
	if a.state.SelectedChatID == 0 || len(a.state.Chats) == 0 {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "从左侧选择一个会话开始聊天").FontSize(15).TextColor(t.TextMuted)
		})
		return
	}

	chat := a.findChat(a.state.SelectedChatID)
	ui.Column(c).Fill().Grow(1).Children(func() {
		ui.Row(c).Height(56).AlignItems(ui.Center).Gap(10).Padding(0, 18).Children(func() {
			avatarColor := uint32(0)
			initial := "?"
			if chat != nil {
				avatarColor, initial = chat.AvatarColor, chat.Initial
			}
			ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(avatarColor)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, initial).FontSize(13).TextColor(white)
			})
			ui.Column(c).Gap(2).Children(func() {
				title := "会话"
				if chat != nil {
					title = chat.Title
				}
				ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(t.Text)
				ui.Text(c, connectionLabel(a.state.Connection)).FontSize(11).TextColor(t.Success)
			})
			ui.Spacer(c).Grow(1)
			ui.Text(c, "···").FontSize(18).TextColor(t.TextMuted)
		})

		if len(a.state.Messages) == 0 {
			ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "还没有消息").FontSize(16).TextColor(t.TextMuted)
				ui.Text(c, "发送第一条消息吧").FontSize(13).TextColor(t.TextMuted)
			})
		} else {
			a.messages(c)
		}
		a.composer(c)
	})
}

func (a *App) findChat(id int64) *ChatRow {
	for i := range a.state.Chats {
		if a.state.Chats[i].ID == id {
			return &a.state.Chats[i]
		}
	}
	return nil
}

func connectionLabel(s ConnectionState) string {
	switch s {
	case ConnectionConnecting:
		return "连接中"
	case ConnectionOnline:
		return "在线"
	default:
		return "离线"
	}
}

// messages 渲染消息虚拟列表；向上滚动到头部自动加载更早消息（AC-04）。
func (a *App) messages(c *ui.Context) {
	t := c.Theme()
	a.messageList.Key = func(i int) any {
		if i < len(a.state.Messages) {
			return a.state.Messages[i].ID
		}
		return i
	}
	a.messageList.FollowEnd = true
	a.messageList.KeepOffset = true

	autoscroll := ui.List(c, &a.messageList, len(a.state.Messages), func(i int) {
		if i >= len(a.state.Messages) {
			return
		}
		msg := a.state.Messages[i]
		if msg.DateLabel != "" {
			ui.Row(c).Justify(ui.Center).Padding(8, 0, 4, 0).Children(func() {
				ui.Text(c, msg.DateLabel).FontSize(11).TextColor(t.TextMuted)
			})
		}
		a.messageBubble(c, msg)
	}).Grow(1).Padding(10, 24).Gap(10)
	autoscroll.TrackScroll(&a.messageScroll)
	if a.state.HasMoreMessages {
		if a.messageScroll.Y <= messageLoadEarlierDIPs {
			if !a.loadEarlierArmed {
				a.loadEarlierArmed = true
				chatID := a.state.SelectedChatID
				scrollY := a.messageScroll.Y
				logAction("messages_load_earlier", "chat_id", chatID, "scroll_y", scrollY)
				// 不在渲染帧内直接改状态；异步交给 app 层处理。
				go a.handler.OnLoadEarlier(chatID)
			}
		} else {
			a.loadEarlierArmed = false
		}
	} else {
		a.loadEarlierArmed = false
	}
}

func (a *App) messageBubble(c *ui.Context, msg MessageRow) {
	t := c.Theme()
	bubbleBackground := t.Surface
	bubbleBorder := t.Border
	if msg.Outgoing {
		bubbleBackground = ui.RGBA(220, 240, 255, 1)
		bubbleBorder = ui.RGB(185, 217, 245)
	}

	ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
		if msg.Outgoing {
			ui.Spacer(c).Grow(1)
		}

		a.messageAvatar(c, msg)

		bubble := ui.Column(c).MaxWidth(460).Padding(9, 14).Radius(10).
			Background(bubbleBackground).Border(1, bubbleBorder)
		bubble.Draw(func(p *ui.Painter, r ui.Rect) {
			drawBubbleTail(p, r, msg.Outgoing, bubbleBackground)
		})
		bubble.Children(func() {
			ui.Text(c, msg.Text).FontSize(13).Selectable().TextColor(t.Text)
			ui.Row(c).Justify(ui.End).Gap(4).Padding(4, 0, 0, 0).Children(func() {
				ui.Text(c, msg.TimeLabel+" "+statusIcon(msg.Status)).FontSize(11).TextColor(t.TextMuted)
			})
		})

		if !msg.Outgoing {
			ui.Spacer(c).Grow(1)
		}
	})
}

// messageAvatar 显示消息头像；群组/频道省略头像但保留空位，尖角仍指向该位置。
func (a *App) messageAvatar(c *ui.Context, msg MessageRow) {
	if msg.Outgoing {
		ui.Box(c).Size(34, 34).Radius(17).Background(ui.RGB(74, 144, 217)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "我").FontSize(13).TextColor(white)
		})
		return
	}
	chat := a.findChat(msg.ChatID)
	if chat == nil || chat.IsGroup {
		ui.Box(c).Size(34, 34).Shrink(0)
		return
	}
	ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(chat.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, chat.Initial).FontSize(13).TextColor(white)
	})
}

// drawBubbleTail 在气泡上沿画一个指向头像的小尖角。
func drawBubbleTail(p *ui.Painter, r ui.Rect, outgoing bool, color ui.Color) {
	var tail ui.Path
	if outgoing {
		tail.MoveTo(r.X+r.W-10, r.Y+1).
			LineTo(r.X+r.W-1, r.Y+1).
			LineTo(r.X+r.W-1, r.Y+11)
	} else {
		tail.MoveTo(r.X+1, r.Y+1).
			LineTo(r.X+10, r.Y+1).
			LineTo(r.X+1, r.Y+11)
	}
	tail.Close()
	p.FillPath(&tail, color)
}

func statusIcon(s MessageStatus) string {
	switch s {
	case MessageSending:
		return "…"
	case MessageSent:
		return "✓"
	case MessageRead:
		return "✓✓"
	case MessageFailed:
		return "!"
	default:
		return ""
	}
}

// composer 是底部输入区：附件占位、多行输入与发送按钮。
func (a *App) composer(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(64).AlignItems(ui.Center).Gap(10).Padding(10, 16).Background(t.Background).Children(func() {
		if ui.Button(c, "+").Clicked() {
			logAction("composer_attach_placeholder", "chat_id", a.state.SelectedChatID)
		}
		in := ui.TextInput(c, &a.d.message).Placeholder("输入消息...").Grow(1).Label("消息")
		send := ui.PrimaryButton(c, "发送").Disabled(strings.TrimSpace(a.d.message) == "")
		if send.Clicked() || in.Submitted() {
			text := strings.TrimSpace(a.d.message)
			if text != "" {
				logAction("message_send", "chat_id", a.state.SelectedChatID, "text_len", len(text))
				a.handler.OnSendText(a.state.SelectedChatID, text)
				a.d.message = ""
			}
		}
	})
}
