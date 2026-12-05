package components

// media_shot_test.go 产出 034 P1 四级分层截图中的 L1–L3：
// L1 卡片级（单个媒体组件）、L2 气泡级（Bubble 嵌入媒体）、L3 message block 级
// （MessageItem 整条）。L4 整窗级由 internal/ui/gui_shot_test.go 负责。
//
// 运行方式：
//
//	WS_SHOT_OUT=TMP/uigen/p1 go test ./internal/ui/components -run TestMediaShots -count=1
//
// 未设置 WS_SHOT_OUT 时 skip。所有素材均为合成数据，不接触真实会话。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// mediaShotCase 是一张截图的描述。
type mediaShotCase struct {
	name string // 文件名（不含 .png）
	view func(c *ui.Context)
	w, h int
	dark bool
}

// writeMediaShots 逐张渲染并写入 dir；任何一步失败立即 t.Fatal。
func writeMediaShots(t *testing.T, dir string, cases []mediaShotCase) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		tester := ui.NewTesterWith(c.view, c.w, c.h, ui.TesterOptions{Dark: c.dark})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		path := filepath.Join(dir, c.name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := png.Encode(f, tester.Image()); err != nil {
			f.Close()
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("wrote %s", path)
	}
}

// mediaShotMedia 返回某类媒体的合成元数据（L1 / L2 共用）。
func mediaShotMedia(kind view.MessageKind, thumb string) *view.MessageMedia {
	switch kind {
	case view.KindPhoto:
		return &view.MessageMedia{Width: 320, Height: 240, ThumbHint: "320×240"}
	case view.KindGIF:
		return &view.MessageMedia{Width: 320, Height: 180, DurationSec: 15, ThumbHint: "320×180"}
	case view.KindVideo:
		return &view.MessageMedia{Width: 640, Height: 360, DurationSec: 95, ThumbHint: "640×360"}
	case view.KindVideoNote:
		return &view.MessageMedia{DurationSec: 15, ThumbPath: thumb}
	case view.KindVoice:
		return &view.MessageMedia{FileName: "合成语音.ogg", DurationSec: 42, SizeBytes: 83412}
	case view.KindAudio:
		return &view.MessageMedia{FileName: "song.mp3", Title: "合成歌曲", DurationSec: 204, SizeBytes: 8493465}
	case view.KindFile:
		return &view.MessageMedia{FileName: "合成报告.pdf", SizeBytes: 1258291}
	case view.KindSticker:
		return &view.MessageMedia{Width: 200, Height: 200}
	}
	return nil
}

// mediaShotCard 渲染单个媒体组件本体（L1），不套气泡。
func mediaShotCard(c *ui.Context, kind view.MessageKind, outgoing bool, caption, thumb string) {
	p := MediaProps{
		Kind: kind, Media: mediaShotMedia(kind, thumb), Caption: caption,
		TimeLabel: "12:30", Outgoing: outgoing, Status: view.MessageRead,
		CaptionColor: c.Theme().Text, ThumbnailSource: mediaShotSource,
	}
	radius := mediaRadius(caption)
	switch kind {
	case view.KindPhoto:
		mediaPhotoCard(c, p, radius)
	case view.KindGIF:
		mediaGIFCard(c, p, radius)
	case view.KindVideo:
		mediaVideoCard(c, p, radius)
	case view.KindVideoNote:
		mediaVideoNoteCard(c, p)
	case view.KindVoice:
		mediaVoiceBar(c, p)
	case view.KindAudio:
		mediaAudioBar(c, p)
	case view.KindFile:
		mediaFileRow(c, p)
	case view.KindSticker:
		MediaSticker(c, p)
	}
	if kind != view.KindVoice && kind != view.KindAudio && kind != view.KindFile {
		mediaCaption(c, p)
	}
}

