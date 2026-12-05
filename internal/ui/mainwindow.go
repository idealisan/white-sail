package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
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

// navBar 薄包装器：左侧固定宽度导航栏委托给 components.NavBar（019 §5-4）；
// 导航回调里的日志、窄屏栈复位与事件回抛由 App 在回调中接线。
func (a *App) navBar(c *ui.Context) {
	components.NavBar(c, components.NavBarProps{
		AvatarColor:  a.state.Account.AvatarColor,
		Initial:      accountInitial(a.state.Account),
		AvatarPath:   a.state.Account.AvatarPath,
		AvatarSource: a.avatarSource,
		OnAvatarClick: func() {
			logAction("nav_avatar", "screen", ScreenSettings, "section", SettingsAccount)
			a.handler.OnNavigate(ScreenSettings)
			a.handler.OnSettingsSection(SettingsAccount)
		},
		Active: a.state.Screen,
		OnNavigate: func(s Screen) {
			logAction("navigate", "screen", s)
			a.d.stackContent = false
			a.handler.OnNavigate(s)
		},
	})
}

// navAvatar 薄包装器：委托给 components.NavAvatar（019 §5-4）。
func (a *App) navAvatar(c *ui.Context) {
	components.NavAvatar(c, components.NavAvatarProps{
		AvatarColor:  a.state.Account.AvatarColor,
		Initial:      accountInitial(a.state.Account),
		AvatarPath:   a.state.Account.AvatarPath,
		AvatarSource: a.avatarSource,
		OnClick: func() {
			logAction("nav_avatar", "screen", ScreenSettings, "section", SettingsAccount)
			a.handler.OnNavigate(ScreenSettings)
			a.handler.OnSettingsSection(SettingsAccount)
		},
	})
}

