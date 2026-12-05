package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// media_test.go 富媒体消息（034 P1）组件级回归测试：八类媒体各有专用分支，
// 几何优先用无障碍 label 抓取（Find / AccessAll），颜色类断言用像素扫描兜底。
// 数据全部为合成数据，不碰真实会话。

// mediaSyntheticMsgs 八类媒体各一条（incoming / outgoing 混合）。
func mediaSyntheticMsgs() []view.MessageRow {
	return []view.MessageRow{
		{ID: 1, ChatID: 1, Kind: view.KindPhoto, Text: "周末爬山照片", TimeLabel: "13:00",
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "IMG_2041.jpg", MimeType: "image/jpeg", SizeBytes: 245760,
				Width: 320, Height: 240, ThumbHint: "320×240"}},
		{ID: 2, ChatID: 1, Kind: view.KindPhoto, TimeLabel: "13:06", Outgoing: true,
			Status: view.MessageSent, Media: &view.MessageMedia{
				Width: 320, Height: 240, ThumbHint: "320×240"}},
		{ID: 3, ChatID: 1, Kind: view.KindGIF, TimeLabel: "13:07", Outgoing: true,
			Status: view.MessageRead, Media: &view.MessageMedia{
				Width: 320, Height: 180, DurationSec: 15, ThumbHint: "320×180"}},
		{ID: 4, ChatID: 1, Kind: view.KindVideo, Text: "徒步视频", TimeLabel: "13:02",
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "hike.mp4", MimeType: "video/mp4", SizeBytes: 5767168,
				DurationSec: 95, Width: 640, Height: 360, ThumbHint: "640×360"}},
		{ID: 5, ChatID: 1, Kind: view.KindVideoNote, TimeLabel: "13:08", Outgoing: true,
			Status: view.MessageRead, Media: &view.MessageMedia{DurationSec: 15}},
		{ID: 6, ChatID: 1, Kind: view.KindVoice, TimeLabel: "13:01", Outgoing: true,
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "语音消息.ogg", MimeType: "audio/ogg", SizeBytes: 83412, DurationSec: 42}},
		{ID: 7, ChatID: 1, Kind: view.KindAudio, TimeLabel: "13:09",
			Status: view.MessageRead, Media: &view.MessageMedia{
				FileName: "song.mp3", Title: "歌曲标题", SizeBytes: 8493465, DurationSec: 204}},
		{ID: 8, ChatID: 1, Kind: view.KindFile, Text: "季度报告", TimeLabel: "13:03", Outgoing: true,
			Status: view.MessageSent, Media: &view.MessageMedia{
				FileName: "季度报告.pdf", SizeBytes: 1258291}},
		{ID: 9, ChatID: 1, Kind: view.KindSticker, TimeLabel: "13:10",
			Status: view.MessageRead, Media: &view.MessageMedia{Width: 200, Height: 200}},
		{ID: 10, ChatID: 1, Kind: view.KindSticker, TimeLabel: "13:11", Outgoing: true,
			Status: view.MessageRead, Media: &view.MessageMedia{Width: 200, Height: 200}},
	}
}

// renderMedia 在足够大的无窗口 Tester 里渲染一条消息（含 20 DIP 外边距）。
func renderMedia(t *testing.T, msg view.MessageRow, dark bool) *ui.Tester {
	t.Helper()
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			MessageItem(c, MessageItemProps{Msg: msg})
		})
	}, 900, 700, ui.TesterOptions{Dark: dark})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester
}

// findLabel 断言 label 存在并返回其矩形。
func findLabel(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tester.Find(label)
	if !ok {
		t.Fatalf("找不到控件 label %q: %v", label, tester.Texts())
	}
	return r
}

