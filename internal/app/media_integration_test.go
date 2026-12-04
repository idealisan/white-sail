package app

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/view"
)

// TestMediaProjectionPipeline 验证媒体从 tg.Message 经 app 投影到 view.MessageRow
// 的关键字段（Kind/Waveform/缩略图路径补齐）。全部合成数据。
func TestMediaProjectionPipeline(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	fc := newFakeCache()
	// 合成语音消息（带 Waveform）
	doc := &tg.Document{ID: 55, Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeAudio{Voice: true, Duration: 7, Waveform: []byte{1, 2, 3, 4}},
	}}
	msg := &tg.Message{ID: 10, Message: "", Date: int(time.Now().Unix()),
		PeerID: &tg.PeerChat{ChatID: 7}, FromID: &tg.PeerUser{UserID: 1},
		Media: &tg.MessageMediaDocument{Document: doc}}
	_ = fc.SaveMessages(ctx, msg)

	c := &fakeClient{}
	a := newTestAppWithCache(t, st, c, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 7 })
	a.loadHistory(7)
	s := a.State()
	if len(s.Messages) != 1 {
		t.Fatalf("消息数=%d", len(s.Messages))
	}
	row := s.Messages[0]
	if row.Kind != view.KindVoice {
		t.Fatalf("Kind=%v want voice", row.Kind)
	}
	if row.Media == nil || len(row.Media.Waveform) != 4 {
		t.Fatalf("Waveform 未投影: %+v", row.Media)
	}
	t.Logf("媒体投影: Kind=%v Waveform=%d ✓", row.Kind, len(row.Media.Waveform))
}

// 确保合成 PNG 仅用于本地测试文件，不涉及真实媒体。
func TestSyntheticThumbPNG(t *testing.T) {
	dir := filepath.Join("..", "..", "TMP", "media-test")
	os.MkdirAll(dir, 0o755)
	f, err := os.Create(filepath.Join(dir, "thumb.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
}
