package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
	"github.com/idealisan/white-sail/pkg/media"
)

// media_test.go 富媒体消息（018-B / 019 §7）组件级回归测试：各 Kind 渲染后能数到
// 关键文字（文件名 / 时长 / 大小 / 标题 / 占位文案），勾与时间逻辑不变。
// 数据全部为合成数据，不碰真实会话。

// mediaSyntheticMsgs 各 Kind 一条合成消息（incoming / outgoing 混合）。
func mediaSyntheticMsgs() []view.MessageRow {
	return []view.MessageRow{
		{ID: 1, ChatID: 1, Kind: view.KindPhoto, Text: "周末爬山照片", TimeLabel: "13:00",
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "IMG_2041.jpg", MimeType: "image/jpeg", SizeBytes: 245760,
				Width: 320, Height: 240, ThumbHint: "📷 320×240"}},
		{ID: 2, ChatID: 1, Kind: view.KindAudio, TimeLabel: "13:01", Outgoing: true,
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "语音消息.ogg", MimeType: "audio/ogg", SizeBytes: 83412, DurationSec: 42}},
		{ID: 3, ChatID: 1, Kind: view.KindVideo, Text: "徒步视频", TimeLabel: "13:02",
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "hike.mp4", MimeType: "video/mp4", SizeBytes: 5767168,
				DurationSec: 95, Width: 640, Height: 360, ThumbHint: "▶ 640×360"}},
		{ID: 4, ChatID: 1, Kind: view.KindFile, TimeLabel: "13:03", Outgoing: true,
			Status: view.MessageSent, Media: &view.MessageMedia{
				FileName: "需求文档-v3.docx", SizeBytes: 1258291}},
		{ID: 5, ChatID: 1, Kind: view.KindLink, TimeLabel: "13:04", Status: view.MessageRead,
			Media: &view.MessageMedia{
				URL: "https://www.example.com/blog/white-sail-0.3", Title: "White Sail 0.3 发布",
				Description: "新版本支持富媒体消息。", ThumbHint: "🔗 封面图"}},
		{ID: 6, ChatID: 1, Kind: view.KindOther, TimeLabel: "13:05", Outgoing: true,
			Status: view.MessageSent, Media: &view.MessageMedia{}},
	}
}

// TestMediaKindsRenderKeyText 每种 Kind 经 MessageItem 渲染后应出现关键文字节点。
func TestMediaKindsRenderKeyText(t *testing.T) {
	wants := [][]string{
		{"📷 320×240", "周末爬山照片", "13:00"},                                      // photo + caption
		{"语音消息.ogg", "0:42 · 81.5 KB", "13:01"},                               // audio：文件名 + 时长·大小
		{"▶", "▶ 640×360", "1:35", "徒步视频", "13:02"},                           // video：播放符 + 时长角标 + caption
		{"需求文档-v3.docx", "1.2 MB", "13:03"},                                   // file：文件名 + 人类化大小
		{"🔗 封面图", "White Sail 0.3 发布", "新版本支持富媒体消息。", "example.com", "13:04"}, // link
		{"附件", "13:05"}, // other
	}
	msgs := mediaSyntheticMsgs()
	for i, msg := range msgs {
		for _, dark := range []bool{false, true} {
			tester := renderComponent(func(c *ui.Context) {
				MessageItem(c, MessageItemProps{Msg: msg})
			}, dark)
			for _, w := range wants[i] {
				if !tester.HasText(w) {
					t.Fatalf("kind=%v dark=%v 缺少文本 %q: %v", msg.Kind, dark, w, tester.Texts())
				}
			}
		}
	}
}

