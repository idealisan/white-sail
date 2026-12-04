package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// main 渲染四区主窗口：窄导航、第二列（会话 / 联系人 / 设置菜单）、
// 第三列内容区，以及覆盖在内容区右侧的第四列详情层。
func (a *App) main(c *ui.Context) {
	ui.Row(c).Fill().Grow(1).Children(func() {
		a.navBar(c)
		a.sidePane(c)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			switch a.state.Screen {
			case ScreenSettings:
				a.settingsContent(c)
			case ScreenContacts:
				a.contactDetail(c)
			default:
				a.conversation(c)
			}
		})
		if a.state.ChatInfoPanel && a.state.Screen == ScreenMain {
			a.chatInfoOverlay(c)
		}
	})
}

// sidePane 是第二列：随导航切换会话列表、联系人列表或设置菜单。
func (a *App) sidePane(c *ui.Context) {
	switch a.state.Screen {
	case ScreenSettings:
		a.settingsPane(c)
	case ScreenContacts:
		a.contactsPane(c)
	default:
		a.chatPane(c)
	}
}

// navBar 是左侧固定宽度导航栏：全宽分格（014），顶部是当前用户头像格，
// 下面依次是会话 / 联系人 / 设置；列底部不再显示在线状态。
func (a *App) navBar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(72).FillHeight().Background(t.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		a.navAvatar(c)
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
	})
}

// navAvatar 渲染第一列顶部的当前用户头像格：72×72 的正方形格内放
// 40×40 圆形首字头像，点击进入「设置 → 账号」（AC-42）。
func (a *App) navAvatar(c *ui.Context) {
	t := c.Theme()
	cell := ui.Box(c).Width(72).Height(72).Cursor(ui.CursorPointer).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		AlignItems(ui.Center).Justify(ui.Center).
		Label("账户").Tooltip("账户设置")
	if cell.Hovered() {
		cell.Background(t.SurfaceHover)
	}
	avatar := ui.Box(c).Size(40, 40).Radius(20).
		Background(colorFromRGB(a.state.Account.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center)
	avatar.Children(func() {
		ui.Text(c, accountInitial(a.state.Account)).FontSize(16).FontWeight(600).TextColor(white)
	})
	if cell.Clicked() {
		logAction("nav_avatar", "screen", ScreenSettings, "section", SettingsAccount)
		a.handler.OnNavigate(ScreenSettings)
		a.handler.OnSettingsSection(SettingsAccount)
	}
}

// accountInitial 取账户头像的首字：优先用户名首字符，其次脱敏手机号末位，最后「我」。
func accountInitial(ac Account) string {
	if s := strings.TrimSpace(ac.Username); s != "" {
		for _, r := range s {
			return string(r)
		}
	}
	if s := strings.TrimSpace(ac.Phone); s != "" {
		for i := len(s) - 1; i >= 0; i-- {
			if s[i] >= '0' && s[i] <= '9' {
				return string(s[i])
			}
		}
	}
	return "我"
}

// navItem 是全宽分格导航项：占满 72 DIP 列宽、高 56、无圆角，底边 1 DIP 分隔线（AC-41）。
func navItem(c *ui.Context, label string, active bool, onClick func()) {
	t := c.Theme()
	box := ui.Box(c).Width(72).Height(56).Radius(0).Cursor(ui.CursorPointer).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		AlignItems(ui.Center).Justify(ui.Center).Label(label)
	if active {
		box.Background(t.Accent)
	} else if box.Pressed() {
		box.Background(t.SurfacePressed)
	} else if box.Hovered() {
		box.Background(t.SurfaceHover)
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
	ui.Column(c).Width(340).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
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
					mutedIcon(c, chat.Muted, selected)
					if chat.IsGroup {
						badgeBackground, badgeText := t.SurfaceHover, t.TextMuted
						if selected {
							// 选中行底色是 Accent，次要标记也跟着换成 AccentText。
							badgeBackground = t.AccentText.Alpha(0.18)
							badgeText = t.AccentText
						}
						ui.Box(c).Padding(1, 5).Radius(4).Background(badgeBackground).Shrink(0).Children(func() {
							ui.Text(c, "群").FontSize(10).TextColor(badgeText)
						})
					}
				})
				// 选中行底色是 Accent，摘要不能再用 TextMuted，否则对比度不足。
				summaryColor := t.TextMuted
				if selected {
					summaryColor = t.AccentText
				}
				ui.Text(c, chat.LastMessage).FontSize(12).TextColor(summaryColor).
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
					// 胶囊形徽标：宽度随数量文字自适应，长数量不贴边。
					ui.Box(c).MinWidth(18).Height(17).Padding(1, 6).Radius(9).
						Shrink(0).Background(badgeBackground).Label("未读数量").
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
// 选中行底色是 Accent，图标改用 AccentText 才看得清。
func mutedIcon(c *ui.Context, muted, selected bool) {
	if !muted {
		return
	}
	t := c.Theme()
	ink := t.TextMuted
	if selected {
		ink = t.AccentText
	}
	icon := ui.Box(c).Size(16, 16).Shrink(0)
	icon.Draw(func(p *ui.Painter, r ui.Rect) {
		var bell ui.Path
		bell.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.72).
			LineTo(r.X+r.W*0.30, r.Y+r.H*0.54).
			QuadTo(r.X+r.W*0.34, r.Y+r.H*0.22, r.X+r.W*0.50, r.Y+r.H*0.22).
			QuadTo(r.X+r.W*0.66, r.Y+r.H*0.22, r.X+r.W*0.70, r.Y+r.H*0.54).
			LineTo(r.X+r.W*0.78, r.Y+r.H*0.72).
			Close()
		p.StrokePath(&bell, 1.3, ink)
		var clapper ui.Path
		clapper.MoveTo(r.X+r.W*0.43, r.Y+r.H*0.82).
			QuadTo(r.X+r.W*0.50, r.Y+r.H*0.90, r.X+r.W*0.57, r.Y+r.H*0.82)
		p.StrokePath(&clapper, 1.3, ink)
		var slash ui.Path
		slash.MoveTo(r.X+r.W*0.16, r.Y+r.H*0.88).
			LineTo(r.X+r.W*0.84, r.Y+r.H*0.12)
		p.StrokePath(&slash, 1.5, ink)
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

// chatInfoOverlay 是覆盖第三列右侧的第四列详情层：默认隐藏，从会话
// 头部菜单打开，不挤压导航栏、列表列或内容区。
func (a *App) chatInfoOverlay(c *ui.Context) {
	chat := a.findChat(a.state.SelectedChatID)
	if chat == nil {
		return
	}
	t := c.Theme()
	kind := "私聊"
	if chat.IsGroup {
		kind = "群组"
	}
	ui.Overlay(c, func() {
		// 第四列贴在窗口右侧；内容区本身已延伸到右边界，所以它只覆盖
		// 第三列，不占位、不挤压前两列。
		panel := ui.Column(c).Width(340).Absolute().Top(0).Bottom(0).Right(0).
			Background(t.Surface).Border(1, t.Border).Padding(22, 24).Gap(14)
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "会话信息").FontSize(18).FontWeight(600).TextColor(t.Text)
				ui.Spacer(c).Grow(1)
				if ui.Button(c, "关闭").Clicked() {
					logAction("chat_info_close", "chat_id", chat.ID)
					a.handler.OnCloseChatInfo()
				}
			})

			ui.Box(c).Size(72, 72).Radius(36).Background(colorFromRGB(chat.AvatarColor)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, chat.Initial).FontSize(28).FontWeight(600).TextColor(white)
			})
			ui.Text(c, chat.Title).FontSize(18).FontWeight(600).TextColor(t.Text).
				MaxLines(2).Ellipsis("...")
			ui.Text(c, kind).FontSize(12).TextColor(t.TextMuted)

			ui.Box(c).Height(1).Background(t.Border)
			settingRow(c, "类型", kind)
			settingRow(c, "未读", unreadLabel(chat.UnreadCount))
			muteLabel := "否"
			if chat.Muted {
				muteLabel = "是"
			}
			settingRow(c, "免打扰", muteLabel)

			ui.Text(c, "这里只展示本地缓存中的会话元数据，不读取消息内容。").
				FontSize(12).TextColor(t.TextMuted).Margin(8, 0, 0, 0)
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			logAction("chat_info_close", "chat_id", chat.ID, "source", "escape")
			a.handler.OnCloseChatInfo()
		}
	})
}

