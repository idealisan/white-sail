package components

import (
	"bytes"
	"encoding/base64"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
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
		{"▶", "640×360", "1:35", "徒步视频", "13:02"},                             // video：播放角标 + 尺寸 + 时长角标 + caption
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

// ---------- 028 §6 媒体真实渲染回归（全部合成数据，不碰真实会话） ----------

// syntheticThumbPNG 是 1×1 纯红 PNG（base64 解码），用于验证缩略图真实绘制。
// 合法 PNG 字节，ui.DecodeImage 可解码；渲染后红色像素应覆盖媒体卡片区域。
func syntheticThumbPNG(t *testing.T) []byte {
	t.Helper()
	const b64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("解码合成 PNG 失败: %v", err)
	}
	return data
}

// writeSyntheticThumb 把合成 PNG 写到项目 TMP 目录，返回本地路径。
//
//	AGENTS.md：临时文件一律放项目内 TMP/，不用系统临时目录。
func writeSyntheticThumb(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "TMP")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建 TMP 目录失败: %v", err)
	}
	path := filepath.Join(dir, "media_thumb_test.png")
	if err := os.WriteFile(path, syntheticThumbPNG(t), 0o644); err != nil {
		t.Fatalf("写合成缩略图失败: %v", err)
	}
	return path
}

// countRedPixels 统计 img 中「红 > 200 且绿蓝 < 80」的像素数（合成 PNG 为纯红）。
func countRedPixels(img *image.RGBA) int {
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 80 && c.B < 80 {
				n++
			}
		}
	}
	return n
}

// TestMediaPhotoThumbRendersImage 有 ThumbPath 时画真实缩略图，不再显示 📷 占位。
func TestMediaPhotoThumbRendersImage(t *testing.T) {
	path := writeSyntheticThumb(t)
	msg := view.MessageRow{ID: 1, ChatID: 1, Kind: view.KindPhoto, Text: "带缩略图", TimeLabel: "13:00",
		Status: view.MessageRead, Media: &view.MessageMedia{Width: 320, Height: 240, ThumbHint: "📷 320×240"}}
	render := func(thumb string) *ui.Tester {
		return renderComponent(func(c *ui.Context) {
			MessageItem(c, MessageItemProps{Msg: msg, MediaFor: func(view.MessageRow) MediaExtras {
				return MediaExtras{ThumbPath: thumb}
			}})
		}, false)
	}
	withThumb := render(path)
	if n := countRedPixels(withThumb.Image()); n < 1000 {
		t.Fatalf("有 ThumbPath 应画出真实图片（红色像素），实测 %d", n)
	}
	if withThumb.HasText("📷 320×240") {
		t.Fatalf("有真实缩略图时不应显示占位文案: %v", withThumb.Texts())
	}
	if !withThumb.HasText("带缩略图") {
		t.Fatalf("caption 应继续渲染: %v", withThumb.Texts())
	}
	without := render("")
	if n := countRedPixels(without.Image()); n != 0 {
		t.Fatalf("无 ThumbPath 不应画图片，实测红色像素 %d", n)
	}
	if !without.HasText("📷 320×240") {
		t.Fatalf("无 ThumbPath 应回退占位文案: %v", without.Texts())
	}
}

// TestMediaVideoThumbWithPlayBadge 视频有缩略图时仍显示 ▶ 角标与时长，点击封面触发 OnPlay。
func TestMediaVideoThumbWithPlayBadge(t *testing.T) {
	path := writeSyntheticThumb(t)
	msg := view.MessageRow{ID: 2, ChatID: 1, Kind: view.KindVideo, Text: "封面视频", TimeLabel: "13:01",
		Media: &view.MessageMedia{DurationSec: 95, Width: 640, Height: 360, ThumbHint: "▶ 640×360"}}
	plays := 0
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg, MediaFor: func(view.MessageRow) MediaExtras {
			return MediaExtras{ThumbPath: path, OnPlay: func() { plays++ }}
		}})
	}, false)
	if n := countRedPixels(tester.Image()); n < 1000 {
		t.Fatalf("视频封面应画出真实图片，实测红色像素 %d", n)
	}
	if !tester.HasText("▶") || !tester.HasText("1:35") {
		t.Fatalf("视频应显示 ▶ 角标与时长: %v", tester.Texts())
	}
	if err := tester.Click("视频封面"); err != nil {
		t.Fatalf("点击视频封面失败: %v", err)
	}
	tester.Frame()
	if plays != 1 {
		t.Fatalf("OnPlay 应触发 1 次，实测 %d", plays)
	}
}

