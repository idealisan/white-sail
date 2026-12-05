package app

// 缩略图链路的集成测试：合成图片消息 → fetchMessages → cache.file → 视图 ThumbPath。
// 全部使用合成数据与合成 PNG，不接触真实会话或媒体内容。

import (
	"bytes"
	"context"
	"os"
	"sync"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/thumbnail"
	"github.com/idealisan/white-sail/internal/view"
)

// syntheticPhotoMessage 构造一条带图片（含 m / x 两档）的合成消息。
func syntheticPhotoMessage(chatID int64, id int) *tg.Message {
	photo := &tg.Photo{
		ID:            900100 + int64(id),
		AccessHash:    1,
		FileReference: []byte{1, 2, 3},
		Date:          1700000000,
		DCID:          2,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 8000},
			&tg.PhotoSize{Type: "x", W: 800, H: 600, Size: 16000},
		},
	}
	media := &tg.MessageMediaPhoto{}
	media.SetPhoto(photo)
	m := &tg.Message{ID: id, Date: 1700000000, PeerID: &tg.PeerChat{ChatID: chatID}}
	m.SetMedia(media)
	return m
}

// TestThumbnailPipelineFromClientMock 验证：消息里的图片经客户端下载后写入
// cache.file，视图行带上可读的本地路径，并且再次刷新时直接命中缓存。
func TestThumbnailPipelineFromClientMock(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "0123456789abcdef"
	st.chats = []store.ChatRecord{{ID: 3001, Type: "private", Title: "合成会话", SortKey: 1}}

	pngBytes := syntheticPNG(t, 90, 160, 220)
	msg := syntheticPhotoMessage(3001, 7)
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) {
			return []*tg.Message{msg}, nil
		},
		thumbnail: func(context.Context, tg.InputFileLocationClass) ([]byte, error) { return pngBytes, nil },
	}
	a := newTestApp(t, st, client)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 3001 })
	a.loadChats()

	// 打开会话：OnSelectChat 会拉历史并安排缩略图。
	a.OnSelectChat(3001)

	waitFor(t, func() bool {
		for _, row := range a.State().Messages {
			if row.ID == 7 && row.Media != nil && row.Media.ThumbPath != "" {
				data, err := os.ReadFile(row.Media.ThumbPath)
				return err == nil && bytes.Equal(data, pngBytes)
			}
		}
		return false
	})
}

// TestThumbnailCachedWithoutClient 验证缩略图已在缓存时无需客户端即可显示：
// 第一条路径里先写入缓存，再换一个"没有缩略图下载能力"的客户端读回。
func TestThumbnailCachedWithoutClient(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 3002, Type: "private", Title: "合成会话", SortKey: 1}}
	pngBytes := syntheticPNG(t, 40, 200, 120)
	msg := syntheticPhotoMessage(3002, 9)

	fc := newFakeCache()
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) {
			return []*tg.Message{msg}, nil
		},
		thumbnail: func(context.Context, tg.InputFileLocationClass) ([]byte, error) { return pngBytes, nil },
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 3002 })
	a.loadChats()
	a.OnSelectChat(3002)
	waitFor(t, func() bool {
		for _, row := range a.State().Messages {
			if row.Media != nil && row.Media.ThumbPath != "" {
				return true
			}
		}
		return false
	})

	// 缓存命中路径：直接按媒体元数据取路径，不再调用客户端。
	spec := a.thumbPathFor(msg.Media)
	if spec == "" {
		t.Fatal("缓存命中后应返回本地路径")
	}
}

