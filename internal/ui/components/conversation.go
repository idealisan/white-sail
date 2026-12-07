// Package components：第三列对话区（会话头 + 消息虚拟列表 + 输入区）。
//
// 渲染结构与滚动/加载副作用从 internal/ui 下沉（docs/035 v2 A7）；跨帧状态
// 由 App 持有的 MessageViewState 经 props 传入，组件本身不留跨帧状态。
package components

import (
	"log/slog"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// messageLoadEarlierDIPs 是消息列表顶部触发加载更早消息的距离。
const messageLoadEarlierDIPs = 120

// MessageViewState 是消息列表的跨帧渲染状态，由 App 持有、组件只读写。
// 切换会话时由 Conversation 复位滚动触发标记。
type MessageViewState struct {
	List   ui.ListState
	Scroll ui.ScrollState

	// LoadEarlierArmed / LoadNewerArmed 防止同一滚动位置每帧重复触发加载。
	LoadEarlierArmed bool
	LoadNewerArmed   bool
	// ScrolledOnce 表示消息列表已经完成过一次布局（MaxY > 0），
	// 用于区分「首帧还没布局」和「内容真的不满一屏」。
	ScrolledOnce bool
	// LoadedChatID 记录当前消息列表对应的会话。
	LoadedChatID int64
	// PrevMsgCount / PrevChatID 用于检测「加载更早消息导致列表变长」。
	PrevMsgCount int
	PrevChatID   int64
	// ReadAnchorID 是当前会话的 Telegram 服务端已读消息 ID；0 表示跟随最新。
	ReadAnchorID int64
	// NeedRestore 为真时，下一帧把列表滚到 ReadAnchorID。
	NeedRestore bool
}

// ConversationProps 是第三列对话区的输入。
type ConversationProps struct {
	// Stacked 为 true 时是窄屏覆盖页，头部左侧显示返回箭头（AC-39）。
	Stacked bool

	Chats          []view.ChatRow
	SelectedChatID int64
	Messages       []view.MessageRow
	// MessagesLoading 为真且暂无消息时只显示加载提示，不渲染旧数据。
	MessagesLoading bool
	HasMoreMessages bool
	HasMoreNewer    bool
	TodayKey        string
	Connection      view.ConnectionState

	// View 是跨帧消息列表状态（App 持有）。
	View *MessageViewState
	// Draft 是输入草稿（App 持有）。
	Draft *string

	AvatarSource func(path string) ui.ImageSource
	// OnBack 在窄屏头部返回按钮点击时触发；日志与栈关闭动画由调用方接线。
	OnBack func()
	// OnOpenInfo 在右上角「···」菜单按钮点击时触发。
	OnOpenInfo func()
	// OnLoadEarlier / OnLoadNewer 在滚动到顶/底触发；调用方异步回抛事件。
	OnLoadEarlier func(chatID int64)
	OnLoadNewer   func(chatID int64)
	// OnSend 在发送消息时触发；草稿清空由调用方在回调里做。
	OnSend func(text string)
}

// Conversation 渲染第三列对话区：会话头部、消息虚拟列表与输入区。
func Conversation(c *ui.Context, p ConversationProps) {
	t := c.Theme()
	if p.SelectedChatID == 0 || len(p.Chats) == 0 {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "从左侧选择一个会话开始聊天").FontSize(15).TextColor(t.TextMuted)
		})
		return
	}

	chat := findChatRow(p.Chats, p.SelectedChatID)
	ui.Column(c).Fill().Grow(1).Children(func() {
		avatarColor := uint32(0)
		initial := "?"
		title := "会话"
		if chat != nil {
			avatarColor, initial, title = chat.AvatarColor, chat.Initial, chat.Title
		}
		ConversationHeader(c, ConversationHeaderProps{
			Stacked:     p.Stacked,
			BackLabel:   "返回会话列表",
			OnBack:      p.OnBack,
			AvatarColor: avatarColor,
			Initial:     initial,
			Title:       title,
			Connection:  p.Connection,
			OnOpenInfo:  p.OnOpenInfo,
		})

		if len(p.Messages) == 0 {
			ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "还没有消息").FontSize(16).TextColor(t.TextMuted)
				ui.Text(c, "发送第一条消息吧").FontSize(13).TextColor(t.TextMuted)
			})
		} else {
			// 消息区 + 顶部悬浮日期胶囊叠加。
			ui.Column(c).Grow(1).Children(func() {
				conversationMessages(c, p)
				floatDateCapsule(c, p)
			})
		}
		InputPanel(c, InputPanelProps{Value: p.Draft, OnSend: p.OnSend})
	})
}