// accountInitial 取账户头像的首字：优先显示名首字符，其次用户名首字符，
// 再其次脱敏手机号末位，最后「我」。
func accountInitial(ac Account) string {
	for _, s := range []string{ac.DisplayName, ac.Username} {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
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

// navItem 薄包装器：全宽分格导航项委托给 components.NavItem（019 §5-4）。
// 布局约定（014 AC-41~43 + 2026-12-04 用户反馈）见 components/navbar.go。
func navItem(c *ui.Context, label string, active bool, onClick func()) {
	components.NavItem(c, components.NavItemProps{Label: label, Active: active, OnClick: onClick})
}

// chatPane 薄包装器：中栏（搜索、过滤标签与会话虚拟列表）委托给
// components.ChatListPanel（019 §5-3）；草稿（a.d.search/filter）与列表状态
// 仍由 App 持有，经 props/回调传入，组件不留跨帧状态。
func (a *App) chatPane(c *ui.Context, width float32) {
	components.ChatListPanel(c, components.ChatListPanelProps{
		Width:      width,
		List:       &a.chatList,
		Chats:      a.state.Chats,
		SelectedID: a.state.SelectedChatID,
		Query:      &a.d.search,
		OnSearch: func(query string) {
			logAction("chat_search", "query_len", len(query))
			a.handler.OnSearch(query)
		},
		Filter: &a.d.filter,
		OnFilter: func(filter ChatFilter) {
			logAction("chat_filter", "filter", int(filter))
			a.handler.OnFilter(filter)
		},
		AvatarSource: a.avatarSource,
		OnSelectChat: func(id int64) {
			a.selectChat(id)
		},
	})
}

// chatRow 薄包装器：一行会话（头像/标题/免打扰图标/摘要/未读徽标/时间）委托给
// components.ChatListItem（019 §5-3）。保留未导出方法名，ui_test.go 可直接调用。
func (a *App) chatRow(c *ui.Context, chat ChatRow) {
	components.ChatListItem(c, components.ChatListItemProps{
		Chat:         chat,
		Selected:     chat.ID == a.state.SelectedChatID,
		AvatarSource: a.avatarSource,
		OnSelect: func() {
			a.selectChat(chat.ID)
		},
	})
}

// selectChat 处理会话切换：先把当前会话的输入草稿交给 app 持久化，
// 再切换选中会话（app 会回填目标会话的草稿，docs/026 §3），
// 窄屏下第三列作为覆盖页滑入（AC-38 / AC-39）。
func (a *App) selectChat(id int64) {
	logAction("chat_select", "chat_id", id)
	if from := a.state.SelectedChatID; from != 0 && from != id {
		a.handler.OnDraftChanged(from, a.d.message)
	}
	a.d.message = ""
	// 置 0 表示等待下一次状态同步回填目标会话草稿。
	a.d.draftChatID = 0
	a.handler.OnSelectChat(id)
	// app 会把目标会话的 DraftText 随状态推回来（绑定窗口时经主线程队列，
	// 此处读到的可能仍是上一次快照），因此等下一次状态同步时再回填，见 view()。
	if a.d.mode == modeNarrow {
		a.d.stackContent = true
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

// mutedIcon 薄包装器：委托给 components.MutedIcon（019 §5-3）。
// 在标题末尾绘制带斜线的铃铛；非免打扰会话不占位。
func mutedIcon(c *ui.Context, muted, selected bool) {
	components.MutedIcon(c, muted, selected)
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

// chatInfoBody 薄包装器：第四列主体内容（宽屏列与窄屏覆盖页共用）委托给
// components.ChatInfoPanel（019 §5-4）。
func (a *App) chatInfoBody(c *ui.Context, chat *ChatRow) {
	components.ChatInfoPanel(c, components.ChatInfoPanelProps{Chat: chat, AvatarSource: a.avatarSource})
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
		// 头部委托给 components.ConversationHeader（019 §5-4）；窄屏返回箭头的
		// 日志与栈关闭动画在 OnBack 回调里接线，行为与原 stackBackButton 一致。
		avatarColor := uint32(0)
		initial := "?"
		title := "会话"
		if chat != nil {
			avatarColor, initial, title = chat.AvatarColor, chat.Initial, chat.Title
		}
		components.ConversationHeader(c, components.ConversationHeaderProps{
			Stacked:   stacked,
			BackLabel: "返回会话列表",
			OnBack: func() {
				logAction("stack_back", "source", "button", "kind", "content")
				a.requestStackClose("content")
			},
			AvatarColor: avatarColor,
			Initial:     initial,
			Title:       title,
			Connection:  a.state.Connection,
			OnOpenInfo: func() {
				logAction("chat_info_open", "chat_id", a.state.SelectedChatID)
				a.handler.OnOpenChatInfo()
			},
		})

		if len(a.state.Messages) == 0 {
			ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "还没有消息").FontSize(16).TextColor(t.TextMuted)
				ui.Text(c, "发送第一条消息吧").FontSize(13).TextColor(t.TextMuted)
			})
		} else {
			// 消息区 + 顶部悬浮日期胶囊叠加。
			ui.Column(c).Grow(1).Children(func() {
				a.messages(c)
				a.floatDateCapsule(c)
			})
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

// messages 渲染消息虚拟列表（列表渲染委托给 components.MessageList，019 §5-2）。
//
// 滚动策略（2026-12-05 用户要求）：到顶 / 到底只触发加载，加载完绝不自己
// 滚动。列表用 Key（消息 ID）按 item 锚定，加载更早 / 更晚消息时，用户当前
// 看到的那条消息会被 mygo 保持在原来的屏幕位置，因此画面自然停在原处，
// 新内容插在视口外，等用户主动滚过去才看到。
//
// 视口之外较远的消息由 maybeTrimHistory 交回 app 释放（窗口化），滚回边界时
// 再按需加载。
func (a *App) messages(c *ui.Context) {
	// 加载态：按服务端已读位置打开会话、首屏尚未就绪时，只显示加载提示，
	// 不渲染任何旧数据，避免「先闪最新页再跳回」。
	if a.state.MessagesLoading && len(a.state.Messages) == 0 {
		t := c.Theme()
		ui.Column(c).Fill().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "正在加载消息…").FontSize(13).TextColor(t.TextMuted)
		})
		return
	}
	// 不能用 KeepOffset：加载更早消息时新行插到顶部，按像素偏移保持会让
	// 视图跟着内容平移，用户看不到刚加载的消息。用 Key（消息 ID）按 item
	// 锚定，FollowEnd 在用户离开底部时自动关闭，从而停留在原消息位置。
	a.messageList.KeepOffset = false
	components.MessageList(c, components.MessageListProps{
		List:            &a.messageList,
		Scroll:          &a.messageScroll,
		Msgs:            a.state.Messages,
		FindChat:        a.findChat,
		AvatarSource:    a.avatarSource,
		ThumbnailSource: a.thumbnailSource,
		OnRetry: func(messageID int64) {
			logAction("message_retry", "chat_id", a.state.SelectedChatID)
			a.handler.OnRetrySend(a.state.SelectedChatID, messageID)
		},
		OnDiscard: func(messageID int64) {
			logAction("message_discard", "chat_id", a.state.SelectedChatID)
			a.handler.OnDiscardSend(a.state.SelectedChatID, messageID)
		},
	})
	if a.loadedChatID != a.state.SelectedChatID {
		// 切换会话：复位滚动触发表记，并按服务端已读位置决定停靠点。
		a.loadedChatID = a.state.SelectedChatID
		a.scrolledOnce = false
		a.loadEarlierArmed = false
		a.loadNewerArmed = false
		a.reportedAtEndSet = false
		// 第一条未读 = 已读位置 + 1（与 Telegram Desktop 的 inboxReadBefore 一致）。
		if rp := a.readPositionOf(a.state.SelectedChatID); rp > 0 {
			a.readAnchorID = rp + 1
		} else {
			a.readAnchorID = 0
		}
		a.needRestore = a.readAnchorID > 0
		// 无服务端已读位置时跟随最新一条。
		a.messageList.FollowEnd = !a.needRestore
	}
	if a.messageScroll.MaxY > 0 {
		a.scrolledOnce = true
	}
	// 停到第一条未读：对齐视口中部，上方是已读历史、下方是未读。
	// 与 Telegram Desktop 一致（未读首条在中间）。消息可能异步才到位，
	// 未找到行时保留 needRestore 等下一帧。
	if a.needRestore {
		if row := a.rowOfMessage(a.readAnchorID); row >= 0 {
			a.messageList.FollowEnd = false
			a.messageList.ScrollTo(row, ui.Center)
			a.needRestore = false
		}
	}
	// 参照 tdesktop 的 loadedAtBottom：把「当前是否锚定在最新一条」上报给 app。
	// 只有贴底且下方已无更多时才算锚定最新，实时新消息才会直接进消息窗口；
	// 用户看历史时只更新会话摘要、不把内容塞进缓冲区。
	a.reportViewAtEnd()
	// 加载更早 / 更晚消息后不主动滚动：列表按消息 ID（Key）锚定，用户正在
	// 看的那条会自动留在原处，新内容只出现在视口外。这里不调用任何
	// ScrollTo / ScrollToEnd，避免把画面拽走（AC: 加载消息时 UI 绝不自动滚动）。
	a.maybeLoadEarlier()
	a.maybeLoadNewer()
	// 视口外较远的消息交给 app 从内存释放；回收后 app 会推送新的窗口给界面。
	a.maybeTrimHistory()
}

// reportViewAtEnd 在状态变化时上报「是否锚定最新一条」给 app（每帧判定、
// 只在结果变化时发一次），供实时新消息决定是否追加进窗口。
func (a *App) reportViewAtEnd() {
	chatID := a.state.SelectedChatID
	if chatID == 0 {
		return
	}
	atEnd := a.messageList.AtEnd() && !a.state.HasMoreNewer
	if a.reportedAtEndSet && atEnd == a.lastReportedAtEnd {
		return
	}
	a.lastReportedAtEnd = atEnd
	a.reportedAtEndSet = true
	a.handler.OnViewAtEnd(chatID, atEnd)
}

// maybeTrimHistory 以「整条消息」为单位卸载：只把视口上下各 bufferScreens
// 屏范围内的消息留在内存，范围外的整条消息从 app 的 history 删除（连同它的
// 数据），需要时再从本地缓存或服务端拉回。视口尚未布局、或刚打开会话还没
// 滚动过时先不回收，避免把首屏整页拆散、反复触发。
func (a *App) maybeTrimHistory() {
	if !a.scrolledOnce || !a.trimHistoryEnabled {
		return
	}
	first, last := a.messageList.Visible()
	n := len(a.state.Messages)
	if last < first || n == 0 {
		return
	}
	chatID := a.state.SelectedChatID
	if chatID == 0 || n <= historyMinWindow {
		return
	}
	keep := bufferRows(last - first + 1) // 视口上下各保留的行数（按屏动态算）
	// 视口下面马上要继续加载更晚消息时，下方保留全部（keepBelowRows=0），
	// 否则刚加载的更晚消息会被立刻删掉，一路往下永远到不了最新；
	// 但上方旧历史始终可以回收，这正是「持续刷新消息内存不下降」的根因。
	keepBelowRows := keep
	if a.state.HasMoreNewer {
		keepBelowRows = 0
	}
	// 纯内存裁剪，同步完成即可：避免异步刷新与下一帧判断错位、反复触发。
	a.handler.TrimHistory(chatID, first, last, keep, keepBelowRows)
}

// readPositionOf 返回会话的服务端已读消息 ID；0 表示无记录。
func (a *App) readPositionOf(chatID int64) int64 {
	for _, c := range a.state.Chats {
		if c.ID == chatID {
			return c.ReadPosition
		}
	}
	return 0
}

// floatDateCapsule 在消息区顶部悬浮一个日期胶囊：当可视区「最新一条完整可见
// 的消息」不是今天时，显示它的年月日。让用户在回看历史时知道自己在哪一天。
func (a *App) floatDateCapsule(c *ui.Context) {
	label := a.visibleLatestDayLabel()
	if label == "" {
		return
	}
	t := c.Theme()
	ui.Row(c).Absolute().Top(8).Left(0).Right(0).Justify(ui.Center).Children(func() {
		ui.Box(c).Padding(3, 12).Radius(11).Background(t.SurfaceHover).
			Border(1, t.Border).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
		})
	})
}