// TestMediaKindsRenderKeyText 八类媒体经 MessageItem 渲染后应出现关键文字。
func TestMediaKindsRenderKeyText(t *testing.T) {
	wants := [][]string{
		{"320×240", "周末爬山照片", "13:00"},          // photo + caption
		{"320×240", "13:06"},                    // photo 无 caption
		{"GIF 0:15", "320×180", "13:07"},        // GIF
		{"1:35", "640×360", "徒步视频", "13:02"},    // video + caption
		{"0:15", "13:08"},                       // 圆形视频消息
		{"语音消息.ogg", "0:42 · 81.5 KB", "13:01"}, // 语音
		{"歌曲标题", "3:24 · 8.1 MB", "13:09"},      // 音乐
		{"季度报告.pdf", "1.2 MB", "季度报告", "13:03"}, // 文件 + caption
		{"贴纸", "13:10"},                         // incoming 贴纸
		{"贴纸", "13:11"},                         // outgoing 贴纸
	}
	msgs := mediaSyntheticMsgs()
	for i, msg := range msgs {
		for _, dark := range []bool{false, true} {
			tester := renderMedia(t, msg, dark)
			for _, w := range wants[i] {
				if !tester.HasText(w) {
					t.Fatalf("kind=%v dark=%v 缺少文本 %q: %v", msg.Kind, dark, w, tester.Texts())
				}
			}
		}
	}
}

// TestMediaTicksAndTime 媒体消息不再外置时间：勾数量按状态出现，
// 时间文字仍能在媒体胶囊或气泡内找到。
func TestMediaTicksAndTime(t *testing.T) {
	cases := []struct {
		idx  int
		want int
	}{
		{0, 0}, // incoming photo
		{1, 1}, // outgoing photo 已发送
		{2, 2}, // outgoing GIF 已读
		{3, 0}, // incoming video
		{4, 2}, // outgoing round video 已读
		{5, 2}, // outgoing voice 已读
		{6, 0}, // incoming audio
		{7, 1}, // outgoing file 已发送
		{8, 0}, // incoming sticker
		{9, 2}, // outgoing sticker 已读
	}
	msgs := mediaSyntheticMsgs()
	for _, tc := range cases {
		msg := msgs[tc.idx]
		tester := renderMedia(t, msg, false)
		if n := countTextInTester(tester, "✓"); n != tc.want {
			t.Fatalf("kind=%v 勾数量 = %d, want %d: %v", msg.Kind, n, tc.want, tester.Texts())
		}
		if !tester.HasText(msg.TimeLabel) {
			t.Fatalf("kind=%v 缺少时间 %q: %v", msg.Kind, msg.TimeLabel, tester.Texts())
		}
	}
}

// TestMediaBubbleStrategy 气泡策略：封面无 caption / 圆形视频 / 贴纸无气泡；
// 封面有 caption、语音/音乐/文件有气泡（docs/034 §5.1）。
func TestMediaBubbleStrategy(t *testing.T) {
	cases := []struct {
		idx  int
		want bool
	}{
		{0, true},  // photo + caption
		{1, false}, // photo 无 caption
		{2, false}, // GIF 无 caption
		{3, true},  // video + caption
		{4, false}, // round video
		{5, true},  // voice
		{6, true},  // audio
		{7, true},  // file
		{8, false}, // sticker incoming
		{9, false}, // sticker outgoing
	}
	msgs := mediaSyntheticMsgs()
	for _, tc := range cases {
		tester := renderMedia(t, msgs[tc.idx], false)
		_, has := tester.Find("气泡")
		if has != tc.want {
			t.Fatalf("kind=%v 气泡存在 = %v, want %v", msgs[tc.idx].Kind, has, tc.want)
		}
	}
}

// TestMediaCaptionBelowCard caption 应渲染在媒体卡片下方。
func TestMediaCaptionBelowCard(t *testing.T) {
	for _, idx := range []int{0, 3, 7} {
		msg := mediaSyntheticMsgs()[idx]
		tester := renderMedia(t, msg, false)
		cardLabel := map[view.MessageKind]string{
			view.KindPhoto: "媒体卡片：图片",
			view.KindVideo: "媒体卡片：视频",
			view.KindFile:  "媒体卡片：文件",
		}[msg.Kind]
		card := findLabel(t, tester, cardLabel)
		cap := findLabel(t, tester, "媒体说明文字")
		if cap.Y < card.Y+card.H-1 {
			t.Fatalf("kind=%v caption 应在媒体块下方: card=%+v caption=%+v", msg.Kind, card, cap)
		}
	}
}

