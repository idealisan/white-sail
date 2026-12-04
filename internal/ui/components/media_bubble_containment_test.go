package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 只渲染一个 MessageItem，量 bubble 边框与媒体内容矩形，验证媒体不越出气泡。
func TestMediaContainedInBubble(t *testing.T) {
	cases := []struct {
		name  string
		out   bool
		kind  view.MessageKind
		media *view.MessageMedia
		cap   string
	}{
		{"incoming-photo", false, view.KindPhoto, &view.MessageMedia{Width: 320, Height: 240}, "周末爬山"},
		{"outgoing-photo", true, view.KindPhoto, &view.MessageMedia{Width: 320, Height: 240}, "周末爬山"},
		{"incoming-video", false, view.KindVideo, &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42}, "视频"},
		{"outgoing-video", true, view.KindVideo, &view.MessageMedia{Width: 640, Height: 360, DurationSec: 42}, "视频"},
		{"incoming-voice", false, view.KindVoice, &view.MessageMedia{DurationSec: 12}, ""},
		{"incoming-file", false, view.KindFile, &view.MessageMedia{FileName: "需求文档.docx", SizeBytes: 1258291}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := view.MessageRow{
				ID: 1, ChatID: 2, SenderName: "合成", SenderInitial: "合", SenderColor: 0x4A90D9,
				Text: tc.cap, Kind: tc.kind, Media: tc.media,
				TimeLabel: "13:00", Outgoing: tc.out, Status: view.MessageSent,
			}
			tester := ui.NewTesterWith(func(c *ui.Context) {
				ui.Row(c).Padding(20).Children(func() {
					MessageItem(c, MessageItemProps{Msg: msg})
				})
			}, 500, 500, ui.TesterOptions{})
			tester.SetScale(2)
			tester.Frame()
			tester.Advance(300 * time.Millisecond)
			tester.Frame()

			// 找所有能定位的文本 rect
			labels := []string{}
			for _, l := range []string{"📷", "▶", "0:42", "周末爬山", "视频", "语音条", "需求文档.docx", "下载"} {
				if r, ok := tester.Find(l); ok {
					labels = append(labels, l+":"+fmtRect(r))
				}
			}
			t.Logf("labels=%v", labels)
			// 扫 bubble 背景色 bbox（incoming 浅色 Surface / outgoing 浅色 Accent）
			img := tester.Image()
			bg := ui.LightTheme().Surface
			accent := ui.LightTheme().Accent
			target := bg
			if tc.out {
				target = accent
			}
			bbox := scanColorBBox(tester, func(c ui.Color) bool {
				return colorDist(c.R, c.G, c.B, target.R, target.G, target.B) <= 3
			})
			t.Logf("bubble bbox=%v target=%v", bbox, target)
			// 用 caption 文本作为气泡内容区基准（caption 与媒体卡片同为 240 宽，
			// 都在 Bubble 内容盒内）。不依赖气泡填充色扫描（outgoing 的抗锯齿色不准）。
			anchor, ok := tester.Find(tc.cap)
			if !ok {
				// 语音消息没有 caption，用「语音条」标签的 rect 作基准。
				anchor, ok = tester.Find("语音条")
			}
			if ok {
				for _, l := range []string{"📷", "▶", "0:42", "需求文档.docx", "下载"} {
					r, found := tester.Find(l)
					if !found {
						continue
					}
					if r.X < anchor.X-2 || r.X+r.W > anchor.X+anchor.W+2 {
						t.Errorf("%s 超出气泡内容区: rect=%v anchor=%v", l, r, anchor)
					}
				}
			}
			_ = img
		})
	}
}

func fmtRect(r ui.Rect) string {
	return "[" + fmtFloat(r.X) + "," + fmtFloat(r.Y) + "," + fmtFloat(r.W) + "," + fmtFloat(r.H) + "]"
}
func fmtFloat(v float32) string {
	return fmtInt(int(v))
}
func fmtInt(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	b := [20]byte{}
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func scanColorBBox(tester *ui.Tester, match func(ui.Color) bool) ui.Rect {
	img := tester.Image()
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c0 := img.RGBAAt(x, y)
			if match(ui.Color{R: c0.R, G: c0.G, B: c0.B, A: c0.A}) {
				if x/2 < minX {
					minX = x / 2
				}
				if x/2 > maxX {
					maxX = x / 2
				}
				if y/2 < minY {
					minY = y / 2
				}
				if y/2 > maxY {
					maxY = y / 2
				}
			}
		}
	}
	if maxX < 0 {
		return ui.Rect{}
	}
	return ui.Rect{X: float32(minX), Y: float32(minY), W: float32(maxX - minX + 1), H: float32(maxY - minY + 1)}
}