// TestMediaShots 生成 L1 卡片 / L2 气泡 / L3 message block 三级截图。
func TestMediaShots(t *testing.T) {
	out := os.Getenv("WS_SHOT_OUT")
	if out == "" {
		t.Skip("WS_SHOT_OUT 未设置")
	}
	thumb := mediaShotThumb(t)

	kinds := []struct {
		kind view.MessageKind
		name string
	}{
		{view.KindPhoto, "photo"},
		{view.KindGIF, "gif"},
		{view.KindVideo, "video"},
		{view.KindVideoNote, "video-note"},
		{view.KindVoice, "voice"},
		{view.KindAudio, "audio"},
		{view.KindFile, "file"},
		{view.KindSticker, "sticker"},
	}

	// L1：卡片级，八类 × incoming/outgoing × 浅/深色。
	var l1 []mediaShotCase
	for _, k := range kinds {
		for _, outgoing := range []bool{false, true} {
			for _, dark := range []bool{false, true} {
				kind, outgoing, dark := k.kind, outgoing, dark
				// 条状卡在 outgoing 时文字 / 波形用 AccentText，为看清本体，
				// 卡片级截图铺上气泡同色的 Accent 背景。
				bg := themeOf(dark).Background
				if outgoing && isBarKind(kind) {
					bg = themeOf(dark).Accent
				}
				l1 = append(l1, mediaShotCase{
					name: "l1-card-" + k.name + "-" + directionName(outgoing) + "-" + themeName(dark),
					view: func(c *ui.Context) {
						ui.Column(c).Fill().Background(bg).AlignItems(ui.Start).Padding(20).Children(func() {
							mediaShotCard(c, kind, outgoing, "", thumb)
						})
					},
					w: 560, h: 420, dark: dark,
				})
			}
		}
	}
	writeMediaShots(t, filepath.Join(out, "l1-card"), l1)

	// L2：气泡级，封面有/无 caption、条状卡、贴纸；incoming/outgoing × 浅/深色。
	type bubbleCase struct {
		kind    view.MessageKind
		name    string
		caption string
	}
	bubbleCases := []bubbleCase{
		{view.KindPhoto, "photo", ""},
		{view.KindPhoto, "photo", "周末爬山照片"},
		{view.KindGIF, "gif", ""},
		{view.KindVideo, "video", "徒步路线视频"},
		{view.KindVideoNote, "video-note", ""},
		{view.KindVoice, "voice", ""},
		{view.KindAudio, "audio", ""},
		{view.KindFile, "file", "季度报告"},
		{view.KindSticker, "sticker", ""},
	}
	var l2 []mediaShotCase
	for _, bc := range bubbleCases {
		for _, outgoing := range []bool{false, true} {
			for _, dark := range []bool{false, true} {
				bc, outgoing, dark := bc, outgoing, dark
				suffix := ""
				if bc.caption != "" {
					suffix = "-caption"
				}
				l2 = append(l2, mediaShotCase{
					name: "l2-bubble-" + bc.name + suffix + "-" + directionName(outgoing) + "-" + themeName(dark),
					view: leafView(dark, func(c *ui.Context) {
						ui.Column(c).Padding(20).AlignItems(ui.Start).Children(func() {
							mediaShotBubble(c, bc.kind, bc.caption, outgoing, thumb)
						})
					}),
					w: 760, h: 620, dark: dark,
				})
			}
		}
	}
	writeMediaShots(t, filepath.Join(out, "l2-bubble"), l2)

	// L3：message block 级，八类 × incoming/outgoing（含贴纸两侧）× 浅/深色。
	msgs := mediaSyntheticMsgs()
	var l3 []mediaShotCase
	for _, msg := range msgs {
		for _, dark := range []bool{false, true} {
			msg, dark := msg, dark
			kindName := map[view.MessageKind]string{
				view.KindPhoto: "photo", view.KindGIF: "gif", view.KindVideo: "video",
				view.KindVideoNote: "video-note", view.KindVoice: "voice",
				view.KindAudio: "audio", view.KindFile: "file", view.KindSticker: "sticker",
			}[msg.Kind]
			name := "l3-item-" + kindName + "-" + directionName(msg.Outgoing) + "-" + themeName(dark)
			if msg.Kind == view.KindPhoto && !msg.Outgoing {
				name += "-caption"
			}
			l3 = append(l3, mediaShotCase{
				name: name,
				view: leafView(dark, func(c *ui.Context) {
					ui.Column(c).Padding(20).Children(func() {
						MessageItem(c, MessageItemProps{Msg: msg, ThumbnailSource: mediaShotSource})
					})
				}),
				w: 900, h: 700, dark: dark,
			})
		}
	}
	writeMediaShots(t, filepath.Join(out, "l3-item"), l3)
}