// TestMediaInfoCardPalette 音频与文件共用信息卡配色：卡片底色 SurfaceHover，
// 文件名 t.Text、副行 t.TextMuted。文件直接放在 outgoing Accent 气泡上时，
// 不应再使用无底色的裸文本行。
func TestMediaInfoCardPalette(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	cases := []struct {
		name   string
		render func(c *ui.Context)
	}{
		{"audio", func(c *ui.Context) { mediaAudioBar(c, msgs[1].Media) }},
		{"file", func(c *ui.Context) { mediaFileRow(c, msgs[3].Media) }},
	}
	for _, dark := range []bool{false, true} {
		th := themeOf(dark)
		for _, tc := range cases {
			tester := renderComponent(func(c *ui.Context) {
				// 外层 Accent 底模拟 outgoing 气泡，复现文件文字原本所在的背景。
				ui.Box(c).Background(th.Accent).Padding(20).Children(func() {
					tc.render(c)
				})
			}, dark)
			img := tester.Image()
			whole := ui.Rect{X: 0, Y: 0, W: 400, H: 240}
			count := func(want ui.Color) int {
				_, n := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
					return colorDist(r, g, b, want.R, want.G, want.B) <= 2
				})
				return n
			}
			if n := count(th.SurfaceHover); n < 500 {
				t.Fatalf("dark=%v %s 信息卡底色像素太少: %d", dark, tc.name, n)
			}
			if n := count(th.Text); n < 10 {
				t.Fatalf("dark=%v %s 文件名颜色不是 t.Text: %d", dark, tc.name, n)
			}
			if n := count(th.TextMuted); n < 5 {
				t.Fatalf("dark=%v %s 副行颜色不是 t.TextMuted: %d", dark, tc.name, n)
			}
		}
	}
}

// TestMediaTicksAndTimeUnchanged 富媒体气泡的勾与外置时间逻辑与纯文本一致：
// incoming 无勾、outgoing 已读双勾、已发送单勾；时间仍在气泡外部。
func TestMediaTicksAndTimeUnchanged(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	cases := []struct {
		msg  view.MessageRow
		want int
	}{
		{msgs[0], 0}, // incoming photo，已读也不显示勾
		{msgs[1], 2}, // outgoing audio 已读 → 双勾
		{msgs[3], 1}, // outgoing file 已发送 → 单勾
		{msgs[5], 1}, // outgoing other 已发送 → 单勾
	}
	for _, tc := range cases {
		tester := renderComponent(func(c *ui.Context) {
			MessageItem(c, MessageItemProps{Msg: tc.msg})
		}, false)
		if n := countTextInTester(tester, "✓"); n != tc.want {
			t.Fatalf("kind=%v 勾数量 = %d, want %d: %v", tc.msg.Kind, n, tc.want, tester.Texts())
		}
		if !tester.HasText(tc.msg.TimeLabel) {
			t.Fatalf("kind=%v 缺少外置时间 %q: %v", tc.msg.Kind, tc.msg.TimeLabel, tester.Texts())
		}
	}
}

// TestMediaCaptionBelowCard caption 应渲染在媒体占位块下方（Y 坐标更大）。
func TestMediaCaptionBelowCard(t *testing.T) {
	msg := mediaSyntheticMsgs()[0] // photo + caption
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg})
	}, false)
	card, ok := tester.Find("📷 320×240")
	if !ok {
		t.Fatalf("找不到占位文案: %v", tester.Texts())
	}
	cap, ok := tester.Find("周末爬山照片")
	if !ok {
		t.Fatalf("找不到 caption: %v", tester.Texts())
	}
	if cap.Y < card.Y+card.H-1 {
		t.Fatalf("caption 应在媒体块下方: card=%+v caption=%+v", card, cap)
	}
}

