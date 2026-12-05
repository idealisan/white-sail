package app

// 从 telegram 客户端 mock 出发的集成测试：验证头像下载→内存 map→ChatRow.AvatarPath 的完整链路。
// 全部使用合成数据和合成 PNG，不接触真实用户资料。

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

func syntheticPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestAvatarPipelineFromClientMock 模拟真实启动：会话来自 store，头像来自 Client.Avatar。
// 断言 syncAvatars 完成后，对应的 ChatRow.AvatarPath 非空（不再全是首字母占位）。
func TestAvatarPipelineFromClientMock(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	st.chats = []store.ChatRecord{
		{ID: 1001, Type: "private", Title: "合成用户甲", SortKey: 100},
		{ID: 1002, Type: "group", Title: "合成群乙", SortKey: 99},
	}
	pngBytes := syntheticPNG(t, 200, 80, 80)
	client := &fakeClient{
		avatar: func(int64) ([]byte, error) { return pngBytes, nil },
	}
	a := newTestApp(t, st, client)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	a.loadChats()

	waitFor(t, func() bool {
		withAvatar := 0
		for _, c := range a.State().Chats {
			if c.AvatarPath != "" {
				withAvatar++
			}
		}
		return withAvatar >= 2
	})

	withAvatar := 0
	for _, c := range a.State().Chats {
		if c.AvatarPath != "" {
			withAvatar++
		}
	}
	if withAvatar != 2 {
		t.Fatalf("两个会话都应有头像路径，实际 %d/2", withAvatar)
	}
	// 重启模拟：清空内存 map，再 loadChats，应能从磁盘文件回填路径。
	a.mu.Lock()
	a.avatars = make(map[int64]string)
	a.mu.Unlock()
	a.loadChats()
	waitFor(t, func() bool {
		withAvatar := 0
		for _, c := range a.State().Chats {
			if c.AvatarPath != "" {
				withAvatar++
			}
		}
		return withAvatar >= 2
	})
	t.Logf("重启后头像路径仍可回填 ✓")
}