// findChatRow 按 ID 在投影会话列表中查找；返回切片元素指针。
func findChatRow(chats []view.ChatRow, id int64) *view.ChatRow {
	for i := range chats {
		if chats[i].ID == id {
			return &chats[i]
		}
	}
	return nil
}

// conversationMessages 渲染消息虚拟列表；向上滚动到头部自动加载更早消息（AC-04）。
func conversationMessages(c *ui.Context, p ConversationProps) {
	// 加载态：按服务端已读位置打开会话、首屏尚未就绪时，只显示加载提示，
	// 不渲染任何旧数据，避免「先闪最新页再跳回」。
	if p.MessagesLoading && len(p.Messages) == 0 {
		t := c.Theme()
		ui.Column(c).Fill().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "正在加载消息…").FontSize(13).TextColor(t.TextMuted)
		})
		return
	}
	v := p.View
	if v == nil {
		v = &MessageViewState{}
	}
	// 不能用 KeepOffset：加载更早消息时新行插到顶部，按像素偏移保持会让
	// 视图跟着内容平移，用户看不到刚加载的消息。用 Key（消息 ID）按 item
	// 锚定，FollowEnd 在用户离开底部时自动关闭，从而停留在原消息位置。
	v.List.KeepOffset = false
	MessageList(c, MessageListProps{
		List:         &v.List,
		Scroll:       &v.Scroll,
		Msgs:         p.Messages,
		FindChat:     func(chatID int64) *view.ChatRow { return findChatRow(p.Chats, chatID) },
		AvatarSource: p.AvatarSource,
	})
	if v.LoadedChatID != p.SelectedChatID {
		// 切换会话：复位滚动触发表记，并按服务端已读位置决定停靠点。
		v.LoadedChatID = p.SelectedChatID
		v.ScrolledOnce = false
		v.LoadEarlierArmed = false
		v.LoadNewerArmed = false
		// 第一条未读 = 已读位置 + 1（与 Telegram Desktop 的 inboxReadBefore 一致）。
		if rp := readPositionOf(p.Chats, p.SelectedChatID); rp > 0 {
			v.ReadAnchorID = rp + 1
		} else {
			v.ReadAnchorID = 0
		}
		v.NeedRestore = v.ReadAnchorID > 0
		// 无服务端已读位置时跟随最新一条。
		v.List.FollowEnd = !v.NeedRestore
	}
	if v.Scroll.MaxY > 0 {
		v.ScrolledOnce = true
	}
	// 停到第一条未读：对齐视口中部，上方是已读历史、下方是未读。
	// 与 Telegram Desktop 一致（未读首条在中间）。消息可能异步才到位，
	// 未找到行时保留 needRestore 等下一帧。
	if v.NeedRestore {
		if row := rowOfMessage(p.Messages, v.ReadAnchorID); row >= 0 {
			v.List.FollowEnd = false
			v.List.ScrollTo(row, ui.Center)
			v.NeedRestore = false
		}
	}
	// 加载更早消息后列表变长：若触发时视图在顶部，滚回新加载内容处，
	// 否则新消息插在屏幕外，用户以为没加载。
	if v.PrevChatID == p.SelectedChatID && len(p.Messages) > v.PrevMsgCount &&
		v.Scroll.Y <= messageLoadEarlierDIPs && v.PrevMsgCount > 0 {
		v.List.ScrollTo(0, ui.Start)
		slog.Debug("scrolled to newly loaded earlier messages", "action", "messages_load_earlier",
			"chat_id", p.SelectedChatID, "added", len(p.Messages)-v.PrevMsgCount)
	}
	v.PrevMsgCount = len(p.Messages)
	v.PrevChatID = p.SelectedChatID
	maybeLoadEarlier(p, v)
	maybeLoadNewer(p, v)
}

