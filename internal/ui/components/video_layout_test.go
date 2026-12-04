package components

// 视频消息所有元素的精确坐标诊断（含封面/角标/caption/勾/时间）。
import (
	"bytes"
	"fmt"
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

func dumpAll(t *testing.T, tester *ui.Tester, labels []string) {
	for _, lb := range labels {
		r, ok := tester.Find(lb)
		if !ok {
			continue
		}
		fmt.Printf("  %-14s L=%6.1f T=%6.1f R=%6.1f B=%6.1f W=%6.1f H=%6.1f cx=%6.1f cy=%6.1f\n",
			trunc(lb), r.X, r.Y, r.X+r.W, r.Y+r.H, r.W, r.H, centerX(r), centerY(r))
	}
}

func TestVideoAllElementsLayout(t *testing.T) {
	for _, withThumb := range []bool{false, true} {
		name := "no-thumb"
		if withThumb {
			name = "with-thumb"
		}
		t.Run(name, func(t *testing.T) {
			msg := view.MessageRow{
				ID: 2, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
				Text: "视频caption", Kind: view.KindVideo,
				Media:     &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42, ThumbHint: "640×360"},
				TimeLabel: "13:01", Outgoing: false, Status: view.MessageSent,
			}
			var extras MediaExtras
			if withThumb {
				path := filepath.Join(t.TempDir(), "thumb.png")
				_ = os.WriteFile(path, encodePNG(image.NewRGBA(image.Rect(0, 0, 64, 64))), 0o644)
				extras.ThumbPath = path
			}
			tester := ui.NewTesterWith(func(c *ui.Context) {
				ui.Column(c).Children(func() {
					MessageItem(c, MessageItemProps{Msg: msg, MediaFor: func(view.MessageRow) MediaExtras { return extras }})
				})
			}, 700, 600, ui.TesterOptions{})
			tester.SetScale(2)
			tester.Frame()
			tester.Advance(300 * time.Millisecond)
			tester.Frame()
			fmt.Printf("\n===== video %s =====\n", name)
			b, _ := tester.Find("bubble-2")
			fmt.Printf("  %-14s L=%6.1f T=%6.1f R=%6.1f B=%6.1f W=%6.1f H=%6.1f cx=%6.1f cy=%6.1f\n",
				"bubble", b.X, b.Y, b.X+b.W, b.Y+b.H, b.W, b.H, centerX(b), centerY(b))
			dumpAll(t, tester, []string{"视频封面", "▶", "0:42", "640×360", "视频caption", "13:01", "头像：合成"})
		})
	}
}

func syntheticThumbSource(t *testing.T) ui.ImageSource {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{60, 140, 240, 255}}, image.Point{}, draw.Src)
	src, err := ui.DecodeImage(encodePNG(img))
	if err != nil {
		t.Fatal(err)
	}
	return src
}
func encodePNG(im *image.RGBA) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, im)
	return buf.Bytes()
}

func centerX(r ui.Rect) float32 { return r.X + r.W/2 }
func centerY(r ui.Rect) float32 { return r.Y + r.H/2 }
func trunc(s string) string {
	if len(s) > 14 {
		return s[:14]
	}
	return s
}