// TestMediaCoverTimeCapsuleInset 封面类时间胶囊在媒体右下，内缩 12/6。
func TestMediaCoverTimeCapsuleInset(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	for _, idx := range []int{0, 1, 2, 3} {
		msg := msgs[idx]
		tester := renderMedia(t, msg, false)
		label := map[view.MessageKind]string{
			view.KindPhoto: "媒体卡片：图片",
			view.KindGIF:   "媒体卡片：GIF",
			view.KindVideo: "媒体卡片：视频",
		}[msg.Kind]
		card := findLabel(t, tester, label)
		capsule := findLabel(t, tester, "媒体时间胶囊")
		if d := card.X + card.W - (capsule.X + capsule.W); d < 10.5 || d > 13.5 {
			t.Fatalf("kind=%v 胶囊右内缩 = %.1f, want ≈12: card=%+v capsule=%+v", msg.Kind, d, card, capsule)
		}
		if d := card.Y + card.H - (capsule.Y + capsule.H); d < 4.5 || d > 7.5 {
			t.Fatalf("kind=%v 胶囊下内缩 = %.1f, want ≈6: card=%+v capsule=%+v", msg.Kind, d, card, capsule)
		}
	}
}

// TestMediaCornerBadges GIF / 视频左上角标内缩 12/6。
func TestMediaCornerBadges(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	for _, tc := range []struct {
		idx         int
		card, badge string
	}{
		{2, "媒体卡片：GIF", "角标：GIF"},
		{3, "媒体卡片：视频", "角标：时长"},
	} {
		msg := msgs[tc.idx]
		tester := renderMedia(t, msg, false)
		card := findLabel(t, tester, tc.card)
		badge := findLabel(t, tester, tc.badge)
		if d := badge.X - card.X; d < 10.5 || d > 13.5 {
			t.Fatalf("kind=%v 角标左内缩 = %.1f, want ≈12", msg.Kind, d)
		}
		if d := badge.Y - card.Y; d < 4.5 || d > 7.5 {
			t.Fatalf("kind=%v 角标上内缩 = %.1f, want ≈6", msg.Kind, d)
		}
	}
}

// TestMediaRoundVideoGeometry 圆形视频：直径 160 的正圆，时间胶囊与时长
// 都完整落在圆内。
func TestMediaRoundVideoGeometry(t *testing.T) {
	msg := mediaSyntheticMsgs()[4]
	tester := renderMedia(t, msg, false)
	circle := findLabel(t, tester, "媒体卡片：视频消息")
	if circle.W != circle.H || circle.W < 159 || circle.W > 161 {
		t.Fatalf("圆形视频应为直径 160 的正圆: %+v", circle)
	}
	for _, label := range []string{"媒体时间胶囊", "角标：时长"} {
		r := findLabel(t, tester, label)
		if r.X < circle.X || r.Y < circle.Y || r.X+r.W > circle.X+circle.W || r.Y+r.H > circle.Y+circle.H {
			t.Fatalf("%s 应完整落在圆形卡片内: circle=%+v r=%+v", label, circle, r)
		}
	}
}

// TestMediaStickerGeometry 贴纸按宽高比、上限 224；incoming 时间胶囊在
// 贴纸右下外侧，outgoing 在右下内侧。
func TestMediaStickerGeometry(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	in := renderMedia(t, msgs[8], false)
	sticker := findLabel(t, in, "媒体卡片：贴纸")
	if sticker.W != 200 || sticker.H != 200 {
		t.Fatalf("200×200 贴纸应显示 200×200: %+v", sticker)
	}
	capsule := findLabel(t, in, "媒体时间胶囊")
	if capsule.X < sticker.X+sticker.W-0.5 {
		t.Fatalf("incoming 贴纸时间应在右下外侧: sticker=%+v capsule=%+v", sticker, capsule)
	}
	if d := sticker.Y + sticker.H - (capsule.Y + capsule.H); d < -1 || d > 1 {
		t.Fatalf("incoming 贴纸时间应与贴纸底边对齐: d=%.1f", d)
	}

	out := renderMedia(t, msgs[9], false)
	sticker = findLabel(t, out, "媒体卡片：贴纸")
	capsule = findLabel(t, out, "媒体时间胶囊")
	if capsule.X+capsule.W > sticker.X+sticker.W+0.5 || capsule.Y+capsule.H > sticker.Y+sticker.H+0.5 {
		t.Fatalf("outgoing 贴纸时间应在贴纸右下内侧: sticker=%+v capsule=%+v", sticker, capsule)
	}
}