func unreadLabel(n int) string {
	if n <= 0 {
		return "无"
	}
	return formatCount(n)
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
			info := ui.Box(c).Padding(4, 10).Radius(8).Cursor(ui.CursorPointer).
				Label("聊天信息菜单")
			if info.Hovered() {
				info.Background(t.SurfaceHover)
			}
			info.Children(func() {
				ui.Text(c, "···").FontSize(18).TextColor(t.TextMuted)
			})
			if info.Clicked() {
				logAction("chat_info_open", "chat_id", a.state.SelectedChatID)
				a.handler.OnOpenChatInfo()
			}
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
		if t.Dark {
			bubbleBackground = ui.RGB(43, 82, 120)
			bubbleBorder = ui.RGB(58, 104, 148)
		} else {
			bubbleBackground = ui.RGBA(220, 240, 255, 1)
			bubbleBorder = ui.RGB(185, 217, 245)
		}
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

// composer 是底部输入区：多行输入与发送按钮。
func (a *App) composer(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(64).AlignItems(ui.Center).Gap(10).Padding(10, 16).Background(t.Background).Children(func() {
		in := ui.TextInput(c, &a.d.message).Placeholder("输入消息...").Grow(1).Label("消息")
		// 发送键为圆角矩形，只用向上箭头，不再显示文字；无障碍名称仍为「发送」。
		send := ui.PrimaryButton(c, "↑").Width(44).Height(36).Radius(t.Radius).FontSize(18).
			Label("发送").Tooltip("发送").Disabled(strings.TrimSpace(a.d.message) == "")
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
