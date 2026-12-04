package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// main 渲染主窗口（013 自适应布局）：第一列固定 72 DIP；宽屏第四列参与布局，
// 窄屏按“第二 → 第三 → 第四”的栈关系覆盖，优先保留右侧、上层区域。
func (a *App) main(c *ui.Context) {
	w, _ := c.Size()
	mode := a.currentMode(w)
	a.d.mode = mode
	stackRendered := false
	ui.Row(c).Fill().Grow(1).Children(func() {
		a.navBar(c)
		switch mode {
		case modeFour:
			// 四列并排：第四列固定 340 参与布局，第三列宽度过渡收窄（AC-37）。
			a.sidePane(c, listW)
			a.contentColumn(c, w-navW-listW-detailW)
			a.chatInfoColumn(c)
		case modeThree:
			a.sidePane(c, listW)
			a.contentColumn(c, w-navW-listW)
		case modeListDetail:
			// 第二 + 第四：第四列覆盖第三列（AC-38）。
			a.sidePane(c, listW)
			stackRendered = true
			a.chatInfoStackPage(c, w-navW-listW)
		case modeDetail:
			// 仅第四列：覆盖第二、第三列（AC-38）。
			stackRendered = true
			a.chatInfoStackPage(c, w-navW)
		default:
			// 窄屏：默认显示第二列；点击条目后第三列作为覆盖页滑入。
			if a.d.stackContent {
				a.sidePane(c, w-navW)
				stackRendered = true
				a.contentStackPage(c, w-navW)
			} else {
				a.sidePane(c, w-navW)
			}
		}
	})
	if !stackRendered {
		a.resetStackAnim()
	}
}

// sidePane 是第二列：随导航切换会话列表、联系人列表或设置菜单。
func (a *App) sidePane(c *ui.Context, width float32) {
	switch a.state.Screen {
	case ScreenSettings:
		a.settingsPane(c, width)
	case ScreenContacts:
		a.contactsPane(c, width)
	default:
		a.chatPane(c, width)
	}
}

// navBar 是左侧固定宽度导航栏：全宽分格（014），顶部是当前用户头像格，
// 下面依次是会话 / 联系人 / 设置；列底部不再显示在线状态。
func (a *App) navBar(c *ui.Context) {
	t := c.Theme()
	// 第一列只保留右侧 1 DIP 竖边框；格子之间不再画横分隔线
	// （2026-12-04 用户要求：hover 时背景色变化即可，不要分割线）。
	ui.Column(c).Width(72).FillHeight().Background(t.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		a.navAvatar(c)
		navItem(c, "会话", a.state.Screen == ScreenMain, func() {
			logAction("navigate", "screen", ScreenMain)
			a.d.stackContent = false
			a.handler.OnNavigate(ScreenMain)
		})
		navItem(c, "联系人", a.state.Screen == ScreenContacts, func() {
			logAction("navigate", "screen", ScreenContacts)
			a.d.stackContent = false
			a.handler.OnNavigate(ScreenContacts)
		})
		navItem(c, "设置", a.state.Screen == ScreenSettings, func() {
			logAction("navigate", "screen", ScreenSettings)
			a.d.stackContent = false
			a.handler.OnNavigate(ScreenSettings)
		})
	})
}

