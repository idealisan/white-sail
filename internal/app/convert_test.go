package app

import (
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/view"
)

// 以下用例全部使用合成数据（018-B 富媒体映射，docs/027）。

func TestKindToView(t *testing.T) {
	cases := []struct {
		in   string
		want view.MessageKind
	}{
		{"", view.KindText},
		{"text", view.KindText},
		{"photo", view.KindPhoto},
		{"audio", view.KindAudio},
		{"video", view.KindVideo},
		{"file", view.KindFile},
		{"link", view.KindLink},
		{"other", view.KindOther},
	}
	for _, c := range cases {
		if got := kindToView(c.in); got != c.want {
			t.Fatalf("kindToView(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func newTestRowsApp() *App {
	return &App{
		users:   make(map[int64]*tg.User),
		avatars: make(map[int64]string),
		state:   view.State{},
	}
}

func TestMessageRowsPlainText(t *testing.T) {
	a := newTestRowsApp()
	rows := a.messageRows([]*tg.Message{
		{ID: 1, Message: "你好", Date: 1700000000, PeerID: &tg.PeerChat{ChatID: 7}, FromID: &tg.PeerUser{UserID: 8}},
	}, nil)
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	r := rows[0]
	if r.Kind != view.KindText || r.Media != nil {
		t.Fatalf("纯文本: kind=%q media=%v", r.Kind, r.Media)
	}
	if r.Text != "你好" {
		t.Fatalf("基本字段错误: %+v", r)
	}
}

func TestMessageRowsMediaMapping(t *testing.T) {
	a := newTestRowsApp()
	videoDoc := &tg.Document{
		MimeType: "video/mp4",
		Size:     2048,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeVideo{Duration: 12, W: 640, H: 480},
			&tg.DocumentAttributeFilename{FileName: "clip.mp4"},
		},
	}
	msgs := []*tg.Message{
		{ID: 1, Message: "caption", Date: 1700000000, Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{
			Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{W: 1280, H: 720}},
		}}},
		{ID: 2, Date: 1700000001, Media: &tg.MessageMediaDocument{Document: videoDoc}},
		{ID: 3, Date: 1700000002, Media: &tg.MessageMediaWebPage{Webpage: &tg.WebPage{
			URL: "https://example.com/a", Title: "链接标题", Description: "链接描述",
		}}},
		{ID: 4, Date: 1700000003, Media: &tg.MessageMediaUnsupported{}},
	}
	rows := a.messageRows(msgs, nil)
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
	if got.FileName != "clip.mp4" || got.MimeType != "video/mp4" || got.SizeBytes != 2048 ||
		got.DurationSec != 12 || got.Width != 640 || got.Height != 480 {
		t.Fatalf("video media 映射错误: %+v", *got)
	}

	if rows[2].Kind != view.KindLink || rows[2].Media == nil ||
		rows[2].Media.URL != "https://example.com/a" || rows[2].Media.Title != "链接标题" || rows[2].Media.Description != "链接描述" {
		t.Fatalf("link 映射错误: %+v", rows[2])
	}

	if rows[3].Kind != view.KindOther || rows[3].Media != nil {
		t.Fatalf("other 映射错误: kind=%q media=%v", rows[3].Kind, rows[3].Media)
	}
}

func TestMessageRowsSenderName(t *testing.T) {
	a := newTestRowsApp()
	a.users[8] = &tg.User{ID: 8, FirstName: "张", LastName: "三"}
	rows := a.messageRows([]*tg.Message{
		{ID: 1, Message: "hi", Date: 1700000000, PeerID: &tg.PeerChat{ChatID: 7}, FromID: &tg.PeerUser{UserID: 8}},
	}, nil)
	if rows[0].SenderName != "张 三" {
		t.Fatalf("群聊发送者应为真实用户名，实际 %q", rows[0].SenderName)
	}
}