// visibleLatestDayLabel 返回可视区最新一条完整可见消息的日期文案；若它是今天则返回空串。
func (a *App) visibleLatestDayLabel() string {
	first, last := a.messageList.Visible()
	msgs := a.state.Messages
	if last < first || last < 0 || last >= len(msgs) {
		return ""
	}
	// 取「完整可见」的最新一条：从 last 往回找，跳过底部未完整显示的行。
	row := last
	for row >= first && row >= 0 && row < len(msgs) {
		m := msgs[row]
		if m.DayKey != "" && m.DayKey != a.state.TodayKey {
			return m.DayLabel
		}
		if m.DayKey != "" {
			return "" // 完整可见的最新一条是今天，不显示胶囊
		}
		row--
	}
	return ""
}

// rowOfMessage 返回消息 ID 在列表中的行号；找不到返回 -1。
func (a *App) rowOfMessage(id int64) int {
	for i, m := range a.state.Messages {
		if m.ID == id {
			return i
		}
	}
	return -1
}

// maybeLoadEarlier 在「离顶部还剩约 preloadScreens 屏」时加载更早消息。
// 按行号判断（一屏 = 当前可见行数），与 tdesktop 用视口高度判断等价：
// 首帧布局尚未完成时先跳过；内容不满一屏时也继续补齐（REQ-01）。
func (a *App) maybeLoadEarlier() {
	if !a.state.HasMoreMessages {
		a.loadEarlierArmed = false
		return
	}
	layoutDone := a.scrolledOnce || a.messageScroll.MaxY > 0
	if !layoutDone {
		return
	}
	first, last := a.messageList.Visible()
	n := len(a.state.Messages)
	if first > loadEarlierRows(last-first+1) && n > 0 {
		a.loadEarlierArmed = false
		return
	}
	if a.loadEarlierArmed {
		return
	}
	a.loadEarlierArmed = true
	chatID := a.state.SelectedChatID
	logAction("messages_load_earlier", "chat_id", chatID, "first_row", first)
	// 不在渲染帧内直接改状态；异步交给 app 层处理。
	go a.handler.OnLoadEarlier(chatID)
}

