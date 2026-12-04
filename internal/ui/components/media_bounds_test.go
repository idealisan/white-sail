package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 精确测量 MessageItem 气泡四边框 + 每个子元素相对边框的位置。
func TestVideoBadgeAtCoverBottomRight(t *testing.T) {
	msg := view.MessageRow{
		ID: 2, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
		Text: "视频 caption", Kind: view.KindVideo,
		Media:     &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42, ThumbHint: "640×360"},
		TimeLabel: "13:01",
	}
	// 只用 MessageItem，无外层 Row/Padding，坐标即最终坐标。
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			MessageItem(c, MessageItemProps{Msg: msg})
		})
	}, 600, 400, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	img := tester.Image()
	t.Logf("image size px=%dx%d (DIP=%dx%d)", img.Bounds().Dx(), img.Bounds().Dy(), img.Bounds().Dx()/2, img.Bounds().Dy()/2)

	// 气泡填充色 bbox（逐像素+容差，与 TestMediaBubbleFixedWidth 一致）
	surface := ui.Hex("#f4f4f5")
	whole := ui.Rect{X: 0, Y: 0, W: 600, H: 400}
	bbox, _ := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
		return colorDist(r, g, b, surface.R, surface.G, surface.B) <= 3
	})
	t.Logf("=== 气泡填充 bbox: L=%.1f T=%.1f R=%.1f B=%.1f (W=%.1f H=%.1f) ===",
		bbox.X, bbox.Y, bbox.X+bbox.W, bbox.Y+bbox.H, bbox.W, bbox.H)

	// 每个子元素 rect 与相对气泡边框的偏移
	for _, label := range []string{"头像：合", "视频 caption", "▶", "0:42", "13:01", "视频封面"} {
		r, ok := tester.Find(label)
		if !ok {
			t.Logf("%s: 未找到", label)
			continue
		}
		L, T := r.X, r.Y
		R, B := r.X+r.W, r.Y+r.H
		t.Logf("%-12s rect: L=%.1f T=%.1f R=%.1f B=%.1f | 相对气泡: ΔL=%.1f ΔT=%.1f ΔR=%.1f ΔB=%.1f",
			label, L, T, R, B,
			L-bbox.X, T-bbox.Y, R-(bbox.X+bbox.W), B-(bbox.Y+bbox.H))
		if label == "0:42" {
			// 时长角标必须靠封面底部（封面 B≈144），不能停在封面中部。
			if T < bbox.Y+100 {
				t.Errorf("时长角标应靠封面底部，实际 T=%.1f bubble.T=%.1f", T, bbox.Y)
			}
		}
	}
}