// TestMediaStickerSize 贴纸等比缩放上限 224，未知回退 160×160。
func TestMediaStickerSize(t *testing.T) {
	cases := []struct {
		m            view.MessageMedia
		wantW, wantH float32
	}{
		{view.MessageMedia{}, 160, 160},
		{view.MessageMedia{Width: 200, Height: 200}, 200, 200},
		{view.MessageMedia{Width: 400, Height: 200}, 224, 112},
		{view.MessageMedia{Width: 100, Height: 300}, 74.6667, 224},
	}
	for _, tc := range cases {
		w, h := mediaStickerSize(&tc.m)
		if absf(w-tc.wantW) > 0.01 || absf(h-tc.wantH) > 0.01 {
			t.Fatalf("mediaStickerSize(%+v) = %.3f×%.3f, want %.3f×%.3f", tc.m, w, h, tc.wantW, tc.wantH)
		}
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestMediaCoverSize 封面宽度按类型上限与宽高比收敛。
func TestMediaCoverSize(t *testing.T) {
	if w, _ := mediaCoverSize(&view.MessageMedia{Width: 320, Height: 240}, mediaMaxWidth, 100); w != 430 {
		t.Fatalf("photo 宽度上限应为 430，实测 %v", w)
	}
	if w, _ := mediaCoverSize(&view.MessageMedia{Width: 640, Height: 360}, mediaGifMaxWidth, 100); w != 320 {
		t.Fatalf("video 宽度上限应为 320，实测 %v", w)
	}
	if w, _ := mediaCoverSize(&view.MessageMedia{Width: 100, Height: 1000}, mediaMaxWidth, 100); w != 100 {
		t.Fatalf("超高图应回落到最小宽 100，实测 %v", w)
	}
	if w, _ := mediaCoverSize(nil, mediaMaxWidth, 100); w != 430 {
		t.Fatalf("宽高未知应取 430（4:3），实测 %v", w)
	}
}

// TestMediaBarWidth 语音 / 音乐 / 文件气泡总宽最小 268 DIP。
func TestMediaBarWidth(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	for _, idx := range []int{5, 6, 7} {
		tester := renderMedia(t, msgs[idx], false)
		bubble := findLabel(t, tester, "气泡")
		if bubble.W < 266 || bubble.W > 270 {
			t.Fatalf("kind=%v 气泡宽 = %.1f, want ≈268", msgs[idx].Kind, bubble.W)
		}
	}
}

// TestMediaCoverBubbleWidth 有 caption 的封面气泡宽度 = 媒体上限。
func TestMediaCoverBubbleWidth(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	cases := []struct {
		idx  int
		want float32
	}{
		{0, 430}, // photo
		{3, 320}, // video
	}
	for _, tc := range cases {
		tester := renderMedia(t, msgs[tc.idx], false)
		bubble := findLabel(t, tester, "气泡")
		if absf(bubble.W-tc.want) > 2 {
			t.Fatalf("kind=%v 气泡宽 = %.1f, want %.0f", msgs[tc.idx].Kind, bubble.W, tc.want)
		}
	}
}

// TestMediaVoiceWaveform 波形应有 12 根竖条（宽 2、间距 1），总宽 ≈35。
func TestMediaVoiceWaveform(t *testing.T) {
	msg := mediaSyntheticMsgs()[5]
	tester := renderMedia(t, msg, false)
	wave := findLabel(t, tester, "媒体波形")
	if absf(wave.W-35) > 1 {
		t.Fatalf("波形总宽 = %.1f, want ≈35（12×2 + 11×1）", wave.W)
	}
	img := tester.Image()
	zone := ui.Rect{X: wave.X - 1, Y: wave.Y - 1, W: wave.W + 2, H: wave.H + 2}
	// 波形在 outgoing 气泡上用白色系；统计有非气泡底色的列段数。
	_, n := scanPixels(img, zone, 2, func(r, g, b uint8) bool {
		return r > 150 && g > 150 && b > 150
	})
	if n == 0 {
		t.Fatalf("扫不到波形像素: %+v", wave)
	}
	cols := map[int]bool{}
	x0, y0 := int(zone.X*2), int(zone.Y*2)
	x1, y1 := int((zone.X+zone.W)*2), int((zone.Y+zone.H)*2)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 150 && c.G > 150 && c.B > 150 {
				cols[x] = true
			}
		}
	}
	segments, prev := 0, -10
	for x := x0; x < x1; x++ {
		if cols[x] && x-prev > 1 {
			segments++
		}
		if cols[x] {
			prev = x
		}
	}
	if segments != 12 {
		t.Fatalf("波形竖条数 = %d, want 12", segments)
	}
}

