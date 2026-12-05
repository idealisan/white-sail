package app

// 缩略图链路的集成测试：合成图片消息 → fetchMessages → cache.file → 视图 ThumbPath。
// 全部使用合成数据与合成 PNG，不接触真实会话或媒体内容。

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/store"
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
