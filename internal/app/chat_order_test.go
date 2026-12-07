package app

import (
	"context"
	"testing"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/testutil"
)

// TestChatOrderFollowsRepository 防止 D1 map 化后会话列表顺序随机：
// 投影必须沿用 ChatRepository.Chats() 的顺序，而不是按 SortKey 重排。
func TestChatOrderFollowsRepository(t *testing.T) {
	st := newFakeStore()
	st.chats = []store.ChatRecord{
		{ID: 1, Type: "private", Title: "第一", SortKey: 100, LastMessageID: 11},
		{ID: 2, Type: "private", Title: "第二", SortKey: 300, LastMessageID: 21},
		{ID: 3, Type: "group", Title: "第三", SortKey: 200, LastMessageID: 31},
	}
	fc := newFakeCache()
	msgs := []*domain.Message{
		testutil.NewMsg(11, 1, "预览一", 100),
		testutil.NewMsg(21, 2, "预览二", 300),
		testutil.NewMsg(31, 3, "预览三", 200),
	}
	if err := fc.SaveMessages(context.Background(), telegram.RawMessagesFromDomain(msgs)...); err != nil {
		t.Fatalf("SaveMessages: %v", err)
	}
	a := newTestAppWithCache(t, st, &fakeClient{}, fc)
	a.loadChats()

	a.mu.RLock()
	order := append([]int64(nil), a.chatOrder...)
	previews := []string{a.chats[1].Preview(), a.chats[2].Preview(), a.chats[3].Preview()}
	a.mu.RUnlock()

	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Fatalf("会话顺序应沿用仓库顺序: %v", order)
	}
	wantPreviews := []string{"预览一", "预览二", "预览三"}
	for i, want := range wantPreviews {
		if previews[i] != want {
			t.Fatalf("会话 %d 预览 = %q, want %q", i+1, previews[i], want)
		}
	}

	// 打开历史 / 翻页只改变窗口，不应覆盖列表预览或排序元数据。
	a.mu.Lock()
	a.chats[1].AppendHistory([]*domain.Message{{ID: 12, ChatID: 1, Date: 150, Text: "历史消息"}})
	preview := a.chats[1].Preview()
	lastID, sortKey := a.chats[1].LastMessageID, a.chats[1].SortKey
	a.mu.Unlock()
	if preview != "预览一" || lastID != 11 || sortKey != 100 {
		t.Fatalf("历史窗口不应影响列表预览: preview=%q last=%d sort=%d", preview, lastID, sortKey)
	}
}