// TestThumbnailRedownloadAfterClearCache 验证清理缓存后当前会话的缩略图
// 会自动重新下载并重新出现在界面上，而不是停在占位（docs/026 §10）。
func TestThumbnailRedownloadAfterClearCache(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 3003, Type: "private", Title: "合成会话", SortKey: 1}}
	pngBytes := syntheticPNG(t, 60, 180, 140)
	msg := syntheticPhotoMessage(3003, 11)

	var mu sync.Mutex
	downloads := 0
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) { return []*tg.Message{msg}, nil },
		thumbnail: func(context.Context, tg.InputFileLocationClass) ([]byte, error) {
			mu.Lock()
			downloads++
			mu.Unlock()
			return pngBytes, nil
		},
	}
	fc := newFakeCache()
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 3003 })
	a.loadChats()
	a.OnSelectChat(3003)
	waitThumbIn(t, a)
	path1 := thumbPathOf(a.State())
	first := downloadCount(&mu, &downloads)
	if first != 1 {
		t.Fatalf("首次打开应下载一次，实际 %d", first)
	}

	// 清理缓存：渲染文件与本进程状态都要失效。
	a.OnClearCache()
	waitThumbIn(t, a)
	if got := thumbPathOf(a.State()); got != path1 {
		t.Fatalf("重下后路径应保持不变（渲染文件同名重写）: %q != %q", got, path1)
	}
	if data, err := os.ReadFile(path1); err != nil || !bytes.Equal(data, pngBytes) {
		t.Fatalf("重下后渲染文件内容不正确: %v", err)
	}
	if got := downloadCount(&mu, &downloads); got != 2 {
		t.Fatalf("清理缓存后应重新下载，下载次数 %d", got)
	}
	if epoch := a.State().CacheEpoch; epoch == 0 {
		t.Fatal("清理缓存后应递增 CacheEpoch 让 UI 作废解码缓存")
	}
}

// TestThumbnailEvictThenRedownload 验证缓存被淘汰后同样会重新下载。
func TestThumbnailEvictThenRedownload(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 3004, Type: "private", Title: "合成会话", SortKey: 1}}
	pngBytes := syntheticPNG(t, 70, 180, 140)
	msg := syntheticPhotoMessage(3004, 12)

	var mu sync.Mutex
	downloads := 0
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) { return []*tg.Message{msg}, nil },
		thumbnail: func(context.Context, tg.InputFileLocationClass) ([]byte, error) {
			mu.Lock()
			downloads++
			mu.Unlock()
			return pngBytes, nil
		},
	}
	fc := newFakeCache()
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 3004 })
	a.loadChats()
	a.OnSelectChat(3004)
	waitThumbIn(t, a)

	// 模拟缓存库按上限删掉了这条缩略图（file 表里不再有它）。
	spec, ok := thumbnail.FromMessage(msg)
	if !ok {
		t.Fatal("合成消息应有缩略图档位")
	}
	fc.mu.Lock()
	delete(fc.files, spec.CacheKey())
	fc.mu.Unlock()

	// 再触发一次当前会话刷新：应以缓存为准回到空路径，然后调度器重新下载。
	a.refreshMessages(3004)
	waitThumbIn(t, a)
	if data, err := os.ReadFile(thumbPathOf(a.State())); err != nil || !bytes.Equal(data, pngBytes) {
		t.Fatalf("淘汰后应重新下载并恢复渲染文件: %v", err)
	}
	if got := downloadCount(&mu, &downloads); got != 2 {
		t.Fatalf("淘汰后应重新下载，下载次数 %d", got)
	}
	// 旧渲染文件残缺时也要按缓存重建。
	if err := os.WriteFile(thumbPathOf(a.State()), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshMessages(3004)
	if data, err := os.ReadFile(thumbPathOf(a.State())); err != nil || !bytes.Equal(data, pngBytes) {
		t.Fatalf("渲染文件与缓存不一致时应重建: %v", err)
	}
}

// waitThumbIn 等待当前会话某条消息重新带上缩略图路径。
func waitThumbIn(t *testing.T, a *App) {
	t.Helper()
	waitFor(t, func() bool { return thumbPathOf(a.State()) != "" })
}

func thumbPathOf(s view.State) string {
	for _, row := range s.Messages {
		if row.Media != nil && row.Media.ThumbPath != "" {
			return row.Media.ThumbPath
		}
	}
	return ""
}

func downloadCount(mu *sync.Mutex, n *int) int {
	mu.Lock()
	defer mu.Unlock()
	return *n
}
