package components

// 单个 MessageItem 级别的气泡截图：只渲染一个气泡，放大检查媒体是否越界。
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func TestSingleBubbleScreenshots(t *testing.T) {
	out := os.Getenv("WS_MEDIA_SHOT")
	if out == "" {
		t.Skip()
	}
	os.MkdirAll(out, 0o755)
	cases := []struct {
		name string
		msg  view.MessageRow
	}{
		{"photo", view.MessageRow{ID: 1, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "周末爬山照片", Kind: view.KindPhoto, Media: &view.MessageMedia{Width: 320, Height: 240, ThumbHint: "320×240"}, TimeLabel: "13:00"}},
		{"video", view.MessageRow{ID: 2, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "这段视频不错", Kind: view.KindVideo, Media: &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42, ThumbHint: "640×360"}, TimeLabel: "13:01"}},
		{"voice", view.MessageRow{ID: 3, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
			Kind: view.KindVoice, Media: &view.MessageMedia{DurationSec: 12}, TimeLabel: "13:02"}},
		{"file", view.MessageRow{ID: 4, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "需求文档", Kind: view.KindFile, Media: &view.MessageMedia{FileName: "需求评审-v3.docx", SizeBytes: 1258291}, TimeLabel: "13:03"}},
	}
	for _, tc := range cases {
		tester := ui.NewTesterWith(func(c *ui.Context) {
			ui.Column(c).Padding(12).Children(func() {
				MessageItem(c, MessageItemProps{Msg: tc.msg})
			})
		}, 360, 260, ui.TesterOptions{})
		tester.SetScale(3) // 放大 3 倍便于看清边界
		tester.Frame()
		tester.Advance(300 * time.Millisecond)
		tester.Frame()
		f, _ := os.Create(filepath.Join(out, "bubble-"+tc.name+".png"))
		png.Encode(f, tester.Image())
		f.Close()
	}
	t.Logf("wrote 4 single-bubble screenshots")
}
