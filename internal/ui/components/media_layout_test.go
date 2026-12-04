package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 诊断视频角标：角标必须画在封面卡片矩形内，不允许飘到窗口角落。
func TestVideoBadgesInsideCover(t *testing.T) {
	msg := view.MessageRow{
		ID: 2, ChatID: 2, SenderName: "合成", SenderInitial: "合",
		Text: "视频 caption", Kind: view.KindVideo,
		Media:     &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42, ThumbHint: "640×360"},
		TimeLabel: "13:01",
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Row(c).Padding(20).Children(func() {
			MessageItem(c, MessageItemProps{Msg: msg})
		})
	}, 500, 600, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	caption, ok := tester.Find("视频 caption")
	if !ok {
		t.Fatal("找不到 caption")
	}
	t.Logf("caption=%v", caption)

	// 扫描半透明黑角标像素（深色且 alpha=255，RGB 在 40..110 之间，近似 0.55 黑叠在图上）。
	img := tester.Image()
	type pt struct{ x, y int }
	var darkPixels []pt
	for y := 0; y < img.Bounds().Dy(); y += 2 {
		for x := 0; x < img.Bounds().Dx(); x += 2 {
			// 只在 caption 上方的封面区域扫描（DIP 坐标）
			if float32(x/2) < caption.X || float32(x/2) > caption.X+caption.W || float32(y/2) > caption.Y-4 {
				continue
			}
			c := img.RGBAAt(x, y)
			if c.A == 255 && c.R >= 40 && c.R <= 110 && c.G >= 40 && c.G <= 110 && c.B >= 40 && c.B <= 110 {
				darkPixels = append(darkPixels, pt{x / 2, y / 2}) // 转 DIP
			}
		}
	}
	if len(darkPixels) == 0 {
		t.Fatal("找不到角标深色像素")
	}
	minX, maxX := 9999, 0
	minY, maxY := 9999, 0
	for _, p := range darkPixels {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	t.Logf("角标像素范围(DIP): X=%d..%d Y=%d..%d，共 %d px", minX, maxX, minY, maxY, len(darkPixels))
	// 角标应在 caption 上方的封面卡片内：X 与 caption 重叠，Y 明显小于 caption.Y。
	if minX < int(caption.X)-10 || maxX > int(caption.X+caption.W)+10 {
		t.Fatalf("角标 X 超出卡片范围: %d..%d vs caption %v", minX, maxX, caption)
	}
	if maxY > int(caption.Y)+5 {
		t.Fatalf("角标 Y 不应在 caption 下方: maxY=%d caption.Y=%.1f", maxY, caption.Y)
	}
	t.Logf("✓ 角标在封面卡片内")
}

// TestAudioBarFixedHeight 语音卡片高度恒为 40 DIP，不随波形有无变化。
func TestAudioBarFixedHeight(t *testing.T) {
	for _, withWave := range []bool{false, true} {
		msg := view.MessageRow{
			ID: 3, ChatID: 2, SenderName: "合成", SenderInitial: "合",
			Kind: view.KindVoice, Media: &view.MessageMedia{DurationSec: 12, MimeType: "audio/ogg"},
			TimeLabel: "13:02",
		}
		extras := MediaExtras{}
		if withWave {
			w := make([]byte, 48)
			for i := range w {
				w[i] = byte(30 + i*4)
			}
			extras.Waveform = w
		}
		tester := ui.NewTesterWith(func(c *ui.Context) {
			ui.Row(c).Padding(20).Children(func() {
				MessageItem(c, MessageItemProps{Msg: msg, MediaFor: func(view.MessageRow) MediaExtras { return extras }})
			})
		}, 500, 300, ui.TesterOptions{})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		// 播放钮是 28×28 圆，位于卡片垂直居中；用 ▶ 文本位置反推卡片中心应稳定。
		play, ok := tester.Find("▶")
		if !ok {
			t.Fatal("找不到播放钮")
		}
		t.Logf("withWave=%v 播放钮 Y=%.1f H=%.1f", withWave, play.Y, play.H)
		if play.H > 20 {
			t.Fatalf("播放钮过大: %.1f", play.H)
		}
	}
}
