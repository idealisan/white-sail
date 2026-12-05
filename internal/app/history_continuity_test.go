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

// TestTrimHistoryKeepBelow 下方还有更晚消息（keepBelow=0）时，窗口回收只删
// 上方旧历史、保留下方全部，避免刚加载的更晚消息被立刻回收（一路往下永远
// 到不了最新）。这是「持续刷新消息内存不下降」场景下的保护，但上方仍要卸载。
// TestHandleUpdateOnlyAtEndMatchesTelegramDesktop 验证 tdesktop 的
// loadedAtBottom 语义：用户看历史（未锚定最新）时，实时新消息只写缓存、更新
// 会话摘要与「下方有更多」标记，不追加进消息窗口（内存不涨、画面不被拉走）；
// 只有锚定在最新一条时才追加显示。
func TestHandleUpdateOnlyAtEndMatchesTelegramDesktop(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	c := &fakeClient{}
	fc := newFakeCache()
	a := newTestAppWithCache(t, st, c, fc)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 7 })
	if _, err := a.ensureClient(); err != nil {
		t.Fatalf("ensureClient: %v", err)
	}
	// 当前窗口 1..20，用户正在看历史（未锚定最新）。
	window := make([]*tg.Message, 0, 20)
	for i := 1; i <= 20; i++ {
		window = append(window, contMsg(i))
	}
	a.mu.Lock()
	a.history[7] = window
	a.viewAtEnd[7] = false
	a.mu.Unlock()
	a.refreshMessages(7)

	newMsg := contMsg(21)
	c.emit(7, newMsg)
	waitFor(t, func() bool {
		a.mu.RLock()
		hasNewer := a.hasMoreNewer[7]
		a.mu.RUnlock()
		return hasNewer
	})
	a.mu.RLock()
	n := len(a.history[7])
	last := a.history[7][len(a.history[7])-1].ID
	a.mu.RUnlock()
	// 未锚定：窗口不变长、新消息不进缓冲区。
	if n != 20 || last != 20 {
		t.Fatalf("看历史时新消息不应进消息窗口：窗口 %d 条，末条 ID=%d", n, last)
	}
	// 但仍要落本地缓存（需要时能拉回）。
	cached, _ := fc.History(context.Background(), 7, 30)
	found := false
	for _, m := range cached {
		if m.ID == 21 {
			found = true
		}
	}
	if !found {
		t.Fatal("新消息应写入本地缓存")
	}

	// 锚定最新后，下一条新消息才追加进窗口。
	a.OnViewAtEnd(7, true)
	c.emit(7, contMsg(22))
	waitFor(t, func() bool { return hasMessage(a.State().Messages, 22, view.MessageSent) })
	if !hasMessage(a.State().Messages, 22, view.MessageSent) {
		t.Fatal("锚定最新时新消息应追加进消息窗口并显示")
	}
}

// TestTrimHistoryBoundsMemoryWhileStreaming 模拟持续刷很多消息：停在底部时
// 实时新消息不断 append，但每帧按视口卸载上方旧历史，history 长度应稳定在
// 缓冲上界附近，不再单调增长（用户实测：内存猛涨且不下降的根因）。
func TestTrimHistoryBoundsMemoryWhileStreaming(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	a := newTestAppWithCache(t, st, &fakeClient{}, newFakeCache())
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 7 })

	// 起始窗口 1..60。
	msgs := make([]*tg.Message, 0, 60)
	for i := 1; i <= 60; i++ {
		msgs = append(msgs, contMsg(i))
	}
	a.mu.Lock()
	a.history[7] = msgs
	a.mu.Unlock()

	// 视口固定在中部附近 8 行，上下各保留 2 屏（16 行）；每刷一条新消息就
	// 按当前视口回收一次上方旧历史。刷新 400 条后窗口仍应有稳定上界。
	const keepAbove, keepBelow = 16, 16
	const first, last = 20, 27
	next := 61
	maxSeen := 0
	for i := 0; i < 400; i++ {
		a.mu.Lock()
		a.history[7] = append(a.history[7], contMsg(next))
		next++
		a.mu.Unlock()
		a.TrimHistory(7, first, last, keepAbove, keepBelow)
		a.mu.RLock()
		n := len(a.history[7])
		a.mu.RUnlock()
		if n > maxSeen {
			maxSeen = n
		}
	}
	a.mu.RLock()
	n := len(a.history[7])
	newest := a.history[7][len(a.history[7])-1].ID
	oldest := a.history[7][0].ID
	hasMore := a.hasMore[7]
	a.mu.RUnlock()
	// 上界 ≈ 上方 keep + 视口 + 下方 keep + 每轮新增 1，远小于 460。
	const bound = keepAbove + (last - first + 1) + keepBelow + 2
	if maxSeen > bound {
		t.Fatalf("持续刷新时窗口应稳定在缓冲上界附近，峰值 %d 条（上界 %d）", maxSeen, bound)
	}
	if n > bound || n < (last-first+1) {
		t.Fatalf("窗口最终长度 %d 应稳定在上界 %d 以内（峰值 %d）", n, bound, maxSeen)
	}
	if newest != next-1 {
		t.Fatalf("最新消息应保留在窗口里，末条 ID=%d，期望 %d", newest, next-1)
	}
	if oldest <= 1 {
		t.Fatalf("上方旧历史应被卸载，首条 ID=%d（不应还是 1）", oldest)
	}
	if !hasMore {
		t.Fatal("上方被卸载后应标记 hasMore，滚回边界可再拉回")
	}
}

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

	// 视口在中部，keepAbove=20、keepBelow=0（保留下方全部）：上方旧历史被回收，
	// 下方整条消息全部保留。
	first, last := 60, 68
	a.TrimHistory(7, first, last, 20, 0)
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
