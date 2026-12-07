package app

import (
	"testing"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/view"
)

// TestSetStateMeasureWithLargeList 用合成大列表（200 会话 × 100 消息）测量
// SetState 调用开销，作为 A3 度量的基准（docs/035 v2 §4.4 A3）。
// 若 SetState 调用次数或耗时过高，再考虑 copy-on-write / 增量 PatchState。
func TestSetStateMeasureWithLargeList(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	// 合成 200 个会话。
	chats := make([]domain.ChatMeta, 0, 200)
	for i := int64(1); i <= 200; i++ {
		chats = append(chats, domain.ChatMeta{
			ID:            i,
			Type:          domain.ChatPrivate,
			Title:         "会话",
			UnreadCount:   0,
			SortKey:       200 - i,
			LastMessageID: 0,
		})
	}
	if err := st.SaveChats(chats); err != nil {
		t.Fatalf("SaveChats: %v", err)
	}

	c := &fakeClient{}
	a := newTestApp(t, st, c)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 1 })
	a.loadChats()

	// 包装 renderer 记录 SetState 调用次数。
	setStateCalls := 0
	wrapped := &countingRenderer{inner: a.renderer, count: &setStateCalls}
	a.renderer = wrapped

	// 为每个会话调用 loadHistory，测量 SetState 次数。
	for i := int64(1); i <= 200; i++ {
		a.loadHistory(i)
	}
	t.Logf("200 会话 × loadHistory，SetState 调用次数: %d", setStateCalls)

	// 为选中的会话合成 100 条消息，测量 refreshMessages 的 SetState 次数。
	msgs := make([]*domain.Message, 0, 100)
	for j := 0; j < 100; j++ {
		msgs = append(msgs, &domain.Message{ID: j, ChatID: 1, Text: "msg", Date: time.Now().Unix(), Kind: domain.KindText})
	}
	a.mu.Lock()
	if chat := a.chats[1]; chat != nil {
		chat.AppendHistory(msgs)
	}
	a.mu.Unlock()

	before := setStateCalls
	a.refreshMessages(1)
	after := setStateCalls
	t.Logf("单会话 100 消息 refreshMessages，SetState 调用次数: %d", after-before)

	a.renderer = wrapped.inner
}

// countingRenderer 记录 SetState 调用次数并转发。
type countingRenderer struct {
	inner view.Renderer
	count *int
}

func (r *countingRenderer) SetState(s view.State) {
	*r.count++
	r.inner.SetState(s)
}
func (r *countingRenderer) Close() {
	r.inner.Close()
}