// navAvatar 渲染第一列顶部的当前用户头像格：72×72 的正方形格内放
// 40×40 圆形首字头像，点击进入「设置 → 账号」（AC-42）。
func (a *App) navAvatar(c *ui.Context) {
	t := c.Theme()
	cell := ui.Box(c).Width(72).Height(72).Cursor(ui.CursorPointer).
		AlignItems(ui.Start).Justify(ui.Center).Padding(0, 0, 0, 12).
		Label("账户").Tooltip("账户设置")
	if cell.Hovered() {
		cell.Background(t.SurfaceHover)
	}
	cell.Children(func() {
		avatar := ui.Box(c).Size(40, 40).Radius(20).
			Background(colorFromRGB(a.state.Account.AvatarColor)).
			AlignItems(ui.Center).Justify(ui.Center)
		avatar.Children(func() {
			ui.Text(c, accountInitial(a.state.Account)).FontSize(16).FontWeight(600).TextColor(white)
		})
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
// navItem 是导航格（014 AC-41~43 + 2026-12-04 用户反馈）：内容左对齐（左距 12 DIP，
// 垂直居中）；激活态不用整格实心 Accent，而用 Accent 的浅色（低透明度）底 +
// Accent 色文字标记。
func navItem(c *ui.Context, label string, active bool, onClick func()) {
	t := c.Theme()
	// 无底边框：格间不再画横分隔线（2026-12-04 用户反馈）。
	box := ui.Box(c).Width(72).Height(56).Radius(0).Cursor(ui.CursorPointer).
		AlignItems(ui.Start).Justify(ui.Center).Padding(0, 0, 0, 12).Label(label)
	if active {
		box.Background(t.Accent.Alpha(0.14))
	} else if box.Pressed() {
		box.Background(t.SurfacePressed)
	} else if box.Hovered() {
		box.Background(t.SurfaceHover)
	}
	box.Children(func() {
		textColor := t.Text
		if active {
			textColor = t.Accent
		}
		ui.Text(c, label).FontSize(13).TextColor(textColor)
	})
	if box.Clicked() {
		onClick()
	}
}

// chatPane 是中栏：搜索、过滤标签与会话虚拟列表。
func (a *App) chatPane(c *ui.Context, width float32) {
	t := c.Theme()
	ui.Column(c).Width(width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(10, 10, 6, 10).Children(func() {
			// 搜索框为胶囊形（pill）：高 36、圆角 18 = 高的一半，左右两侧呈半圆
			// （2026-12-04 用户要求，不再是圆角矩形）。
			// Padding 上下 5/7（默认 6/6）：像素实测默认 padding 下文字墨水中心偏下 1 DIP
			// （line box 居中但 baseline 偏下），上减 1、下加 1 正好抵消（2026-12-04 修订）。
			search := ui.TextInput(c, &a.d.search).Placeholder("搜索会话...").Grow(1).Height(36).Radius(18).
				Padding(5, 10, 7, 10).Label("搜索会话")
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
		// 窄屏下选中会话后第三列作为覆盖页滑入（AC-38 / AC-39）。
		if a.d.mode == modeNarrow {
			a.d.stackContent = true
		}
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

// chatInfoColumn 是宽屏（W ≥ 1112）下的第四列：作为普通布局列固定 340 DIP，
// 第三列自动收窄（AC-37）；保留「关闭」按钮。
func (a *App) chatInfoColumn(c *ui.Context) {
	chat := a.findChat(a.state.SelectedChatID)
	if chat == nil {
		return
	}
	t := c.Theme()
	// BorderWidth 是 CSS 顺序 (top,right,bottom,left)：之前写的 (1,0,0,0) 画的是
	// 顶部横线（2026-12-04 用户反馈第四区域顶部多余细线），改为左侧竖边框 (0,0,0,1)，
	// 与其他三列一样只有列间竖线、没有顶部线。
	col := ui.Column(c).Width(detailW).FillHeight().Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Padding(22, 24).Gap(14)
	col.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "会话信息").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, "关闭").Clicked() {
				logAction("chat_info_close", "chat_id", chat.ID, "source", "button")
				a.handler.OnCloseChatInfo()
			}
		})
		a.chatInfoBody(c, chat)
	})
}

// chatInfoStackPage 是窄屏下的第四列覆盖页：从右侧滑入，左上角为返回箭头（AC-38/39/40）。
func (a *App) chatInfoStackPage(c *ui.Context, pageW float32) {
	chat := a.findChat(a.state.SelectedChatID)
	if chat == nil {
		return
	}
	t := c.Theme()
	ui.Overlay(c, func() {
		page := ui.Column(c).Width(pageW).Absolute().Top(0).Bottom(0).Right(0).
			Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border). // 左侧竖边框，无顶部线（同 chatInfoColumn）
			Padding(22, 24).Gap(14)
		a.stackSlide(page, pageW)
		page.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				a.stackBackButton(c, "返回会话", "detail")
				ui.Text(c, "会话信息").FontSize(18).FontWeight(600).TextColor(t.Text)
			})
			a.chatInfoBody(c, chat)
		})
		if page.OverlayShortcut(0, ui.KeyEscape) {
			logAction("chat_info_close", "chat_id", chat.ID, "source", "escape")
			a.requestStackClose("detail")
		}
	})
}

