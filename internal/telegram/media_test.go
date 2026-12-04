package telegram

import (
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// 以下用例全部使用合成的 tg.Message，不涉及任何真实会话数据（018-B）。

func baseTGMessage(media tg.MessageMediaClass) *tg.Message {
	return &tg.Message{
		ID:      101,
		PeerID:  &tg.PeerUser{UserID: 7},
		FromID:  &tg.PeerUser{UserID: 8},
		Message: "caption 文本",
		Date:    1700000000,
		Media:   media,
	}
}

func TestMessageFromTGPlainText(t *testing.T) {
	for _, media := range []tg.MessageMediaClass{nil, &tg.MessageMediaEmpty{}} {
		got, ok := messageFromTG(baseTGMessage(media))
		if !ok {
			t.Fatalf("普通消息应展示: media=%T", media)
		}
		if got.Kind != domain.MessageKindText || got.Media != nil {
			t.Fatalf("无媒体应为纯文本: kind=%q media=%+v", got.Kind, got.Media)
		}
		if got.Text != "caption 文本" {
			t.Fatalf("Text 应为消息正文: %q", got.Text)
		}
	}
}

func TestMessageFromTGServiceMessage(t *testing.T) {
	if _, ok := messageFromTG(&tg.MessageService{ID: 1}); ok {
		t.Fatal("service message 仍应返回 false 不展示")
	}
}

func TestMessageFromTGPhoto(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaPhoto{
		Photo: &tg.Photo{
			ID: 1,
			Sizes: []tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "s", W: 90, H: 90},
				&tg.PhotoSize{Type: "m", W: 320, H: 240},
				&tg.PhotoSizeProgressive{Type: "x", W: 1280, H: 720},
				&tg.PhotoStrippedSize{Type: "i", Bytes: []byte{1, 2, 3}},
			},
		},
	})
	got, ok := messageFromTG(msg)
	if !ok {
		t.Fatal("photo 消息应展示")
	}
	if got.Kind != domain.MessageKindPhoto {
		t.Fatalf("kind=%q, want photo", got.Kind)
	}
	if got.Media == nil {
		t.Fatal("photo 应有 Media")
	}
	if got.Media.Width != 1280 || got.Media.Height != 720 {
		t.Fatalf("应选面积最大的尺寸: %dx%d", got.Media.Width, got.Media.Height)
	}
	if got.Media.ThumbHint != "1280×720" {
		t.Fatalf("ThumbHint=%q, want 1280×720", got.Media.ThumbHint)
	}
	if got.Text != "caption 文本" {
		t.Fatalf("caption 应进 Text: %q", got.Text)
	}
}

func TestMessageFromTGPhotoEmpty(t *testing.T) {
	got, ok := messageFromTG(baseTGMessage(&tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}))
	if !ok || got.Kind != domain.MessageKindPhoto || got.Media == nil {
		t.Fatalf("PhotoEmpty 也应为 photo: kind=%q media=%v ok=%v", got.Kind, got.Media, ok)
	}
	if got.Media.Width != 0 || got.Media.Height != 0 || got.Media.ThumbHint != "" {
		t.Fatalf("无尺寸时应为零值: %+v", got.Media)
	}
}

func TestMessageFromTGAudioVoice(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Voice: true,
		Document: &tg.Document{
			ID:         2,
			MimeType:   "audio/ogg",
			Size:       12345,
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true, Duration: 7}},
		},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindVoice {
		t.Fatalf("voice 应为 voice: %q", got.Kind)
	}
	if got.Media.DurationSec != 7 || got.Media.MimeType != "audio/ogg" || got.Media.SizeBytes != 12345 {
		t.Fatalf("audio 元数据错误: %+v", got.Media)
	}
}

func TestMessageFromTGAudioMusic(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:       3,
			MimeType: "audio/mpeg",
			Size:     999,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeAudio{Duration: 183, Title: "歌名", Performer: "歌手"},
				&tg.DocumentAttributeFilename{FileName: "song.mp3"},
			},
		},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindAudio {
		t.Fatalf("音乐应为 audio: %q", got.Kind)
	}
	if got.Media.DurationSec != 183 || got.Media.FileName != "song.mp3" {
		t.Fatalf("audio 元数据错误: %+v", got.Media)
	}
}

func TestMessageFromTGMediaLevelVoiceFlag(t *testing.T) {
	// 媒体级 Voice 标志（无 audio 属性）也算 audio（018-B）。
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Voice:    true,
		Document: &tg.Document{ID: 4, MimeType: "audio/ogg", Size: 10, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "v.ogg"}}},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindVoice {
		t.Fatalf("媒体级 Voice 应为 voice: %q", got.Kind)
	}
	if got.Media.FileName != "v.ogg" {
		t.Fatalf("FileName 应保留: %+v", got.Media)
	}
}

