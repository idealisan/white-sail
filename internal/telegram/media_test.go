package telegram

import (
	"math"
	"testing"

	"github.com/gotd/td/tg"
)

// 以下用例全部使用合成的 tg 对象，不涉及任何真实会话数据。
// 归类 / 尺寸函数已随 D1 下沉到本包；Label / Summary 走充血 domain.Message。

func aspectRatioOf(media tg.MessageMediaClass) float32 {
	w, h := mediaDimensions(media)
	if w <= 0 || h <= 0 {
		return 0
	}
	return float32(w) / float32(h)
}

func tgMessageWithMedia(media tg.MessageMediaClass) *tg.Message {
	return &tg.Message{
		ID:      101,
		PeerID:  &tg.PeerUser{UserID: 7},
		FromID:  &tg.PeerUser{UserID: 8},
		Message: "caption 文本",
		Date:    1700000000,
		Media:   media,
	}
}

func TestDomainKindPlainText(t *testing.T) {
	for _, media := range []tg.MessageMediaClass{nil, &tg.MessageMediaEmpty{}} {
		if got := mediaKind(media); got != "text" {
			t.Fatalf("无媒体应为 text: %T -> %q", media, got)
		}
		msg := tgMessageWithMedia(media)
		if got := messageFromTG(msg).Label(); got != "" {
			t.Fatalf("纯文本 Label 应为空: %q", got)
		}
		if got := messageFromTG(msg).Summary(); got != "caption 文本" {
			t.Fatalf("Summary 应为消息正文: %q", got)
		}
	}
}

func TestDomainLabelPhoto(t *testing.T) {
	media := &tg.MessageMediaPhoto{
		Photo: &tg.Photo{
			ID: 1,
			Sizes: []tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "s", W: 90, H: 90},
				&tg.PhotoSize{Type: "m", W: 320, H: 240},
				&tg.PhotoSizeProgressive{Type: "x", W: 1280, H: 720},
				&tg.PhotoStrippedSize{Type: "i", Bytes: []byte{1, 2, 3}},
			},
		},
	}
	if got := mediaKind(media); got != "photo" {
		t.Fatalf("kind=%q, want photo", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[图片]" {
		t.Fatalf("Label=%q, want [图片]", got)
	}
	if got := mediaThumbHint(media); got != "1280×720" {
		t.Fatalf("应选面积最大的尺寸: %q", got)
	}
	if got := aspectRatioOf(media); math.Abs(float64(got)-1280.0/720.0) > 0.001 {
		t.Fatalf("AspectRatio=%v", got)
	}
	// 有 caption 时 Summary 走正文。
	if got := messageFromTG(tgMessageWithMedia(media)).Summary(); got != "caption 文本" {
		t.Fatalf("有正文时 Summary 应为正文: %q", got)
	}
	// 无正文时 Summary 回退到媒体标签。
	msg := tgMessageWithMedia(media)
	msg.Message = ""
	if got := messageFromTG(msg).Summary(); got != "[图片]" {
		t.Fatalf("纯媒体 Summary 应为媒体标签: %q", got)
	}
}

func TestDomainThumbHintPhotoEmpty(t *testing.T) {
	media := &tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}
	if got := mediaKind(media); got != "photo" {
		t.Fatalf("PhotoEmpty 也应为 photo: %q", got)
	}
	if got := mediaThumbHint(media); got != "" {
		t.Fatalf("无尺寸时 ThumbHint 应为空: %q", got)
	}
	if got := aspectRatioOf(media); got != 0 {
		t.Fatalf("无尺寸时 AspectRatio 应为 0: %v", got)
	}
}

func TestDomainKindAudioVoice(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Voice: true,
		Document: &tg.Document{
			ID:         2,
			MimeType:   "audio/ogg",
			Size:       12345,
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true, Duration: 7}},
		},
	}
	if got := mediaKind(media); got != "voice" {
		t.Fatalf("voice 应为 voice: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[语音]" {
		t.Fatalf("Label=%q, want [语音]", got)
	}
}

func TestDomainKindAudioMusic(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:       3,
			MimeType: "audio/mpeg",
			Size:     999,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeAudio{Duration: 183, Title: "歌名", Performer: "歌手"},
				&tg.DocumentAttributeFilename{FileName: "song.mp3"},
			},
		},
	}
	if got := mediaKind(media); got != "audio" {
		t.Fatalf("音乐应为 audio: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[音频]" {
		t.Fatalf("Label=%q, want [音频]", got)
	}
}

func TestDomainKindMediaLevelVoiceFlag(t *testing.T) {
	// 媒体级 Voice 标志（无 audio 属性）也算语音。
	media := &tg.MessageMediaDocument{
		Voice:    true,
		Document: &tg.Document{ID: 4, MimeType: "audio/ogg", Size: 10, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "v.ogg"}}},
	}
	if got := mediaKind(media); got != "voice" {
		t.Fatalf("媒体级 Voice 应为 voice: %q", got)
	}
}