// chatInfoBody 是第四列的主体内容（宽屏列与窄屏覆盖页共用）。
func (a *App) chatInfoBody(c *ui.Context, chat *ChatRow) {
	t := c.Theme()
	kind := "私聊"
	if chat.IsGroup {
		kind = "群组"
	}
	ui.Box(c).Size(72, 72).Radius(36).Background(colorFromRGB(chat.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, chat.Initial).FontSize(28).FontWeight(600).TextColor(white)
	})
	ui.Text(c, chat.Title).FontSize(18).FontWeight(600).TextColor(t.Text).
		MaxLines(2).Ellipsis("...")
	ui.Text(c, kind).FontSize(12).TextColor(t.TextMuted)

	// 头像区与设置行之间不画 1 DIP 分割线（2026-12-04 用户反馈：多余）。
	settingRow(c, "类型", kind)
	settingRow(c, "未读", unreadLabel(chat.UnreadCount))
	muteLabel := "否"
	if chat.Muted {
		muteLabel = "是"
	}
	settingRow(c, "免打扰", muteLabel)

	ui.Text(c, "这里只展示本地缓存中的会话元数据，不读取消息内容。").
		FontSize(12).TextColor(t.TextMuted).Margin(8, 0, 0, 0)
}

// contentStackPage 是窄屏下第三列的覆盖页：从右侧滑入，头部带返回箭头，
// 返回时只隐藏覆盖页、保留选中对象（AC-38/39/40）。
func (a *App) contentStackPage(c *ui.Context, pageW float32) {
	t := c.Theme()
	ui.Overlay(c, func() {
		page := ui.Column(c).Width(pageW).Absolute().Top(0).Bottom(0).Right(0).
			Background(t.Background).BorderWidth(0, 0, 0, 1).BorderColor(t.Border) // 左侧竖边框，无顶部线
		a.stackSlide(page, pageW)
		page.Children(func() {
			a.contentBody(c)
		})
		if page.OverlayShortcut(0, ui.KeyEscape) {
			logAction("stack_back", "source", "escape")
			a.requestStackClose("content")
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
// stacked 为 true 时是窄屏覆盖页，头部左侧显示返回箭头（AC-39）。
func (a *App) conversation(c *ui.Context, stacked bool) {
	t := c.Theme()
	if a.state.SelectedChatID == 0 || len(a.state.Chats) == 0 {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "从左侧选择一个会话开始聊天").FontSize(15).TextColor(t.TextMuted)
		})
		return
	}

	chat := a.findChat(a.state.SelectedChatID)
	ui.Column(c).Fill().Grow(1).Children(func() {
		// 头部下方 1 DIP 分隔线，与消息区、输入区分层（2026-12-04 修订）。
		ui.Row(c).Height(56).AlignItems(ui.Center).Gap(10).Padding(0, 18).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			if stacked {
				a.stackBackButton(c, "返回会话列表", "content")
			}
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
				// 连接状态按实际状态着色：在线绿、连接中橙、离线灰（2026-12-04 修订，
				// 之前一律绿色，离线也显示绿字）。
				statusColor := t.Success
				switch a.state.Connection {
				case ConnectionConnecting:
					statusColor = t.Warning
				case ConnectionOffline:
					statusColor = t.TextMuted
				}
				ui.Text(c, connectionLabel(a.state.Connection)).FontSize(11).TextColor(statusColor)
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
			// 日期行不再自带上下内边距，行间距统一交给列表的 Gap（2026-12-04 修订）。
			ui.Row(c).Justify(ui.Center).Padding(2, 0).Children(func() {
				ui.Text(c, msg.DateLabel).FontSize(11).TextColor(t.TextMuted)
			})
		}
		a.messageBubble(c, msg)
	}).Grow(1).Padding(10, 18).Gap(10)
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

	// 自己的消息：头像在气泡右侧；对方的消息：头像在气泡左侧。
	// 气泡+尖角是同一条路径（bubbleShape），填充和描边各一次，
	// 边框沿尖角连续，不会断。
	// 头像与气泡间隔 10 DIP，尖端伸出 6 DIP，与头像之间留 4 DIP 缝隙
	// （2026-12-04 修订：原 Gap 8 + tip 7 只剩 1 DIP，看着太紧）。
	//
	// 时间放到气泡外部、下对齐（2026-12-04 用户要求，mygo 原型渲染确认过）：
	// 对方消息时间在气泡右侧，我的消息时间在气泡左侧。
	// 我的消息的状态勾放在气泡内部右下角（Absolute 脱离布局流，不再单独一行）；
	// outgoing 气泡右 padding 从 14 加到 34，给勾留出空间，避免遮挡正文。
	ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
		if msg.Outgoing {
			ui.Spacer(c).Grow(1)
			ui.Text(c, msg.TimeLabel).FontSize(11).TextColor(t.TextMuted).AlignSelf(ui.End)
		} else {
			a.messageAvatar(c, msg)
		}

		padR := float32(14)
		if msg.Outgoing {
			padR = 34
		}
		bubble := ui.Column(c).MaxWidth(460).Padding(9, padR, 9, 14).Radius(10)
		bubble.Draw(func(p *ui.Painter, r ui.Rect) {
			shape := bubbleShape(r, 10, msg.Outgoing)
			p.FillPath(shape, bubbleBackground)
			p.StrokePath(shape, 1, bubbleBorder)
		})
		bubble.Children(func() {
			ui.Text(c, msg.Text).FontSize(13).Selectable().TextColor(t.Text)
			// 状态勾只显示在自己发出的消息上，对方消息不显示（2026-12-04 用户要求）。
			// 已读双勾 = 两个 Text，第二个负左 Margin -13 DIP：像素实测 11px「✓」的
			// box 宽（advance）≈11 DIP、勾墨水宽≈4 DIP、行 Gap=4，故 -13 后两勾中心距
			// = 11+4-13 = 2 DIP = 勾宽的一半，即相互重叠 1/2。注意 Margin 是 CSS 顺序
			// (top,right,bottom,left)，负值要写在第四个参数（此前写成第一个曾只向上偏移）。
			// 勾用浅绿色，深色主题换亮绿（2026-12-04 用户要求）。
			if msg.Outgoing {
				tick := ui.Hex("#22c55e") // 浅绿（浅色主题）
				if t.Dark {
					tick = ui.Hex("#4ade80") // 亮绿（深色主题）
				}
				ui.Row(c).Absolute().Right(8).Bottom(5).Gap(4).Children(func() {
					switch msg.Status {
					case MessageRead:
						ui.Text(c, "✓").FontSize(11).TextColor(tick)
						ui.Text(c, "✓").FontSize(11).TextColor(tick).Margin(0, 0, 0, -13)
					case MessageSent:
						ui.Text(c, "✓").FontSize(11).TextColor(tick)
					case MessageSending:
						ui.Text(c, "…").FontSize(11).TextColor(t.TextMuted)
					case MessageFailed:
						ui.Text(c, "!").FontSize(11).TextColor(t.Danger)
					}
				})
			}
		})

		if msg.Outgoing {
			a.messageAvatar(c, msg)
		} else {
			ui.Text(c, msg.TimeLabel).FontSize(11).TextColor(t.TextMuted).AlignSelf(ui.End)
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

// bubbleShape 生成“圆角矩形 + 指向头像的尖角”的单一路径。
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
func bubbleShape(r ui.Rect, radius float32, outgoing bool) *ui.Path {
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

// composer 是底部输入区：多行输入与发送按钮。
func (a *App) composer(c *ui.Context) {
	t := c.Theme()
	// 顶部 1 DIP 分隔线，与消息区分层（2026-12-04 修订）。
	ui.Row(c).Height(64).AlignItems(ui.Center).Gap(10).Padding(10, 16).Background(t.Background).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		// 输入框与发送键等高 40 DIP、垂直对齐（2026-12-04 修订：之前高度不一致）。
		// 输入框同样 Padding 上下 5/7，文字纵向居中（同搜索框，2026-12-04 修订）。
		in := ui.TextInput(c, &a.d.message).Placeholder("输入消息...").Grow(1).Height(40).
			Padding(5, 10, 7, 10).Label("消息")
		// 发送键为圆角矩形，箭头用 SVG 绘制（方案 A：线性圆头，线宽 2），
		// 不再使用字符；无障碍名称仍为「发送」。
		// Padding 左右 12（默认 14）：按钮内容区宽 44-24=20，恰好放下 20px 箭头；
		// 默认 14 时内容区只剩 16，箭头溢出，justify center 在溢出时退化为 start，
		// 箭头整体右偏 2 DIP（2026-12-04 像素实测 dx=+2.00），改窄 padding 后居中。
		send := ui.PrimaryButton(c, "").Width(44).Height(40).Radius(t.Radius).Padding(6, 12).
			AlignItems(ui.Center).Justify(ui.Center).
			Label("发送").Tooltip("发送").Disabled(strings.TrimSpace(a.d.message) == "")
		send.Children(func() {
			ui.Icon(c, sendArrowSVG).Size(20, 20)
		})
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
