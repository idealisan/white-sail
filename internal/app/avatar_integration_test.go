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

// TestReadPositionFromDialogMock 验证服务端已读位置（read_inbox_max_id）从 Client.Dialogs
// 经 app 投影到 ChatRow.ReadPosition，并在早于最新页时加载到含已读位置的那一页。
func TestReadPositionFromDialogMock(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	// 预存 100 条消息（ID 1..100），已读位置 60。
	fc := newFakeCache()
	base := int64(1700000000)
	for i := 1; i <= 100; i++ {
		_ = fc.SaveMessages(context.Background(), &tg.Message{
			ID: i, Message: "m", Date: int(base) + i, PeerID: &tg.PeerChat{ChatID: 500},
		})
	}
	dialog := &tg.Dialog{TopMessage: 100, ReadInboxMaxID: 60, UnreadCount: 40}
	client := &fakeClient{
		dialogs: []telegram.DialogEntry{{Dialog: dialog, Chat: &tg.Channel{ID: 500, Title: "合成频道"}}},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	// 模拟 Dialogs 返回后写库。
	entries, _ := client.Dialogs(context.Background())
	_ = a.st.SaveChats(dialogEntriesToRecords(entries))
	a.loadChats()

	s := a.State()
	var got int64
	for _, c := range s.Chats {
		if c.ID == 500 {
			got = c.ReadPosition
		}
	}
	if got != 60 {
		t.Fatalf("ChatRow.ReadPosition 应为 60，实际 %d", got)
	}

	// 打开会话：应在含已读位置 60 的那一页，而不是最新 81..100。
	a.OnSelectChat(500)
	// 取消异步网络拉取的影响：只看缓存页。
	s = a.State()
	if len(s.Messages) == 0 {
		t.Fatal("打开会话后消息为空")
	}
	first := s.Messages[0].ID
	last := s.Messages[len(s.Messages)-1].ID
	// 应从已读位置往前多加载（约 loadHistoryPages 页），包含已读位置 60。
	if !(first <= 60 && last >= 60) {
		t.Fatalf("应加载包含已读位置 60 的一页，实际 %d..%d", first, last)
	}
	if len(s.Messages) < pageSize {
		t.Fatalf("应从已读位置往前多加载，实际只有 %d 条", len(s.Messages))
	}
	if !s.HasMoreNewer {
		t.Fatal("已读位置早于最新页时应允许向下翻到最新（HasMoreNewer=true）")
	}
	t.Logf("已读位置定位到页 %d..%d（共 %d 条）✓", first, last, len(s.Messages))
}