// mediaShotBubble 按 MessageItem 的同一分发规则渲染媒体气泡（L2）。
func mediaShotBubble(c *ui.Context, kind view.MessageKind, caption string, outgoing bool, thumb string) {
	p := MediaProps{
		Kind: kind, Media: mediaShotMedia(kind, thumb), Caption: caption,
		TimeLabel: "12:30", Outgoing: outgoing, Status: view.MessageRead,
		ThumbnailSource: mediaShotSource,
	}
	switch {
	case kind == view.KindSticker:
		p.CaptionColor = c.Theme().Text
		if outgoing {
			MediaSticker(c, p)
		} else {
			ui.Row(c).AlignItems(ui.End).Gap(6).Children(func() {
				MediaSticker(c, p)
				mediaTimeCapsule(c, mediaTimeCapsuleProps{
					TimeLabel: p.TimeLabel, Outgoing: false, Dark: c.Theme().Dark, Inside: false,
				})
			})
		}
		if caption != "" {
			mediaCaption(c, p)
		}
	case kind == view.KindVideoNote:
		p.CaptionColor = c.Theme().Text
		MediaBlock(c, p)
	case isCoverKind(kind) && caption == "":
		p.CaptionColor = c.Theme().Text
		MediaBlock(c, p)
	case isCoverKind(kind):
		p.CaptionColor = captionOnBubble(c, outgoing)
		p.ShrinkToCover = true
		Bubble(c, BubbleProps{
			Outgoing: outgoing, Status: view.MessageRead,
			Radius: mediaRadiusLarge, Flush: true, HideTicks: true,
			FixedWidth: mediaCoverBubbleWidth(kind, p.Media), ShrinkToCover: true,
			Content: func(c *ui.Context) { MediaBlock(c, p) },
		})
	case isBarKind(kind):
		p.CaptionColor = captionOnBubble(c, outgoing)
		Bubble(c, BubbleProps{
			Outgoing: outgoing, Status: view.MessageRead,
			Radius: mediaRadiusLarge, Flush: true, MediaTicks: true,
			Content: func(c *ui.Context) { MediaBlock(c, p) },
		})
	}
}

func directionName(outgoing bool) string {
	if outgoing {
		return "outgoing"
	}
	return "incoming"
}

func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// waveformHeights 把真实采样归一化到 5–16 DIP，且峰值高的桶更高。
func TestWaveformHeights(t *testing.T) {
	samples := []byte{0, 31, 10, 20}
	got := waveformHeights(samples, 4)
	if len(got) != 4 {
		t.Fatalf("桶数 = %d", len(got))
	}
	for i, h := range got {
		if h < 5 || h > 16 {
			t.Errorf("第 %d 桶高度 %.1f 超出 5–16", i, h)
		}
	}
	if !(got[0] < got[1] && got[1] > got[3] && got[3] > got[0]) {
		t.Errorf("高度未反映采样峰值: %v", got)
	}
	// 空输入由调用方回退合成波形，这里只保证不 panic。
	if _, ok := any(waveformHeights([]byte{}, 0)).([]float32); !ok {
		t.Fatal("空输入应返回切片")
	}
}

// mediaShotThumb 返回截图用的合成缩略图路径：每次运行重新生成一张纯色 PNG，
// 让圆形视频消息等媒体在截图里显示封面而不是灰色占位（不读真实媒体）。
func mediaShotThumb(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("WS_SHOT_OUT")
	if dir == "" {
		return ""
	}
	path := filepath.Join(dir, "synthetic-thumb.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{uint8(40 + x*3), uint8(120 + y*2), 180, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// mediaShotSource 是截图用的缩略图加载器（与 ui.thumbnailSource 同职责）。
func mediaShotSource(path string) ui.ImageSource {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	return src
}
