package app

import (
	"testing"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/view"
)

// 以下用例全部使用合成数据（018-B 富媒体映射）。

func TestViewKindFromDomain(t *testing.T) {
	cases := []struct {
		in   domain.MessageKind
		want view.MessageKind
	}{
		{"", view.KindText},
		{domain.MessageKindText, view.KindText},
		{domain.MessageKindPhoto, view.KindPhoto},
		{domain.MessageKindAudio, view.KindAudio},
		{domain.MessageKindVideo, view.KindVideo},
		{domain.MessageKindFile, view.KindFile},
		{domain.MessageKindLink, view.KindLink},
		{domain.MessageKindOther, view.KindOther},
	}
	for _, c := range cases {
		if got := viewKindFromDomain(c.in); got != c.want {
			t.Fatalf("viewKindFromDomain(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestMessageRowsPlainText(t *testing.T) {
	a := &App{allChats: []domain.Chat{{ID: 7, Title: "合成会话"}}}
	rows := a.messageRows([]domain.Message{
		{ID: 1, ChatID: 7, SenderID: 8, Text: "你好", Date: 1700000000, Status: domain.MessageSent},
	})
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	r := rows[0]
	if r.Kind != view.KindText || r.Media != nil {
		t.Fatalf("纯文本: kind=%q media=%v", r.Kind, r.Media)
	}
	if r.Text != "你好" || r.SenderName != "合成会话" {
		t.Fatalf("基本字段错误: %+v", r)
	}
}

func TestMessageRowsMediaMapping(t *testing.T) {
	a := &App{}
	media := &domain.MessageMedia{
		FileName:    "clip.mp4",
		MimeType:    "video/mp4",
		SizeBytes:   2048,
		DurationSec: 12,
		Width:       640,
		Height:      480,
		URL:         "https://example.com",
		Title:       "标题",
		Description: "描述",
		ThumbHint:   "640×480",
	}
	msgs := []domain.Message{
		{ID: 1, ChatID: 7, Text: "caption", Date: 1700000000, Kind: domain.MessageKindPhoto,
			Media: &domain.MessageMedia{Width: 1280, Height: 720, ThumbHint: "1280×720"}},
		{ID: 2, ChatID: 7, Date: 1700000001, Kind: domain.MessageKindVideo, Media: media},
		{ID: 3, ChatID: 7, Date: 1700000002, Kind: domain.MessageKindLink,
			Media: &domain.MessageMedia{URL: "https://example.com/a", Title: "链接标题", Description: "链接描述"}},
		{ID: 4, ChatID: 7, Date: 1700000003, Kind: domain.MessageKindOther},
	}
	rows := a.messageRows(msgs)
	if len(rows) != 4 {
		t.Fatalf("rows=%d", len(rows))
	}

	if rows[0].Kind != view.KindPhoto || rows[0].Media == nil {
		t.Fatalf("photo 映射错误: kind=%q media=%v", rows[0].Kind, rows[0].Media)
	}
	if rows[0].Media.Width != 1280 || rows[0].Media.Height != 720 || rows[0].Media.ThumbHint != "1280×720" {
		t.Fatalf("photo media 映射错误: %+v", rows[0].Media)
	}
	if rows[0].Text != "caption" {
		t.Fatalf("caption 应保留在 Text: %q", rows[0].Text)
	}

	if rows[1].Kind != view.KindVideo || rows[1].Media == nil {
		t.Fatalf("video 映射错误: kind=%q", rows[1].Kind)
	}
	got := rows[1].Media
	want := &view.MessageMedia{
		FileName: "clip.mp4", MimeType: "video/mp4", SizeBytes: 2048,
		DurationSec: 12, Width: 640, Height: 480,
		URL: "https://example.com", Title: "标题", Description: "描述", ThumbHint: "640×480",
	}
	if *got != *want {
		t.Fatalf("video media 映射错误:\n got %+v\nwant %+v", *got, *want)
	}

	if rows[2].Kind != view.KindLink || rows[2].Media == nil ||
		rows[2].Media.URL != "https://example.com/a" || rows[2].Media.Title != "链接标题" || rows[2].Media.Description != "链接描述" {
		t.Fatalf("link 映射错误: %+v", rows[2])
	}

	if rows[3].Kind != view.KindOther || rows[3].Media != nil {
		t.Fatalf("other 映射错误: kind=%q media=%v", rows[3].Kind, rows[3].Media)
	}
}