// maybeLoadNewer 在「离底部还剩约 preloadScreens 屏」时加载更晚消息。
func (a *App) maybeLoadNewer() {
	if !a.state.HasMoreNewer || a.messageScroll.MaxY <= 0 {
		a.loadNewerArmed = false
		return
	}
	first, last := a.messageList.Visible()
	n := len(a.state.Messages)
	if last < n-1-loadEarlierRows(last-first+1) {
		a.loadNewerArmed = false
		return
	}
	if a.loadNewerArmed {
		return
	}
	a.loadNewerArmed = true
	chatID := a.state.SelectedChatID
	logAction("messages_load_newer", "chat_id", chatID, "last_row", last)
	go a.handler.OnLoadNewer(chatID)
}

// messageBubble 薄包装器：整条消息（头像 + 气泡 + 外置时间 + 勾）委托给
// components.MessageItem（019 §5-2）。保留未导出标识符，ui_test.go 与探针可直接调用。
func (a *App) messageBubble(c *ui.Context, msg MessageRow) {
	components.MessageItem(c, components.MessageItemProps{Msg: msg, FindChat: a.findChat,
		AvatarSource: a.avatarSource, ThumbnailSource: a.thumbnailSource})
}

// messageAvatar 薄包装器：委托给 components.MessageAvatar（019 §5-2）。
func (a *App) messageAvatar(c *ui.Context, msg MessageRow) {
	components.MessageAvatar(c, components.MessageItemProps{Msg: msg, FindChat: a.findChat, AvatarSource: a.avatarSource})
}