// TestMediaMusicAndFileElements 音乐有封面、文件有类型图标；音乐标题回退链正确。
func TestMediaMusicAndFileElements(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	audio := renderMedia(t, msgs[6], false)
	findLabel(t, audio, "音乐封面")
	if !audio.HasText("歌曲标题") {
		t.Fatalf("音乐标题应取 Title: %v", audio.Texts())
	}
	file := renderMedia(t, msgs[7], false)
	findLabel(t, file, "文件图标")

	fallback := view.MessageRow{ID: 11, ChatID: 1, Kind: view.KindAudio, TimeLabel: "13:12",
		Media: &view.MessageMedia{FileName: "voice-note.ogg"}}
	tester := renderMedia(t, fallback, false)
	if !tester.HasText("voice-note.ogg") {
		t.Fatalf("音乐标题无 Title 时应回退 FileName: %v", tester.Texts())
	}
}

// TestMediaFileIconMapping 文件图标按扩展名映射到不同底色与标签。
func TestMediaFileIconMapping(t *testing.T) {
	cases := map[string]string{
		"a.pdf": "PDF", "a.docx": "DOC", "a.xlsx": "XLS", "a.pptx": "PPT",
		"a.zip": "ZIP", "a.jpg": "IMG", "a.mp3": "AUD", "a.mp4": "VID",
		"a.go": "SRC", "a.md": "TXT", "a.unknown": "FILE",
	}
	for name, want := range cases {
		if _, got := mediaFileIconSpec(name); got != want {
			t.Fatalf("mediaFileIconSpec(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestMediaLabelsAccessible 每个媒体控件都有非空无障碍名称，且关键 label
// 可被 AccessAll / Find 抓到（AC-P1-6）。
func TestMediaLabelsAccessible(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	required := map[int][]string{
		0: {"消息条目：#1", "气泡", "媒体卡片：图片", "媒体封面", "媒体时间胶囊", "媒体说明文字"},
		2: {"媒体卡片：GIF", "角标：GIF", "播放图标", "媒体时间胶囊", "状态勾"},
		3: {"媒体卡片：视频", "角标：时长", "播放图标", "媒体说明文字"},
		4: {"媒体卡片：视频消息", "静音图标", "角标：时长", "媒体时间胶囊", "状态勾"},
		5: {"媒体卡片：语音", "媒体波形", "播放图标", "消息时间", "状态勾"},
		6: {"媒体卡片：音乐", "音乐封面", "消息时间"},
		7: {"媒体卡片：文件", "文件图标", "媒体说明文字", "消息时间"},
		9: {"媒体卡片：贴纸", "媒体时间胶囊", "状态勾"},
	}
	for idx, labels := range required {
		tester := renderMedia(t, msgs[idx], false)
		for _, label := range labels {
			findLabel(t, tester, label)
		}
		for _, a := range tester.AccessAll() {
			if (a.Role == ui.RoleImage || a.Role == ui.RoleButton) && a.Name == "" {
				t.Fatalf("kind=%v 有无名 %v 控件: %+v", msgs[idx].Kind, a.Role, a.Bounds)
			}
		}
	}
}

// TestMediaTextKindUnchanged 纯文本消息仍走原气泡路径：正文出现、外置时间
// 与状态勾规则不变，不出现媒体控件 label。
func TestMediaTextKindUnchanged(t *testing.T) {
	msg := view.MessageRow{ID: 1, ChatID: 1, Text: "纯文本消息", TimeLabel: "13:00",
		Outgoing: true, Status: view.MessageRead}
	tester := renderMedia(t, msg, false)
	if !tester.HasText("纯文本消息") || !tester.HasText("13:00") {
		t.Fatalf("纯文本消息渲染异常: %v", tester.Texts())
	}
	if n := countTextInTester(tester, "✓"); n != 2 {
		t.Fatalf("纯文本 outgoing 已读应有两个勾，实际 %d", n)
	}
	for _, label := range []string{"媒体卡片：图片", "媒体卡片：视频", "媒体时间胶囊", "媒体波形"} {
		if _, ok := tester.Find(label); ok {
			t.Fatalf("纯文本消息不应出现媒体控件 %q", label)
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