// TestMediaVoiceWaveformLayout 语音波形高度固定 14 DIP，卡片高度固定 40 DIP，
// 且波形宽度不超过媒体卡片宽度；有波形时画波形柱（合成采样），无波形时回退渐变条。
func TestMediaVoiceWaveformLayout(t *testing.T) {
	msg := view.MessageRow{ID: 3, ChatID: 1, Kind: view.KindVoice, TimeLabel: "13:02",
		Media: &view.MessageMedia{FileName: "voice.ogg", DurationSec: 12, SizeBytes: 4096}}
	wave := make([]byte, 32)
	for i := range wave {
		wave[i] = byte(40 + (i*7)%200)
	}
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg, MediaFor: func(view.MessageRow) MediaExtras {
			return MediaExtras{Waveform: wave}
		}})
	}, false)
	waveRect, ok := tester.Find("语音波形")
	if !ok {
		t.Fatalf("找不到波形节点: %v", tester.Texts())
	}
	if waveRect.H < 13 || waveRect.H > 15 {
		t.Fatalf("波形高度应约 14 DIP，实测 %.2f", waveRect.H)
	}
	if waveRect.W > mediaCardWidth {
		t.Fatalf("波形宽度不应超过媒体卡片 %d，实测 %.2f", mediaCardWidth, waveRect.W)
	}
	if !tester.HasText("voice.ogg") || !tester.HasText("0:12 · 4.0 KB") {
		t.Fatalf("语音应保留文件名与时长·大小: %v", tester.Texts())
	}
	// 波形三角形区域应扫到 Accent 像素（合成波形柱）。
	th := themeOf(false)
	img := tester.Image()
	accentPixels := 0
	for y := int(waveRect.Y * 2); y < int((waveRect.Y+waveRect.H)*2); y++ {
		for x := int(waveRect.X * 2); x < int((waveRect.X+waveRect.W)*2); x++ {
			c := img.RGBAAt(x, y)
			if colorDist(c.R, c.G, c.B, th.Accent.R, th.Accent.G, th.Accent.B) <= 6 {
				accentPixels++
			}
		}
	}
	if accentPixels < 20 {
		t.Fatalf("有波形采样时应画出波形柱（Accent 像素），实测 %d", accentPixels)
	}
}

// TestMediaVoiceBarHeightFixed 语音卡片高度固定 40 DIP（含长文件名 / 无波形），
// 用 Label 直接量卡片与波形盒，确保布局不随内容变化、波形不超卡片宽度。
func TestMediaVoiceBarHeightFixed(t *testing.T) {
	msg := &view.MessageMedia{FileName: "一个非常非常长的语音文件名.ogg", DurationSec: 42, SizeBytes: 83412}
	for _, wave := range [][]byte{nil, bytes.Repeat([]byte{128}, 48)} {
		tester := renderComponent(func(c *ui.Context) {
			MediaBlock(c, MediaProps{Kind: view.KindVoice, Media: msg, Waveform: wave})
		}, false)
		card, ok := tester.Find("语音条")
		if !ok {
			t.Fatalf("找不到语音卡片: %v", tester.Texts())
		}
		if card.H != float32(mediaAudioBarHeight) {
			t.Fatalf("语音卡片高度应固定 %d，实测 %.2f", mediaAudioBarHeight, card.H)
		}
		if card.W > mediaCardWidth {
			t.Fatalf("语音卡片宽度 %.2f 超过媒体卡片 %d", card.W, mediaCardWidth)
		}
		waveRect, ok := tester.Find("语音波形")
		if !ok {
			t.Fatalf("找不到波形节点: %v", tester.Texts())
		}
		if waveRect.W > mediaCardWidth {
			t.Fatalf("波形宽度 %.2f 超过媒体卡片 %d", waveRect.W, mediaCardWidth)
		}
	}
}

// TestMediaPlayDownloadCallbacks OnPlay / OnDownload 点击回调各触发一次；
// nil 时不画交互按钮（界面上不出现「播放语音」「下载」标签）。
func TestMediaPlayDownloadCallbacks(t *testing.T) {
	playMsg := view.MessageRow{ID: 4, ChatID: 1, Kind: view.KindVoice, TimeLabel: "13:03",
		Media: &view.MessageMedia{FileName: "a.ogg", DurationSec: 5}}
	plays := 0
	playTester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: playMsg, MediaFor: func(view.MessageRow) MediaExtras {
			return MediaExtras{OnPlay: func() { plays++ }}
		}})
	}, false)
	if err := playTester.Click("播放语音"); err != nil {
		t.Fatalf("点击播放按钮失败: %v", err)
	}
	playTester.Frame()
	if plays != 1 {
		t.Fatalf("OnPlay 应触发 1 次，实测 %d", plays)
	}

	fileMsg := view.MessageRow{ID: 5, ChatID: 1, Kind: view.KindFile, TimeLabel: "13:04",
		Media: &view.MessageMedia{FileName: "report.docx", SizeBytes: 1258291}}
	downloads := 0
	fileTester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: fileMsg, MediaFor: func(view.MessageRow) MediaExtras {
			return MediaExtras{OnDownload: func() { downloads++ }}
		}})
	}, false)
	if err := fileTester.Click("下载文件"); err != nil {
		t.Fatalf("点击下载按钮失败: %v", err)
	}
	fileTester.Frame()
	if downloads != 1 {
		t.Fatalf("OnDownload 应触发 1 次，实测 %d", downloads)
	}

	// nil 回调：不出现交互标签。
	plain := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: fileMsg})
	}, false)
	if plain.HasText("下载") {
		t.Fatalf("OnDownload 为 nil 时不应画下载按钮: %v", plain.Texts())
	}
}
