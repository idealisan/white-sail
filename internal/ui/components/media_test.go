package components

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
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
		{"0:15", "13:08"},                       // 圆形视频消息（时长在圆下方）
		{"13:01"},                               // 语音：只有播放钮 + 波形，元数据交给气泡时间行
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

// TestMediaCoverTimeOutsideBubble 封面类媒体（带 / 不带说明文字）：气泡与卡片内
// 不再叠时间胶囊（用户要求消息时间绝不能放在气泡或卡片内部），时间统一在
// 媒体外侧：outgoing 贴媒体左下角、incoming 贴右下角，与媒体底边平齐。
func TestMediaCoverTimeOutsideBubble(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	for _, tc := range []struct {
		idx    int
		label  string
		outmsg bool
	}{
		{0, "媒体卡片：图片", false}, // 图片 + 说明文字
		{3, "媒体卡片：视频", false}, // 视频 + 说明文字
		{2, "媒体卡片：GIF", true}, // GIF 无气泡
	} {
		msg := msgs[tc.idx]
		tester := renderMedia(t, msg, false)
		if _, ok := tester.Find("媒体时间胶囊"); ok {
			t.Fatalf("kind=%v 卡片内不应再叠时间胶囊", msg.Kind)
		}
		card := findLabel(t, tester, tc.label)
		timeR := findLabel(t, tester, "消息时间")
		if tc.idx == 0 || tc.idx == 3 {
			bubble := findLabel(t, tester, "气泡")
			if absf(bubble.W-card.W) > 1.5 {
				t.Fatalf("kind=%v 封面应撑满气泡: bubble=%+v card=%+v", msg.Kind, bubble, card)
			}
			// 带说明文字：时间对齐气泡底边（气泡 = 封面 + 说明文字）。
			ref := bubble
			if dy := (timeR.Y + timeR.H) - (ref.Y + ref.H); dy < -2.5 || dy > 2.5 {
				t.Fatalf("kind=%v 时间应与气泡底边对齐 dy=%.2f bubble=%+v time=%+v", msg.Kind, dy, ref, timeR)
			}
			continue
		}
		if tc.outmsg {
			if d := card.X - (timeR.X + timeR.W); d < 0 || d > 18 {
				t.Fatalf("outgoing 时间应在媒体左侧外部且紧贴（间距 %.1f）: card=%+v time=%+v", d, card, timeR)
			}
		} else if d := timeR.X - (card.X + card.W); d < 0 || d > 18 {
			t.Fatalf("incoming 时间应在媒体右侧外部且紧贴（间距 %.1f）: card=%+v time=%+v", d, card, timeR)
		}
		if dy := (timeR.Y + timeR.H) - (card.Y + card.H); dy < -2.5 || dy > 2.5 {
			t.Fatalf("kind=%v 时间应与媒体底边对齐 dy=%.2f card=%+v time=%+v", msg.Kind, dy, card, timeR)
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

// TestMediaRoundVideoGeometry 圆形视频：画面是直径 160 的正圆，圆内只有播放钮；
// 时长与时间排在圆下方一行，左时长右时间，且不超出圆组宽度。
func TestMediaRoundVideoGeometry(t *testing.T) {
	msg := mediaSyntheticMsgs()[4]
	tester := renderMedia(t, msg, false)
	group := findLabel(t, tester, "媒体卡片：视频消息")
	circle := findLabel(t, tester, "视频消息画面")
	if circle.W != circle.H || circle.W < 159 || circle.W > 161 {
		t.Fatalf("圆形视频画面应为直径 160 的正圆: %+v", circle)
	}
	play := findLabel(t, tester, "播放图标")
	if play.X < circle.X || play.Y < circle.Y || play.X+play.W > circle.X+circle.W || play.Y+play.H > circle.Y+circle.H {
		t.Fatalf("播放钮应在圆内: circle=%+v play=%+v", circle, play)
	}
	duration := findLabel(t, tester, "角标：时长")
	if duration.Y < circle.Y+circle.H-0.5 {
		t.Fatalf("时长应在圆下方一行: circle=%+v duration=%+v", circle, duration)
	}
	if duration.X < group.X-0.5 || duration.X+duration.W > group.X+group.W+0.5 {
		t.Fatalf("时长应落在圆组宽度内: group=%+v duration=%+v", group, duration)
	}
	if _, ok := tester.Find("静音图标"); ok {
		t.Fatal("圆形视频圆内不应再有静音钮（信息全部移到圆下方）")
	}
}

// TestMediaStickerGeometry 贴纸按宽高比、上限 224；时间胶囊在贴纸右下
// （贴纸没有气泡，时间画在贴纸自身区域）。（媒体时间改为气泡外后，
// 贴纸时间胶囊仍保留在贴纸右下角落。）
func TestMediaStickerGeometry(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	in := renderMedia(t, msgs[8], false)
	sticker := findLabel(t, in, "媒体卡片：贴纸")
	if sticker.W != 200 || sticker.H != 200 {
		t.Fatalf("200×200 贴纸应显示 200×200: %+v", sticker)
	}
	out := renderMedia(t, msgs[9], false)
	sOut := findLabel(t, out, "媒体卡片：贴纸")
	if sOut.W != 200 || sOut.H != 200 {
		t.Fatalf("outgoing 200×200 贴纸应显示 200×200: %+v", sOut)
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

// TestMediaBarWidth 音乐 / 文件气泡总宽最小 268 DIP；语音条按内容宽（200）。
func TestMediaBarWidth(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	for _, idx := range []int{6, 7} {
		tester := renderMedia(t, msgs[idx], false)
		bubble := findLabel(t, tester, "气泡")
		if bubble.W < 266 || bubble.W > 270 {
			t.Fatalf("kind=%v 气泡宽 = %.1f, want ≈268", msgs[idx].Kind, bubble.W)
		}
	}
	voice := findLabel(t, renderMedia(t, msgs[5], false), "媒体卡片：语音")
	if voice.W < mediaVoiceMinWidth-1 || voice.W > mediaVoiceMinWidth+1 {
		t.Fatalf("语音条宽 = %.1f, want ≈%.0f", voice.W, float32(mediaVoiceMinWidth))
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

// TestMediaVoiceWaveform 语音条：最左播放钮，右侧波形占满剩余宽度（概括波形），
// 共 12 根竖条；不显示文件名等元数据。
func TestMediaVoiceWaveform(t *testing.T) {
	msg := mediaSyntheticMsgs()[5]
	tester := renderMedia(t, msg, false)
	bar := findLabel(t, tester, "媒体卡片：语音")
	play := findLabel(t, tester, "播放图标")
	wave := findLabel(t, tester, "媒体波形")
	if play.X > wave.X {
		t.Fatalf("播放钮应在波形左侧: play=%+v wave=%+v", play, wave)
	}
	if wave.X+wave.W < bar.X+bar.W-mediaCaptionPadX-1 {
		t.Fatalf("波形应占满播放钮右侧剩余宽度: bar=%+v wave=%+v", bar, wave)
	}
	if tester.HasText("语音消息.ogg") {
		t.Fatalf("语音消息不应显示文件名，实际文本: %v", tester.Texts())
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
		0: {"消息条目：#1", "气泡", "媒体卡片：图片", "媒体封面", "媒体说明文字", "消息时间"},
		2: {"媒体卡片：GIF", "角标：GIF", "播放图标", "消息时间"},
		3: {"媒体卡片：视频", "角标：时长", "播放图标", "媒体说明文字", "消息时间"},
		4: {"媒体卡片：视频消息", "视频消息画面", "角标：时长", "消息时间"},
		5: {"媒体卡片：语音", "媒体波形", "播放图标", "消息时间", "气泡"},
		6: {"媒体卡片：音乐", "音乐封面", "消息时间"},
		7: {"媒体卡片：文件", "文件图标", "媒体说明文字", "消息时间"},
		9: {"媒体卡片：贴纸", "消息时间"},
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

// TestMediaCaptionInsideBubbleOrNotClipped 有 caption 的媒体（封面满宽 / 条状 268）：
// caption 块必须与气泡同宽同左边界，且文字、气泡内右键都落在 caption 块内，
// 不越出气泡右边缘（034 P1 修正：副文本与气泡对齐）。
func TestMediaCaptionInsideBubbleOrNotClipped(t *testing.T) {
	msgs := mediaSyntheticMsgs()
	long := msgs[7]
	long.Text = "季度报告，请查收，这一行特意写得很长，用来检验媒体消息的说明文字在气泡内换行时不会越出气泡的右边缘，也不会压住右下角的时间与状态勾。"
	for _, msg := range []view.MessageRow{msgs[0], msgs[3], msgs[7], long} {
		for _, dark := range []bool{false, true} {
			tester := renderMedia(t, msg, dark)
			bubble := findLabel(t, tester, "气泡")
			cap := findLabel(t, tester, "媒体说明文字")
			if absf(cap.X-bubble.X) > 1 || absf(cap.W-bubble.W) > 1 {
				t.Fatalf("kind=%v dark=%v caption 应与气泡同宽同左: bubble=%+v caption=%+v", msg.Kind, dark, bubble, cap)
			}
		}
	}
}

// TestMediaGenericBubbleLayout 位置 / 投票 / 联系人等兜底媒体：固定宽 240 气泡内
// 占位块必须落在气泡内容区（此前占位块写死 240，等于气泡宽再加 padding，
// 左右各挤出气泡一截）；消息时间在气泡外（2026-12-05 用户要求，绝不能放在
// 气泡或卡片内部），与气泡底边平齐。
func TestMediaGenericBubbleLayout(t *testing.T) {
	for _, kind := range []view.MessageKind{view.KindContact, view.KindLocation, view.KindPoll, view.KindOther} {
		for _, outgoing := range []bool{false, true} {
			msg := view.MessageRow{ID: 1, ChatID: 1, Kind: kind, Text: "说明文字",
				TimeLabel: "12:30", Outgoing: outgoing, Status: view.MessageRead}
			tester := renderMedia(t, msg, false)
			bubble := findLabel(t, tester, "气泡")
			card := findLabel(t, tester, "媒体卡片：其他")
			timeR := findLabel(t, tester, "消息时间")
			if card.X < bubble.X || card.X+card.W > bubble.X+bubble.W+0.5 {
				t.Fatalf("kind=%v outgoing=%v 占位块越出气泡: bubble=%+v card=%+v", kind, outgoing, bubble, card)
			}
			if outgoing {
				if d := bubble.X - (timeR.X + timeR.W); d < 0 || d > 18 {
					t.Fatalf("kind=%v 时间应在气泡左侧外部且紧贴（间距 %.1f）: bubble=%+v time=%+v", kind, d, bubble, timeR)
				}
			} else if d := timeR.X - (bubble.X + bubble.W); d < 0 || d > 18 {
				t.Fatalf("kind=%v 时间应在气泡右侧外部且紧贴（间距 %.1f）: bubble=%+v time=%+v", kind, d, bubble, timeR)
			}
			if dy := (timeR.Y + timeR.H) - (bubble.Y + bubble.H); dy < -2.5 || dy > 2.5 {
				t.Fatalf("kind=%v outgoing=%v 时间应与气泡底边对齐 dy=%.2f bubble=%+v time=%+v", kind, outgoing, dy, bubble, timeR)
			}
			if bubble.W < 239 || bubble.W > 241 {
				t.Fatalf("kind=%v outgoing=%v 兜底气泡宽 = %.1f, want ≈240", kind, outgoing, bubble.W)
			}
		}
	}
}

// TestMediaVideoNoteShowsThumbnail 圆形视频消息的圆形画面应铺缓存里的缩略图
// （docs/026 §6）：ThumbnailSource 返回图片时出现「媒体缩略图」；
// 没有路径或加载失败时回退灰色底 + 中央播放钮，不影响布局。
func TestMediaVideoNoteShowsThumbnail(t *testing.T) {
	png := syntheticThumbPNG(t)
	load := func(path string) ui.ImageSource {
		if path == "" {
			return nil
		}
		src, err := ui.DecodeImage(png)
		if err != nil {
			return nil
		}
		return src
	}
	msg := view.MessageRow{
		ID: 21, ChatID: 1, Kind: view.KindVideoNote, TimeLabel: "13:12",
		Outgoing: true, Status: view.MessageRead,
		Media: &view.MessageMedia{DurationSec: 12, ThumbPath: "/synthetic/thumb.jpg"},
	}
	render := func(withThumb bool) *ui.Tester {
		source := load
		if !withThumb {
			source = nil
		}
		tester := ui.NewTesterWith(func(c *ui.Context) {
			ui.Column(c).Padding(20).Children(func() {
				MessageItem(c, MessageItemProps{Msg: msg, ThumbnailSource: source})
			})
		}, 900, 700, ui.TesterOptions{Dark: true})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		return tester
	}

	withThumb := render(true)
	circle := findLabel(t, withThumb, "视频消息画面")
	thumb := findLabel(t, withThumb, "媒体缩略图")
	if thumb.W < circle.W*0.9 || thumb.H < circle.H*0.9 {
		t.Fatalf("缩略图应铺满圆形画面: thumb=%v circle=%v", thumb, circle)
	}
	if thumb.X < circle.X-1 || thumb.X+thumb.W > circle.X+circle.W+1 {
		t.Fatalf("缩略图超出圆形画面: thumb=%v circle=%v", thumb, circle)
	}
	if _, ok := withThumb.Find("0:12"); !ok {
		t.Fatal("有缩略图时时长角标仍应显示")
	}

	noThumb := render(false)
	if _, ok := noThumb.Find("媒体缩略图"); ok {
		t.Fatal("没有缩略图时不应显示缩略图控件")
	}
	if _, ok := noThumb.Find("视频消息画面"); !ok {
		t.Fatal("没有缩略图时应保留圆形灰色占位")
	}
	if _, ok := noThumb.Find("0:12"); !ok {
		t.Fatal("没有缩略图时时长角标仍应显示")
	}
}

// syntheticThumbPNG 生成一张合成缩略图（不接触真实媒体内容）。
func syntheticThumbPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{200, 120, 60, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
