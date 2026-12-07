package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// main 渲染主窗口：顶层布局编排已下沉到 components.MainScreen（docs/035 v2 A7）；
// App 只负责组装 props 与提供子窗格渲染回调，自身只做事件路由。
func (a *App) main(c *ui.Context) {
	components.MainScreen(c, components.MainScreenProps{
		State:               a.state,
		Handler:             a.handler,
		AvatarSrc:           a.avatarSource,
		Mode:                &a.d.mode,
		StackContent:        &a.d.stackContent,
		StackShown:          &a.d.stackShown,
		StackClosing:        &a.d.stackClosing,
		CloseFired:          &a.d.closeFired,
		ClosingKind:         &a.d.closingKind,
		PanelAnim:           &a.d.panelAnim,
		LastPanel:           &a.d.lastPanel,
		RenderChatPane:      a.chatPane,
		RenderContactsPane:  a.contactsPane,
		RenderSettingsPane:  a.settingsPane,
		RenderContentColumn: a.contentColumn,
		RenderChatInfoColumn: func(c *ui.Context) {
			components.ChatInfoColumn(c, components.ChatInfoColumnProps{
				Chat:         a.findChat(a.state.SelectedChatID),
				AvatarSource: a.avatarSource,
				OnClose: func() {
					logAction("chat_info_close", "chat_id", a.state.SelectedChatID, "source", "button")
					a.handler.OnCloseChatInfo()
				},
			})
		},
		RenderChatInfoStackPage: func(c *ui.Context, pageW float32) {
			components.ChatInfoStackPage(c, components.ChatInfoStackPageProps{
				Chat:         a.findChat(a.state.SelectedChatID),
				PageW:        pageW,
				AvatarSource: a.avatarSource,
				StackSlide:   a.stackSlide,
				BackButton: func(c *ui.Context, label string) {
					a.stackBackButton(c, label, "detail")
				},
				OnBack: func() {
					logAction("chat_info_close", "chat_id", a.state.SelectedChatID, "source", "escape")
					a.requestStackClose("detail")
				},
			})
		},
		RenderContentStackPage: func(c *ui.Context, pageW float32) {
			components.ContentStackPage(c, components.ContentStackPageProps{
				PageW:      pageW,
				StackSlide: a.stackSlide,
				OnBack: func() {
					logAction("stack_back", "source", "escape")
					a.requestStackClose("content")
				},
				Body: a.contentBody,
			})
		},
	})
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
			logAction("chat_select", "chat_id", id)
			a.handler.OnSelectChat(id)
			// 窄屏下选中会话后第三列作为覆盖页滑入（AC-38 / AC-39）。
			if a.d.mode == components.ModeNarrow {
				a.d.stackContent = true
			}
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
			logAction("chat_select", "chat_id", chat.ID)
			a.handler.OnSelectChat(chat.ID)
			// 窄屏下选中会话后第三列作为覆盖页滑入（AC-38 / AC-39）。
			if a.d.mode == components.ModeNarrow {
				a.d.stackContent = true
			}
		},
	})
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

func unreadLabel(n int) string {
	if n <= 0 {
		return "无"
	}
	return formatCount(n)
}

// conversation 薄包装器：第三列对话区（会话头部、消息虚拟列表与输入区）委托给
// components.Conversation（docs/035 v2 A7）；App 只提供投影数据、跨帧状态与事件回调。
func (a *App) conversation(c *ui.Context, stacked bool) {
	components.Conversation(c, components.ConversationProps{
		Stacked:         stacked,
		Chats:           a.state.Chats,
		SelectedChatID:  a.state.SelectedChatID,
		Messages:        a.state.Messages,
		MessagesLoading: a.state.MessagesLoading,
		HasMoreMessages: a.state.HasMoreMessages,
		HasMoreNewer:    a.state.HasMoreNewer,
		TodayKey:        a.state.TodayKey,
		Connection:      a.state.Connection,
		View:            &a.messageView,
		Draft:           &a.d.message,
		AvatarSource:    a.avatarSource,
		OnBack: func() {
			logAction("stack_back", "source", "button", "kind", "content")
			a.requestStackClose("content")
		},
		OnOpenInfo: func() {
			logAction("chat_info_open", "chat_id", a.state.SelectedChatID)
			a.handler.OnOpenChatInfo()
		},
		OnLoadEarlier: func(chatID int64) {
			a.handler.OnLoadEarlier(chatID)
		},
		OnLoadNewer: func(chatID int64) {
			a.handler.OnLoadNewer(chatID)
		},
		OnSend: func(text string) {
			logAction("message_send", "chat_id", a.state.SelectedChatID, "text_len", len(text))
			a.handler.OnSendText(a.state.SelectedChatID, text)
			a.d.message = ""
		},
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

// messageBubble 薄包装器：整条消息（头像 + 气泡 + 外置时间 + 勾）委托给
// components.MessageItem（019 §5-2）。保留未导出标识符，ui_test.go 与探针可直接调用。
func (a *App) messageBubble(c *ui.Context, msg MessageRow) {
	components.MessageItem(c, components.MessageItemProps{Msg: msg, FindChat: a.findChat, AvatarSource: a.avatarSource})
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
