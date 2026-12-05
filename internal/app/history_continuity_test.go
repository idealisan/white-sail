package app

// history_continuity_test.go 验证两处回归（参照 tdesktop 的 messages.getHistory
// 分片用法）：往下翻取紧贴窗口的连续一页；窗口回收在还有更晚消息时保留下方。

import (
	"context"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/view"
)

// contMsg 生成第 id 条合成消息（ID / 日期都递增，便于断言连续性）。
func contMsg(id int) *tg.Message {
	return &tg.Message{
		ID: id, Date: 1700000000 + id, Message: "synthetic",
		PeerID: &tg.PeerChat{ChatID: 7},
	}
}

// TestLoadNewerFetchesContiguousPage 往下翻时向服务端取紧贴当前最新一条的
// 连续一页，而不是用 MinID 跳到最新一批、也不是从稀疏缓存拼一页。
func TestLoadNewerFetchesContiguousPage(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	fc := newFakeCache()
	// 稀疏缓存：另有很新的一段（ID 300..），模拟「拖滚动条跳过的段」。
	// 若从缓存取一页，会直接跳到 300，跳过中间的 120..299。
	for i := 300; i < 300+pageSize; i++ {
		_ = fc.SaveMessages(context.Background(), contMsg(i))
	}

	// 服务端按 tdesktop 语义返回紧贴 maxID(119) 的下一页：ID 120..139。
	contiguous := make([]*tg.Message, 0, pageSize)
	for i := 100 + pageSize; i <= 100+pageSize*2; i++ {
		contiguous = append(contiguous, contMsg(i))
	}
	client := &fakeClient{
		historyAfter: func(chatID int64, maxID int64, limit int) ([]*tg.Message, error) {
			if maxID != 100+pageSize-1 {
				t.Fatalf("往下翻应锚定当前最新一条 ID=%d，实际 %d", 100+pageSize-1, maxID)
			}
			return contiguous, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 7 })
	// 直接构造当前窗口 100..119（按已读位置停在历史里，下方还有更晚消息），
	// 避免 loadHistory 取缓存最新一页干扰测试语义。
	window := make([]*tg.Message, 0, pageSize)
	for i := 100; i < 100+pageSize; i++ {
		window = append(window, contMsg(i))
	}
	a.mu.Lock()
	a.history[7] = window
	a.hasMoreNewer[7] = true
	a.mu.Unlock()
	a.refreshMessages(7)
	a.OnLoadNewer(7)

	waitFor(t, func() bool { return len(a.State().Messages) >= pageSize*2 })
	s := a.State()
	// 窗口必须是连续的 100..139：不能从 119 直接跳到 300（跳月那类问题）。
	for i, row := range s.Messages {
		if row.ID != int64(100+i) {
			t.Fatalf("往下翻后消息不连续：第 %d 条 ID=%d，期望 %d", i, row.ID, 100+i)
		}
	}
	if s.Messages[len(s.Messages)-1].ID >= 300 {
		t.Fatal("不应跳过中间段直接取稀疏缓存里的最新一批")
	}
}

// TestTrimHistoryKeepBelow 下方还有更晚消息时，窗口回收只删上方旧历史、保留
// 下方全部，避免刚加载的更晚消息被立刻回收（一路往下永远到不了最新）。
func TestTrimHistoryKeepBelow(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	fc := newFakeCache()
	// 直接构造一条足够长的连续窗口：ID 1..120。
	msgs := make([]*tg.Message, 0, 120)
	for i := 1; i <= 120; i++ {
		msgs = append(msgs, contMsg(i))
	}
	a := newTestAppWithCache(t, st, &fakeClient{}, fc)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 7 })
	a.mu.Lock()
	a.history[7] = msgs
	a.hasMoreNewer[7] = true
	a.mu.Unlock()
	a.refreshMessages(7)

	// 视口在中部，keepBelow=true：上方旧历史被回收，下方全部保留。
	first, last := 60, 68
	a.TrimHistory(7, first, last, true)
	a.mu.RLock()
	kept := append([]*tg.Message(nil), a.history[7]...)
	hasNewer := a.hasMoreNewer[7]
	a.mu.RUnlock()
	if len(kept) >= 120 {
		t.Fatalf("上方旧历史应被回收，仍有 %d 条", len(kept))
	}
	if kept[0].ID <= 1 {
		t.Fatalf("窗口最前面（最旧）的消息应已被释放，首条 ID=%d", kept[0].ID)
	}
	if kept[len(kept)-1].ID != 120 {
		t.Fatalf("keepBelow 应保留下方全部消息，末条 ID=%d（期望 120）", kept[len(kept)-1].ID)
	}
	if !hasNewer {
		t.Fatal("保留下方后 hasMoreNewer 不应被改动")
	}
}
