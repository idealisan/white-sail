package components

// 合成媒体截图：用合成图片/波形数据渲染消息媒体卡片，查看视觉效果。
import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 生成一张有辨识度的合成缩略图（蓝天 + 白帆船色块，纯代码绘制）。
func synthThumb(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 240, 180))
	// 天空蓝渐变
	for y := 0; y < 180; y++ {
		for x := 0; x < 240; x++ {
			img.Set(x, y, color.RGBA{uint8(60 + y/6), uint8(140 + y/8), 240, 255})
		}
	}
	// 海面
	draw.Draw(img, image.Rect(0, 120, 240, 180), &image.Uniform{color.RGBA{30, 90, 170, 255}}, image.Point{}, draw.Src)
	// 白帆船（三角形）
	for y := 40; y < 120; y++ {
		w := (y - 40) / 2
		for x := 120 - w; x < 120+w; x++ {
			if x >= 0 && x < 240 {
				img.Set(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestZZMediaScreenshots(t *testing.T) {
	out := os.Getenv("WS_MEDIA_SHOT")
	if out == "" {
		t.Skip("WS_MEDIA_SHOT 未设置")
	}
	os.MkdirAll(out, 0o755)
	thumb := filepath.Join(out, "synth-thumb.png")
	synthThumb(t, thumb)

	// 合成波形
	wave := make([]byte, 40)
	for i := range wave {
		wave[i] = uint8(30 + (i*37)%200)
	}

	now := time.Now()
	msgs := []view.MessageRow{
		{ID: 1, ChatID: 2, SenderName: "合成用户", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "周末爬山拍的照片", Kind: view.KindPhoto,
			Media: &view.MessageMedia{Width: 320, Height: 240, ThumbHint: "320×240"}, TimeLabel: "13:00"},
		{ID: 2, ChatID: 2, SenderName: "合成用户", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "这段视频不错", Kind: view.KindVideo,
			Media: &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42, ThumbHint: "640×360"}, TimeLabel: "13:01"},
		{ID: 3, ChatID: 2, SenderName: "合成用户", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "", Kind: view.KindVoice,
			Media: &view.MessageMedia{DurationSec: 12, MimeType: "audio/ogg", FileName: "语音消息"}, TimeLabel: "13:02"},
		{ID: 4, ChatID: 2, SenderName: "合成用户", SenderInitial: "合", SenderColor: 0x4A90D9,
			Text: "需求文档", Kind: view.KindFile,
			Media: &view.MessageMedia{FileName: "需求评审-v3.docx", SizeBytes: 1258291}, TimeLabel: "13:03"},
	}

	extras := map[int64]MediaExtras{
		1: {ThumbPath: thumb},
		2: {ThumbPath: thumb},
		3: {Waveform: wave},
		4: {},
	}

	renderFn := func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.Hex("#ffffff")).Gap(8).Padding(10).Children(func() {
			for _, m := range msgs {
				MessageItem(c, MessageItemProps{Msg: m, MediaFor: func(msg view.MessageRow) MediaExtras {
					return extras[msg.ID]
				}})
				_ = now
			}
		})
	}

	// 浅色
	tester := ui.NewTesterWith(renderFn, 420, 900, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	f, _ := os.Create(filepath.Join(out, "media-light.png"))
	png.Encode(f, tester.Image())
	f.Close()

	// 深色
	tester2 := ui.NewTesterWith(renderFn, 420, 900, ui.TesterOptions{Dark: true})
	tester2.SetScale(2)
	tester2.Frame()
	tester2.Advance(300 * time.Millisecond)
	tester2.Frame()
	f2, _ := os.Create(filepath.Join(out, "media-dark.png"))
	png.Encode(f2, tester2.Image())
	f2.Close()

	t.Logf("wrote media-light.png / media-dark.png to %s", out)
}