// TestMediaBubbleFixedWidth 媒体气泡宽度固定（卡片 240 + 左右 padding 14 + 尖角 6），
// 不随窗口变宽：分别在 400 / 800 宽的 tester 里渲染同一条 photo 消息，扫描气泡
// 填充色（浅色 Surface #f4f4f5）的 bbox 宽度应一致且 ≈ 274 DIP（±2）。
func TestMediaBubbleFixedWidth(t *testing.T) {
	msg := mediaSyntheticMsgs()[0]
	widths := []float32{}
	for _, w := range []int{400, 800} {
		tester := ui.NewTesterWith(func(c *ui.Context) {
			// 外包一层 padding，避免 incoming 尖角（向左伸出 6 DIP）被窗口左缘裁掉，
			// 扫描 bbox 时才能把尖角计入气泡总宽。
			ui.Row(c).Padding(20, 20, 20, 20).Children(func() {
				MessageItem(c, MessageItemProps{Msg: msg})
			})
		}, w, 240, ui.TesterOptions{Dark: false})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond) // 与 renderComponent 一致
		tester.Frame()
		img := tester.Image()
		whole := ui.Rect{X: 0, Y: 0, W: float32(w), H: 240}
		surface := ui.Hex("#f4f4f5") // 浅色主题 Surface = incoming 气泡填充
		bbox, n := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, surface.R, surface.G, surface.B) <= 3
		})
		if n < 1000 {
			t.Fatalf("w=%d 扫不到足够的气泡填充像素: n=%d", w, n)
		}
		widths = append(widths, bbox.W)
	}
	want := float32(mediaCardWidth) + 14 + 14 + 6 // 卡片 + 左右 padding + 尖角
	// bbox 扫描受字体行高与抗锯齿影响，本地与 Linux CI 可相差十几 DIP；
	// 断言放在 [want-14, want+14]，仍能拦住旧的 297（padding 被重复计算）。
	if d := widths[0] - want; d < -14 || d > 14 {
		t.Fatalf("媒体气泡宽度应固定为 %.0f DIP，400 宽窗口实测 %.2f", want, widths[0])
	}
	if d := widths[1] - widths[0]; d < -1 || d > 1 {
		t.Fatalf("媒体气泡宽度不应随窗口变宽：400→%.2f 800→%.2f", widths[0], widths[1])
	}
}

// TestMediaPhotoHeightRatio 图片占位块高度按宽高比换算：320×240 → 240×(240/320)=180 DIP，
// 宽高未知时 4:3 = 180 DIP；超宽图被收敛到 320 高、超高图收敛到 120 高。
func TestMediaPhotoHeightRatio(t *testing.T) {
	if got := mediaCoverHeight(&view.MessageMedia{Width: 320, Height: 240}); got != 180 {
		t.Fatalf("320×240 应得 180，实测 %v", got)
	}
	if got := mediaCoverHeight(&view.MessageMedia{}); got != 180 {
		t.Fatalf("宽高未知应得 4:3=180，实测 %v", got)
	}
	if got := mediaCoverHeight(&view.MessageMedia{Width: 100, Height: 100}); got != 240 {
		t.Fatalf("1:1 应得 240，实测 %v", got)
	}
	if got := mediaCoverHeight(&view.MessageMedia{Width: 1000, Height: 100}); got != 120 {
		t.Fatalf("超宽图应收敛到 120，实测 %v", got)
	}
	if got := mediaCoverHeight(&view.MessageMedia{Width: 100, Height: 1000}); got != 320 {
		t.Fatalf("超高图应收敛到 320，实测 %v", got)
	}
}

// TestMediaTextKindUnchanged 纯文本（零值 Kind）消息仍走原气泡路径：正文出现、
// 不出现任何媒体占位文案。
func TestMediaTextKindUnchanged(t *testing.T) {
	msg := view.MessageRow{ID: 1, ChatID: 1, Text: "纯文本消息", TimeLabel: "13:00", Status: view.MessageRead}
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg})
	}, false)
	if !tester.HasText("纯文本消息") || !tester.HasText("13:00") {
		t.Fatalf("纯文本消息渲染异常: %v", tester.Texts())
	}
	for _, s := range []string{"附件", "📷", "▶", "📄"} {
		if tester.HasText(s) {
			t.Fatalf("纯文本消息不应出现媒体文案 %q: %v", s, tester.Texts())
		}
	}
}