func TestMessageFromTGVideo(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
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
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindVideo {
		t.Fatalf("应为 video: %q", got.Kind)
	}
	if got.Media.DurationSec != 12 || got.Media.Width != 640 || got.Media.Height != 480 {
		t.Fatalf("video 元数据错误: %+v", got.Media)
	}
	if got.Media.FileName != "clip.mp4" || got.Media.MimeType != "video/mp4" || got.Media.SizeBytes != 2048 {
		t.Fatalf("video 文件元数据错误: %+v", got.Media)
	}
}

func TestMessageFromTGFile(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:       6,
			MimeType: "application/pdf",
			Size:     4096,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: "doc.pdf"},
			},
		},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindFile {
		t.Fatalf("应为 file: %q", got.Kind)
	}
	if got.Media.FileName != "doc.pdf" || got.Media.MimeType != "application/pdf" || got.Media.SizeBytes != 4096 {
		t.Fatalf("file 元数据错误: %+v", got.Media)
	}
}

func TestMessageFromTGFileNoAttributes(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Document: &tg.Document{ID: 7, MimeType: "application/zip", Size: 1},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindFile || got.Media == nil {
		t.Fatalf("无属性也应为 file: kind=%q media=%v", got.Kind, got.Media)
	}
	if got.Media.FileName != "" {
		t.Fatalf("无 filename 属性时 FileName 应为空: %+v", got.Media)
	}
}

func TestMessageFromTGSticker(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaDocument{
		Document: &tg.Document{
			ID:         8,
			MimeType:   "image/webp",
			Size:       64,
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{Alt: "🐳"}},
		},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindSticker {
		t.Fatalf("贴纸应为 sticker: %q", got.Kind)
	}
	if got.Media == nil || got.Media.MimeType != "image/webp" {
		t.Fatalf("贴纸仍应带 document 元数据: %+v", got.Media)
	}
}

func TestMessageFromTGDocumentEmpty(t *testing.T) {
	got, _ := messageFromTG(baseTGMessage(&tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}))
	if got.Kind != domain.MessageKindOther || got.Media == nil {
		t.Fatalf("DocumentEmpty 应兜底为 other: kind=%q", got.Kind)
	}
}

func TestMessageFromTGWebPage(t *testing.T) {
	msg := baseTGMessage(&tg.MessageMediaWebPage{
		Webpage: &tg.WebPage{
			ID:          1,
			URL:         "https://example.com/article",
			DisplayURL:  "example.com/article",
			Title:       "示例标题",
			Description: "很长的描述……（保持原文，截断由渲染层负责）",
		},
	})
	got, _ := messageFromTG(msg)
	if got.Kind != domain.MessageKindLink {
		t.Fatalf("webpage 应为 link: %q", got.Kind)
	}
	if got.Media == nil {
		t.Fatal("link 应有 Media")
	}
	if got.Media.URL != "https://example.com/article" || got.Media.Title != "示例标题" {
		t.Fatalf("link 元数据错误: %+v", got.Media)
	}
	if got.Media.Description != "很长的描述……（保持原文，截断由渲染层负责）" {
		t.Fatalf("Description 应保持原文: %q", got.Media.Description)
	}
	if got.Text != "caption 文本" {
		t.Fatalf("caption 应进 Text: %q", got.Text)
	}
}

func TestMessageFromTGWebPageEmpty(t *testing.T) {
	got, _ := messageFromTG(baseTGMessage(&tg.MessageMediaWebPage{Webpage: &tg.WebPageEmpty{}}))
	if got.Kind != domain.MessageKindLink || got.Media == nil {
		t.Fatalf("WebPageEmpty 仍为 link（字段为空）: kind=%q", got.Kind)
	}
	if got.Media.URL != "" || got.Media.Title != "" {
		t.Fatalf("WebPageEmpty 字段应为空: %+v", got.Media)
	}
}

func TestMessageFromTGOtherMedia(t *testing.T) {
	cases := []struct {
		media tg.MessageMediaClass
		want  domain.MessageKind
	}{
		{&tg.MessageMediaContact{PhoneNumber: "+861234567890", FirstName: "合成"}, domain.MessageKindContact},
		{&tg.MessageMediaGeo{Geo: &tg.GeoPoint{Long: 116.4, Lat: 39.9}}, domain.MessageKindLocation},
		{&tg.MessageMediaDice{Value: 6}, domain.MessageKindDice},
		{&tg.MessageMediaUnsupported{}, domain.MessageKindOther},
	}
	for _, tc := range cases {
		got, ok := messageFromTG(baseTGMessage(tc.media))
		if !ok {
			t.Fatalf("%T 应展示", tc.media)
		}
		if got.Kind != tc.want {
			t.Fatalf("%T kind=%q, want %q", tc.media, got.Kind, tc.want)
		}
		// 富媒体消息统一带非 nil 元数据，保证列表按媒体卡片渲染。
		if got.Media == nil {
			t.Fatalf("%T 应带非 nil 媒体元数据", tc.media)
		}
	}
}