// bubbleShape 薄包装器：委托给 components.BubbleShape（019 §5-2）。
// 完整路径说明与 017 事故的镜像约束见 components/message.go，行为像素级不变。
func bubbleShape(r ui.Rect, radius float32, outgoing bool) *ui.Path {
	return components.BubbleShape(r, radius, outgoing)
}

// composer 薄包装器：底部输入区委托给 components.InputPanel（019 §5-4）；
// 草稿 a.d.message 由 App 持有，发送回调里记录日志、回抛事件并清空草稿。
func (a *App) composer(c *ui.Context) {
	components.InputPanel(c, components.InputPanelProps{
		Value: &a.d.message,
		OnSend: func(text string) {
			logAction("message_send", "chat_id", a.state.SelectedChatID, "text_len", len(text))
			a.handler.OnSendText(a.state.SelectedChatID, text)
			a.d.message = ""
			// 发送后输入框已清空，下一次同步时按空草稿回填。
			a.d.draftChatID = a.state.SelectedChatID
			a.handler.OnDraftChanged(a.state.SelectedChatID, "")
		},
		OnDraft: func(text string) {
			// 文本变化即持久化（空文本等于删除草稿），已回填的输入框不再被同步覆盖。
			a.d.draftChatID = a.state.SelectedChatID
			a.handler.OnDraftChanged(a.state.SelectedChatID, text)
		},
	})
}