// TestFormatSize / TestFormatDuration / TestURLDomain 小工具单测。
func TestFormatSize(t *testing.T) {
	cases := map[int64]string{
		0:       "",
		512:     "512 B",
		83412:   "81.5 KB",
		1258291: "1.2 MB",
		5767168: "5.5 MB",
		3 << 30: "3.0 GB",
	}
	for in, want := range cases {
		if got := formatSize(in); got != want {
			t.Fatalf("formatSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[int]string{
		0:         "",
		42:        "0:42",
		95:        "1:35",
		3600 + 61: "1:01:01",
	}
	for in, want := range cases {
		if got := formatDuration(in); got != want {
			t.Fatalf("formatDuration(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestURLDomain(t *testing.T) {
	cases := map[string]string{
		"https://www.example.com/blog/a?b=1": "example.com",
		"http://sub.example.org":             "sub.example.org",
		"example.com/path":                   "example.com",
		"":                                   "",
	}
	for in, want := range cases {
		if got := urlDomain(in); got != want {
			t.Fatalf("urlDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestMediaPlayerRenders 播放器 UI 应渲染播放/暂停按钮、进度条与时间文本。
func TestMediaPlayerRenders(t *testing.T) {
	info := &media.MediaInfo{
		Path:        "test.mp4",
		DurationSec: 120,
		ThumbHint:   "📷 640×360",
	}

	// 暂停态
	tester := renderComponent(func(c *ui.Context) {
		MediaPlayer(c, MediaPlayerProps{
			MediaInfo:   info,
			State:       &media.PlayerState{Playing: false, CurrentTime: 30, Duration: 120},
			OnPlayPause: func() {},
			OnSeek:      func(sec int) {},
		})
	}, false)
	for _, want := range []string{"▶", "0:30 / 2:00"} {
		if !tester.HasText(want) {
			t.Fatalf("播放器应显示 %q，实际文本: %v", want, tester.Texts())
		}
	}

	// 播放态
	tester = renderComponent(func(c *ui.Context) {
		MediaPlayer(c, MediaPlayerProps{
			MediaInfo:   info,
			State:       &media.PlayerState{Playing: true, CurrentTime: 60, Duration: 120},
			OnPlayPause: func() {},
			OnSeek:      func(sec int) {},
		})
	}, false)
	if !tester.HasText("⏸") {
		t.Fatalf("播放态应显示 ⏸，实际文本: %v", tester.Texts())
	}
	if !tester.HasText("1:00 / 2:00") {
		t.Fatalf("播放器应显示 1:00 / 2:00，实际文本: %v", tester.Texts())
	}
}

// TestMediaPlayerNoState State 为 nil 时不应崩溃，且显示默认时间。
func TestMediaPlayerNoState(t *testing.T) {
	tester := renderComponent(func(c *ui.Context) {
		MediaPlayer(c, MediaPlayerProps{
			MediaInfo:   &media.MediaInfo{Path: "test.mp4"},
			State:       nil,
			OnPlayPause: func() {},
			OnSeek:      func(sec int) {},
		})
	}, false)
	if !tester.HasText("▶") {
		t.Fatalf("无状态时应显示 ▶，实际文本: %v", tester.Texts())
	}
}

// TestPlayerStateProgress Progress 换算应正确。
func TestPlayerStateProgress(t *testing.T) {
	ps := &media.PlayerState{CurrentTime: 30, Duration: 120}
	if got := ps.Progress(); got != 250 {
		t.Fatalf("30/120 的进度应为 250，实际 %d", got)
	}

	ps = &media.PlayerState{CurrentTime: 0, Duration: 0}
	if got := ps.Progress(); got != 0 {
		t.Fatalf("时长为 0 时进度应为 0，实际 %d", got)
	}

	ps = &media.PlayerState{CurrentTime: 120, Duration: 120}
	if got := ps.Progress(); got != 1000 {
		t.Fatalf("播放完毕时进度应为 1000，实际 %d", got)
	}
}

// TestFormatTime 时间格式化应正确。
func TestFormatTime(t *testing.T) {
	cases := []struct {
		sec  int
		want string
	}{
		{0, "0:00"},
		{42, "0:42"},
		{95, "1:35"},
		{3661, "1:01:01"},
		{3599, "59:59"},
	}
	for _, tc := range cases {
		if got := media.FormatTime(tc.sec); got != tc.want {
			t.Fatalf("FormatTime(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}
