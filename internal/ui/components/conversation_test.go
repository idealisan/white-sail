package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func renderConversationTest(p ConversationProps, width, height int) *ui.Tester {
	tester := ui.NewTesterWith(func(c *ui.Context) {
		Conversation(c, p)
	}, width, height, ui.TesterOptions{})
	tester.SetScale(1)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester
}

func renderConversationMessagesTest(p *ConversationProps, width, height int) *ui.Tester {
	tester := ui.NewTesterWith(func(c *ui.Context) {
		conversationMessages(c, *p)
	}, width, height, ui.TesterOptions{})
	tester.SetScale(1)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester
}

func syntheticConversation() ([]view.ChatRow, []view.MessageRow) {
	chats := []view.ChatRow{
		{ID: 7, Title: "合成会话", Initial: "合", ReadPosition: 11},
		{ID: 8, Title: "另一个合成会话", Initial: "另"},
	}
	msgs := []view.MessageRow{
		{ID: 11, ChatID: 7, SenderName: "合成用户", SenderInitial: "合", Text: "第一条合成消息", TimeLabel: "12:00", DayKey: "2026-12-06", DayLabel: "2026年12月6日"},
		{ID: 12, ChatID: 7, SenderName: "合成用户", SenderInitial: "合", Text: "第二条合成消息", TimeLabel: "12:01", DayKey: "2026-12-06", DayLabel: "2026年12月6日"},
		{ID: 13, ChatID: 7, SenderName: "我", SenderInitial: "我", Text: "第三条合成消息", TimeLabel: "12:02", Outgoing: true, Status: view.MessageRead, DayKey: "2026-12-06", DayLabel: "2026年12月6日"},
	}
	return chats, msgs
}

// TestConversationEmptyStates 覆盖未选会话、会话不存在、空消息与加载提示。
func TestConversationEmptyStates(t *testing.T) {
	tester := renderConversationTest(ConversationProps{}, 600, 400)
	if !tester.HasText("从左侧选择一个会话开始聊天") {
		t.Fatalf("未选会话应显示引导: %v", tester.Texts())
	}

	chats, _ := syntheticConversation()
	tester = renderConversationTest(ConversationProps{
		Chats:          chats,
		SelectedChatID: 999,
	}, 600, 400)
	for _, want := range []string{"会话", "还没有消息", "发送第一条消息吧"} {
		if !tester.HasText(want) {
			t.Fatalf("未知会话的空对话缺少 %q: %v", want, tester.Texts())
		}
	}

	tester = renderConversationTest(ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
	}, 600, 400)
	for _, want := range []string{"合成会话", "还没有消息"} {
		if !tester.HasText(want) {
			t.Fatalf("空对话缺少 %q: %v", want, tester.Texts())
		}
	}

	loading := renderConversationMessagesTest(&ConversationProps{MessagesLoading: true}, 600, 400)
	if !loading.HasText("正在加载消息…") {
		t.Fatalf("加载态应只显示加载提示: %v", loading.Texts())
	}
}

// TestConversationRenderAndCallbacks 覆盖第三列头部、消息列表、日期胶囊与输入回调。
func TestConversationRenderAndCallbacks(t *testing.T) {
	chats, msgs := syntheticConversation()
	draft := "  合成草稿  "
	state := &MessageViewState{}
	back, info := 0, 0
	var sent string
	p := ConversationProps{
		Stacked:        true,
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       msgs,
		TodayKey:       "2026-12-07",
		Connection:     view.ConnectionOnline,
		View:           state,
		Draft:          &draft,
		OnBack:         func() { back++ },
		OnOpenInfo:     func() { info++ },
		OnSend:         func(text string) { sent = text },
	}
	tester := renderConversationTest(p, 800, 600)
	for _, want := range []string{"合成会话", "在线", "第一条合成消息", "第二条合成消息", "2026年12月6日"} {
		if !tester.HasText(want) {
			t.Fatalf("对话区缺少 %q: %v", want, tester.Texts())
		}
	}
	if got := visibleLatestDayLabel(p); got != "2026年12月6日" {
		t.Fatalf("可视区历史消息日期胶囊 = %q，期望 2026年12月6日", got)
	}
	if first, last := state.List.Visible(); last < first {
		t.Fatalf("消息列表应已完成布局: first=%d last=%d", first, last)
	}

	if err := tester.Click("返回会话列表"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	tester.Frame()
	if err := tester.Click("聊天信息菜单"); err != nil {
		t.Fatalf("点击聊天信息菜单失败: %v", err)
	}
	tester.Frame()
	if err := tester.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	tester.Frame()
	if back != 1 || info != 1 {
		t.Fatalf("OnBack/OnOpenInfo = %d/%d，期望 1/1", back, info)
	}
	if sent != "合成草稿" {
		t.Fatalf("OnSend = %q，期望去空格后的合成草稿", sent)
	}
}

// TestConversationMessagesReadAnchorAndSwitch 覆盖已读锚点、恢复滚动与切换会话复位。
func TestConversationMessagesReadAnchorAndSwitch(t *testing.T) {
	chats, msgs := syntheticConversation()
	state := &MessageViewState{}
	current := ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       msgs,
		View:           state,
	}
	tester := renderConversationMessagesTest(&current, 500, 400)
	if state.LoadedChatID != 7 || state.ReadAnchorID != 12 {
		t.Fatalf("已读锚点 = chat %d message %d，期望 7/12", state.LoadedChatID, state.ReadAnchorID)
	}
	if state.NeedRestore {
		t.Fatal("找到已读锚点行后应完成恢复")
	}
	if state.PrevChatID != 7 || state.PrevMsgCount != len(msgs) {
		t.Fatalf("列表变更基线 = chat %d count %d", state.PrevChatID, state.PrevMsgCount)
	}

	current.SelectedChatID = 8
	current.Messages = msgs[:1]
	tester.Frame()
	if state.LoadedChatID != 8 || state.ReadAnchorID != 0 || state.NeedRestore {
		t.Fatalf("切换会话后状态未复位: %+v", state)
	}
	if !state.List.FollowEnd {
		t.Fatal("无服务端已读位置时应跟随最新消息")
	}
}

