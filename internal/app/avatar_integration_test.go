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

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/testutil"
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

	dialog := testutil.ChannelDialog(testutil.Dialog(100, 60, 40), 500, "合成频道", nil)
	var gotOffset int64
	client := &fakeClient{
		dialogs: []domain.Dialog{dialog},
		// 参照 tdesktop：以第一条未读 61 为中心，返回 51..70（含未读 61..70）。
		historyAround: func(chatID int64, offsetID int64, limit int) ([]*domain.Message, error) {
			gotOffset = offsetID
			out := make([]*domain.Message, 0, 20)
			for i := 51; i <= 70; i++ {
				out = append(out, testutil.Msg(i, 500, "m", int64(1700000000+i)))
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
		m := testutil.Msg(i, 600, "latest", int64(1700000000+i))
		_ = fc.SaveMessages(context.Background(), m.RawMessage())
	}
	dialog := testutil.ChannelDialog(testutil.Dialog(100, 60, 0), 600, "合成", nil)
	// Start 阻塞，确保 fetch 不会在断言前完成。
	release := make(chan struct{})
	client := &fakeClient{
		dialogs:    []domain.Dialog{dialog},
		startBlock: release,
		historyAround: func(int64, int64, int) ([]*domain.Message, error) {
			return []*domain.Message{testutil.Msg(60, 600, "read", 1700000060)}, nil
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
	dialog := testutil.ChannelDialog(testutil.Dialog(60, 60, 0), 700, "合成", nil)
	client := &fakeClient{
		dialogs: []domain.Dialog{dialog},
		historyAround: func(int64, int64, int) ([]*domain.Message, error) {
			out := make([]*domain.Message, 0, 60)
			for i := 1; i <= 60; i++ {
				out = append(out, testutil.Msg(i, 700, "m", int64(1700000000+i)))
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
	client.emit(700, testutil.Msg(61, 700, "new", 1700000061))

	after := a.State().Messages
	if len(after) != len(before) {
		t.Fatalf("锁定已读位置时新消息不应追加到窗口：前 %d 后 %d", len(before), len(after))
	}
	if after[len(after)-1].ID != lastBefore {
		t.Fatalf("窗口末条应保持 %d，实际 %d", lastBefore, after[len(after)-1].ID)
	}
	// 但新消息应已写入缓存。
	if msgs, _ := fc.History(context.Background(), 700, 200); len(msgs) == 0 || msgs[len(msgs)-1].ID != 61 {
		t.Fatalf("新消息应写入缓存，末条=%d", lastRawID(msgs))
	}
	t.Logf("锁定已读位置时实时新消息不改变视图，且已写缓存 ✓")
}

func lastRawID(msgs []domain.RawMessage) int {
	if len(msgs) == 0 {
		return 0
	}
	return msgs[len(msgs)-1].ID
}