// readPositionOf 返回会话的服务端已读消息 ID；0 表示无记录。
func readPositionOf(chats []view.ChatRow, chatID int64) int64 {
	for _, c := range chats {
		if c.ID == chatID {
			return c.ReadPosition
		}
	}
	return 0
}

// floatDateCapsule 在消息区顶部悬浮一个日期胶囊：当可视区「最新一条完整可见
// 的消息」不是今天时，显示它的年月日。让用户在回看历史时知道自己在哪一天。
func floatDateCapsule(c *ui.Context, p ConversationProps) {
	label := visibleLatestDayLabel(p)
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
func visibleLatestDayLabel(p ConversationProps) string {
	if p.View == nil {
		return ""
	}
	first, last := p.View.List.Visible()
	msgs := p.Messages
	if last < first || last < 0 || last >= len(msgs) {
		return ""
	}
	// 取「完整可见」的最新一条：从 last 往回找，跳过底部未完整显示的行。
	row := last
	for row >= first && row >= 0 && row < len(msgs) {
		m := msgs[row]
		if m.DayKey != "" && m.DayKey != p.TodayKey {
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
func rowOfMessage(msgs []view.MessageRow, id int64) int {
	for i, m := range msgs {
		if m.ID == id {
			return i
		}
	}
	return -1
}

// maybeLoadEarlier 在消息列表到顶（或内容不满一屏）时加载更早消息。
// 首帧布局尚未完成（MaxY=0 且从未滚动过）时先跳过；之后 MaxY=0 说明内容
// 还不满一屏，反而是最需要继续向服务端补历史的情况（REQ-01）。
func maybeLoadEarlier(p ConversationProps, v *MessageViewState) {
	if !p.HasMoreMessages {
		v.LoadEarlierArmed = false
		return
	}
	layoutDone := v.ScrolledOnce || v.Scroll.MaxY > 0
	if !layoutDone {
		return
	}
	if v.Scroll.Y > messageLoadEarlierDIPs {
		v.LoadEarlierArmed = false
		return
	}
	if v.LoadEarlierArmed {
		return
	}
	v.LoadEarlierArmed = true
	slog.Info("ui action", "action", "messages_load_earlier", "chat_id", p.SelectedChatID,
		"scroll_y", v.Scroll.Y)
	// 不在渲染帧内直接改状态；异步交给 app 层处理。
	if p.OnLoadEarlier != nil {
		go p.OnLoadEarlier(p.SelectedChatID)
	}
}

// maybeLoadNewer 在消息列表到底时加载更晚消息。
func maybeLoadNewer(p ConversationProps, v *MessageViewState) {
	if !p.HasMoreNewer || v.Scroll.MaxY <= 0 {
		v.LoadNewerArmed = false
		return
	}
	if v.Scroll.Y < v.Scroll.MaxY-messageLoadEarlierDIPs {
		v.LoadNewerArmed = false
		return
	}
	if v.LoadNewerArmed {
		return
	}
	v.LoadNewerArmed = true
	slog.Info("ui action", "action", "messages_load_newer", "chat_id", p.SelectedChatID,
		"scroll_y", v.Scroll.Y)
	if p.OnLoadNewer != nil {
		go p.OnLoadNewer(p.SelectedChatID)
	}
}