// TestConversationMessagesEarlierAndScrolled 覆盖加载更早后的滚动锚定与滚动完成标记。
func TestConversationMessagesEarlierAndScrolled(t *testing.T) {
	chats, msgs := syntheticConversation()
	state := &MessageViewState{
		LoadedChatID: 7,
		PrevChatID:   7,
		PrevMsgCount: 1,
		ScrolledOnce: true,
	}
	current := ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       msgs,
		View:           state,
	}
	renderConversationMessagesTest(&current, 500, 400)
	if state.PrevMsgCount != len(msgs) {
		t.Fatalf("加载更早消息后 PrevMsgCount = %d，期望 %d", state.PrevMsgCount, len(msgs))
	}

	many := make([]view.MessageRow, 0, 40)
	for i := 0; i < 40; i++ {
		many = append(many, view.MessageRow{
			ID:         int64(100 + i),
			ChatID:     7,
			SenderName: "合成用户",
			Text:       "用于撑开消息列表的合成文本",
			TimeLabel:  "12:00",
			DayKey:     "2026-12-06",
			DayLabel:   "2026年12月6日",
		})
	}
	scrolled := &MessageViewState{}
	scrolledProps := ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       many,
		View:           scrolled,
	}
	renderConversationMessagesTest(&scrolledProps, 400, 260)
	if scrolled.Scroll.MaxY <= 0 {
		t.Fatalf("测试夹具应产生可滚动列表，MaxY=%v", scrolled.Scroll.MaxY)
	}
	if !scrolled.ScrolledOnce {
		t.Fatal("完成一次布局后应标记 ScrolledOnce")
	}
}

// TestVisibleLatestDayLabelBranches 覆盖空 View、今天、历史日期与末尾空日期回退。
func TestVisibleLatestDayLabelBranches(t *testing.T) {
	chats, msgs := syntheticConversation()
	if got := visibleLatestDayLabel(ConversationProps{}); got != "" {
		t.Fatalf("nil View 应返回空，实际 %q", got)
	}
	if got := visibleLatestDayLabel(ConversationProps{View: &MessageViewState{}, Messages: msgs}); got != "" {
		t.Fatalf("未布局 View 应返回空，实际 %q", got)
	}

	// 复用布局结果需要同一个 View，因此单独构造并断言。
	viewToday := &MessageViewState{}
	renderConversationMessagesTest(&ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       msgs,
		TodayKey:       "2026-12-06",
		View:           viewToday,
	}, 500, 400)
	if got := visibleLatestDayLabel(ConversationProps{
		Messages: msgs,
		TodayKey: "2026-12-06",
		View:     viewToday,
	}); got != "" {
		t.Fatalf("可视区最新消息是今天时不应显示胶囊，实际 %q", got)
	}

	fallback := append([]view.MessageRow(nil), msgs...)
	fallback[2].DayKey = ""
	fallback[2].DayLabel = ""
	viewFallback := &MessageViewState{}
	renderConversationMessagesTest(&ConversationProps{
		Chats:          chats,
		SelectedChatID: 7,
		Messages:       fallback,
		TodayKey:       "2026-12-07",
		View:           viewFallback,
	}, 500, 400)
	if got := visibleLatestDayLabel(ConversationProps{
		Messages: fallback,
		TodayKey: "2026-12-07",
		View:     viewFallback,
	}); got != "2026年12月6日" {
		t.Fatalf("末尾空日期应回退到前一条历史消息，实际 %q", got)
	}
}