// TestReadPositionFromServerMock 验证久未进入、本地无缓存的会话也能按服务端已读位置打开：
// Client.Dialogs 给出 read_inbox_max_id=60，本地缓存为空，打开时应调 HistoryFrom(offset=60)
// 指向服务端取「已读位置往前」的消息，并停在已读处，未读不默认展示。
func TestReadPositionFromServerMock(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	fc := newFakeCache() // 故意为空：模拟本地无缓存

	dialog := &tg.Dialog{TopMessage: 100, ReadInboxMaxID: 60, UnreadCount: 40}
	var gotOffset int64
	client := &fakeClient{
		dialogs: []telegram.DialogEntry{{Dialog: dialog, Chat: &tg.Channel{ID: 500, Title: "合成频道"}}},
		// 参照 tdesktop：以第一条未读 61 为中心，返回 51..70（含未读 61..70）。
		historyAround: func(chatID int64, offsetID int64, limit int) ([]*tg.Message, error) {
			gotOffset = offsetID
			out := make([]*tg.Message, 0, 20)
			for i := 51; i <= 70; i++ {
				out = append(out, &tg.Message{ID: i, Message: "m", Date: int(1700000000) + i, PeerID: &tg.PeerChat{ChatID: 500}})
			}
			return out, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	entries, _ := client.Dialogs(context.Background())
	_ = a.st.SaveChats(dialogEntriesToRecords(entries))
	a.loadChats()

	if got := a.readPositionOf(500); got != 60 {
		t.Fatalf("会话已读位置应为 60，实际 %d", got)
	}

	a.OnSelectChat(500)
	waitFor(t, func() bool { return len(a.State().Messages) > 0 })

	if gotOffset != 61 {
		t.Fatalf("应以第一条未读 61 为中心取历史，实际 offset=%d", gotOffset)
	}
	s := a.State()
	first := s.Messages[0].ID
	last := s.Messages[len(s.Messages)-1].ID
	if first != 51 || last != 70 {
		t.Fatalf("应显示以未读首条 61 为中心的窗口 51..70，实际 %d..%d", first, last)
	}
	if !s.HasMoreNewer {
		t.Fatal("窗口下方还有未读，应允许向下翻（HasMoreNewer=true）")
	}
	t.Logf("以第一条未读 61 为中心的窗口 %d..%d ✓", first, last)
}

// TestNoFlashLatestOnReadPosition 验证有已读位置且本地无缓存时，打开会话不会先闪最新页：
// OnSelectChat 同步阶段应清空消息区并进入加载态。
func TestNoFlashLatestOnReadPosition(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	fc := newFakeCache() // 空缓存
	// 缓存里预置「最新页」81..100，模拟本地只有最新页。
	for i := 81; i <= 100; i++ {
		_ = fc.SaveMessages(context.Background(), &tg.Message{
			ID: i, Message: "latest", Date: int(1700000000) + i, PeerID: &tg.PeerChat{ChatID: 600},
		})
	}
	dialog := &tg.Dialog{TopMessage: 100, ReadInboxMaxID: 60}
	// Start 阻塞，确保 fetch 不会在断言前完成。
	release := make(chan struct{})
	client := &fakeClient{
		dialogs:    []telegram.DialogEntry{{Dialog: dialog, Chat: &tg.Channel{ID: 600, Title: "合成"}}},
		startBlock: release,
		historyAround: func(int64, int64, int) ([]*tg.Message, error) {
			return []*tg.Message{{ID: 60, Message: "read", Date: 1700000060, PeerID: &tg.PeerChat{ChatID: 600}}}, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	entries, _ := client.Dialogs(context.Background())
	_ = a.st.SaveChats(dialogEntriesToRecords(entries))
	a.loadChats()

	a.OnSelectChat(600)
	// 同步阶段：不应出现最新页 81..100，且应进入加载态。
	s := a.State()
	for _, m := range s.Messages {
		if m.ID >= 81 {
			t.Fatalf("打开会话不应先显示最新页（出现 ID=%d）", m.ID)
		}
	}
	if !s.MessagesLoading {
		t.Fatalf("有已读位置且无缓存时应进入加载态，实际 MessagesLoading=false, msgs=%d", len(s.Messages))
	}
	close(release)
	waitFor(t, func() bool { return !a.State().MessagesLoading })
	t.Logf("打开会话未闪最新页，先进入加载态 ✓")
}

// TestLiveUpdateDoesNotMovePinnedView 验证锁在已读位置时，实时新消息不改变消息区。
func TestLiveUpdateDoesNotMovePinnedView(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	fc := newFakeCache()
	dialog := &tg.Dialog{TopMessage: 60, ReadInboxMaxID: 60}
	client := &fakeClient{
		dialogs: []telegram.DialogEntry{{Dialog: dialog, Chat: &tg.Channel{ID: 700, Title: "合成"}}},
		historyAround: func(int64, int64, int) ([]*tg.Message, error) {
			out := make([]*tg.Message, 0, 60)
			for i := 1; i <= 60; i++ {
				out = append(out, &tg.Message{ID: i, Message: "m", Date: int(1700000000) + i, PeerID: &tg.PeerChat{ChatID: 700}})
			}
			return out, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	entries, _ := client.Dialogs(context.Background())
	_ = a.st.SaveChats(dialogEntriesToRecords(entries))
	a.loadChats()
	a.OnSelectChat(700)
	waitFor(t, func() bool { return len(a.State().Messages) == 60 })

	before := a.State().Messages
	lastBefore := before[len(before)-1].ID

	// 模拟实时新消息（ID 61）推送到当前会话。
	client.emit(700, &tg.Message{ID: 61, Message: "new", Date: int(1700000061), PeerID: &tg.PeerChat{ChatID: 700}})

	after := a.State().Messages
	if len(after) != len(before) {
		t.Fatalf("锁定已读位置时新消息不应追加到窗口：前 %d 后 %d", len(before), len(after))
	}
	if after[len(after)-1].ID != lastBefore {
		t.Fatalf("窗口末条应保持 %d，实际 %d", lastBefore, after[len(after)-1].ID)
	}
	// 但新消息应已写入缓存。
	if msgs, _ := fc.History(context.Background(), 700, 200); len(msgs) == 0 || msgs[len(msgs)-1].ID != 61 {
		t.Fatalf("新消息应写入缓存，末条=%d", lastID(msgs))
	}
	t.Logf("锁定已读位置时实时新消息不改变视图，且已写缓存 ✓")
}

func lastID(msgs []*tg.Message) int {
	if len(msgs) == 0 {
		return 0
	}
	return msgs[len(msgs)-1].ID
}

// TestAvatarPathFromCacheOnFirstSnapshot 启动时首屏必须直接用缓存库里的头像：
// loadChats 的第一个快照就要带 AvatarPath，且不再发起任何网络下载
// （2026-12-05：此前启动时内存映射为空，界面先画首字占位，直到 syncAvatars
// 逐个重新下载才补上，看起来像缓存完全没生效）。
func TestAvatarPathFromCacheOnFirstSnapshot(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	st.chats = []store.ChatRecord{
		{ID: 2001, Type: "private", Title: "合成用户丙", SortKey: 100},
		{ID: 2002, Type: "private", Title: "合成用户丁", SortKey: 99},
	}
	pngBytes := syntheticPNG(t, 90, 160, 200)
	fc := newFakeCache()
	for _, id := range []int64{2001, 2002} {
		if err := fc.SaveFile(context.Background(), cache.FileEntry{
			ID: avatarCacheID(id), PeerID: id, Source: "photo", TelegramID: id, SizeKind: "a",
		}, pngBytes); err != nil {
			t.Fatal(err)
		}
	}
	downloads := 0
	client := &fakeClient{avatar: func(int64) ([]byte, error) {
		downloads++
		return pngBytes, nil
	}}
	a := newTestAppWithCache(t, st, client, fc)
	renderer := &fakeRenderer{}
	a.BindRenderer(renderer)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	a.loadChats()
	// 取「会话列表里出现过全部会话」的第一个快照。
	renderer.mu.Lock()
	var firstWithAvatar int
	found := false
	for _, snap := range renderer.states {
		if len(snap.Chats) < 2 {
			continue
		}
		n := 0
		for _, c := range snap.Chats {
			if c.AvatarPath != "" {
				n++
			}
		}
		firstWithAvatar, found = n, true
		break
	}
	renderer.mu.Unlock()
	if !found || firstWithAvatar != 2 {
		t.Fatalf("首屏快照应已带 2 个头像路径，实际 %d", firstWithAvatar)
	}
	if downloads != 0 {
		t.Fatalf("命中缓存时不应再下载头像，实际 %d 次", downloads)
	}
}