func TestDomainKindVideo(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Video: true,
		Document: &tg.Document{
			ID:       5,
			MimeType: "video/mp4",
			Size:     2048,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeVideo{Duration: 12.9, W: 640, H: 480},
				&tg.DocumentAttributeFilename{FileName: "clip.mp4"},
			},
		},
	}
	if got := mediaKind(media); got != "video" {
		t.Fatalf("应为 video: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[视频]" {
		t.Fatalf("Label=%q, want [视频]", got)
	}
	if got := mediaThumbHint(media); got != "640×480" {
		t.Fatalf("ThumbHint=%q, want 640×480", got)
	}
}

func TestDomainKindVideoNote(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:         9,
			MimeType:   "video/mp4",
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{RoundMessage: true, W: 240, H: 240}},
		},
	}
	if got := mediaKind(media); got != "video_note" {
		t.Fatalf("应为 video_note: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[视频消息]" {
		t.Fatalf("Label=%q, want [视频消息]", got)
	}
}

func TestDomainKindGIF(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:         10,
			MimeType:   "image/gif",
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAnimated{}},
		},
	}
	if got := mediaKind(media); got != "gif" {
		t.Fatalf("应为 gif: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[动图]" {
		t.Fatalf("Label=%q, want [动图]", got)
	}
}

func TestDomainKindFile(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:       6,
			MimeType: "application/pdf",
			Size:     4096,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: "doc.pdf"},
			},
		},
	}
	if got := mediaKind(media); got != "file" {
		t.Fatalf("应为 file: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[文件]" {
		t.Fatalf("Label=%q, want [文件]", got)
	}
}

func TestDomainKindFileNoAttributes(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{ID: 7, MimeType: "application/zip", Size: 1},
	}
	if got := mediaKind(media); got != "file" {
		t.Fatalf("无属性也应为 file: %q", got)
	}
}

func TestDomainKindSticker(t *testing.T) {
	media := &tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:         8,
			MimeType:   "image/webp",
			Size:       64,
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{Alt: "🐳"}},
		},
	}
	if got := mediaKind(media); got != "sticker" {
		t.Fatalf("贴纸应为 sticker: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[贴纸]" {
		t.Fatalf("Label=%q, want [贴纸]", got)
	}
}

func TestDomainKindDocumentEmpty(t *testing.T) {
	media := &tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}
	if got := mediaKind(media); got != "other" {
		t.Fatalf("DocumentEmpty 应兜底为 other: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[附件]" {
		t.Fatalf("Label=%q, want [附件]", got)
	}
}

func TestDomainKindWebPage(t *testing.T) {
	media := &tg.MessageMediaWebPage{
		Webpage: &tg.WebPage{
			ID:          1,
			URL:         "https://example.com/article",
			DisplayURL:  "example.com/article",
			Title:       "示例标题",
			Description: "很长的描述……（保持原文，截断由渲染层负责）",
		},
	}
	if got := mediaKind(media); got != "link" {
		t.Fatalf("webpage 应为 link: %q", got)
	}
	if got := messageFromTG(tgMessageWithMedia(media)).Label(); got != "[链接]" {
		t.Fatalf("Label=%q, want [链接]", got)
	}
}

func TestDomainKindWebPageEmpty(t *testing.T) {
	media := &tg.MessageMediaWebPage{Webpage: &tg.WebPageEmpty{}}
	if got := mediaKind(media); got != "link" {
		t.Fatalf("WebPageEmpty 仍为 link: %q", got)
	}
}

func TestDomainKindOtherMedia(t *testing.T) {
	cases := []struct {
		media tg.MessageMediaClass
		want  string
		label string
	}{
		{&tg.MessageMediaContact{PhoneNumber: "+861234567890", FirstName: "合成"}, "contact", "[联系人]"},
		{&tg.MessageMediaGeo{Geo: &tg.GeoPoint{Long: 116.4, Lat: 39.9}}, "location", "[位置]"},
		{&tg.MessageMediaVenue{Geo: &tg.GeoPoint{Long: 116.4, Lat: 39.9}, Title: "合成地点"}, "location", "[位置]"},
		{&tg.MessageMediaGeoLive{Geo: &tg.GeoPoint{Long: 116.4, Lat: 39.9}}, "location", "[位置]"},
		{&tg.MessageMediaPoll{}, "poll", "[投票]"},
		{&tg.MessageMediaDice{Value: 6}, "dice", "[骰子]"},
		{&tg.MessageMediaGame{}, "game", "[游戏]"},
		{&tg.MessageMediaStory{}, "story", "[故事]"},
		{&tg.MessageMediaUnsupported{}, "other", "[附件]"},
	}
	for _, tc := range cases {
		if got := mediaKind(tc.media); got != tc.want {
			t.Fatalf("%T kind=%q, want %q", tc.media, got, tc.want)
		}
		if got := messageFromTG(tgMessageWithMedia(tc.media)).Label(); got != tc.label {
			t.Fatalf("%T Label=%q, want %q", tc.media, got, tc.label)
		}
	}
}