// TestConversationLookupHelpers 覆盖会话、已读位置与消息行查找。
func TestConversationLookupHelpers(t *testing.T) {
	chats, msgs := syntheticConversation()
	if got := findChatRow(chats, 8); got == nil || got.Title != "另一个合成会话" {
		t.Fatalf("findChatRow(8) = %+v", got)
	}
	if got := findChatRow(chats, 999); got != nil {
		t.Fatalf("findChatRow(999) = %+v，期望 nil", got)
	}
	if got := readPositionOf(chats, 7); got != 11 {
		t.Fatalf("readPositionOf(7) = %d，期望 11", got)
	}
	if got := readPositionOf(chats, 999); got != 0 {
		t.Fatalf("readPositionOf(999) = %d，期望 0", got)
	}
	if got := rowOfMessage(msgs, 12); got != 1 {
		t.Fatalf("rowOfMessage(12) = %d，期望 1", got)
	}
	if got := rowOfMessage(msgs, 999); got != -1 {
		t.Fatalf("rowOfMessage(999) = %d，期望 -1", got)
	}
}

func waitLoadChatID(t *testing.T, ch <-chan int64, want int64) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("加载回调 chatID = %d，期望 %d", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待加载回调超时")
	}
}

// TestMaybeLoadEarlier 覆盖到顶补历史的触发、去抖、复位与 nil 回调。
func TestMaybeLoadEarlier(t *testing.T) {
	ch := make(chan int64, 1)
	p := ConversationProps{
		SelectedChatID:  7,
		HasMoreMessages: true,
		OnLoadEarlier:   func(chatID int64) { ch <- chatID },
	}
	v := &MessageViewState{}

	maybeLoadEarlier(p, v)
	if v.LoadEarlierArmed {
		t.Fatal("首帧未布局不应触发加载")
	}
	v.ScrolledOnce = true
	v.Scroll.Y = messageLoadEarlierDIPs + 1
	maybeLoadEarlier(p, v)
	if v.LoadEarlierArmed {
		t.Fatal("离开顶部应解除触发标记")
	}
	v.Scroll.Y = 0
	maybeLoadEarlier(p, v)
	if !v.LoadEarlierArmed {
		t.Fatal("到顶后应置位触发标记")
	}
	waitLoadChatID(t, ch, 7)
	maybeLoadEarlier(p, v)
	select {
	case got := <-ch:
		t.Fatalf("同一位置不应重复触发，收到 chat %d", got)
	default:
	}
	p.HasMoreMessages = false
	maybeLoadEarlier(p, v)
	if v.LoadEarlierArmed {
		t.Fatal("没有更多消息时应解除标记")
	}
	p.HasMoreMessages = true
	p.OnLoadEarlier = nil
	v.LoadEarlierArmed = false
	maybeLoadEarlier(p, v)
	if !v.LoadEarlierArmed {
		t.Fatal("nil 回调也应完成触发状态置位")
	}
}

// TestMaybeLoadNewer 覆盖到底补更新的触发、去抖、复位与 nil 回调。
func TestMaybeLoadNewer(t *testing.T) {
	ch := make(chan int64, 1)
	p := ConversationProps{
		SelectedChatID: 7,
		HasMoreNewer:   true,
		OnLoadNewer:    func(chatID int64) { ch <- chatID },
	}
	v := &MessageViewState{}

	maybeLoadNewer(p, v)
	if v.LoadNewerArmed {
		t.Fatal("MaxY=0 时不应触发加载更新")
	}
	v.Scroll.MaxY = 1000
	v.Scroll.Y = 0
	maybeLoadNewer(p, v)
	if v.LoadNewerArmed {
		t.Fatal("未到底部应解除触发标记")
	}
	v.Scroll.Y = 1000 - messageLoadEarlierDIPs
	maybeLoadNewer(p, v)
	if !v.LoadNewerArmed {
		t.Fatal("到底后应置位触发标记")
	}
	waitLoadChatID(t, ch, 7)
	maybeLoadNewer(p, v)
	select {
	case got := <-ch:
		t.Fatalf("同一位置不应重复触发，收到 chat %d", got)
	default:
	}
	p.HasMoreNewer = false
	maybeLoadNewer(p, v)
	if v.LoadNewerArmed {
		t.Fatal("没有更新消息时应解除标记")
	}
	p.HasMoreNewer = true
	p.OnLoadNewer = nil
	v.LoadNewerArmed = false
	maybeLoadNewer(p, v)
	if !v.LoadNewerArmed {
		t.Fatal("nil 回调也应完成触发状态置位")
	}
}
