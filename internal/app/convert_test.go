package app

import (
	"testing"

	"github.com/idealisan/white-sail/internal/domain"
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
		users:   make(map[int64]*domain.User),
		avatars: make(map[int64]string),
		state:   view.State{},
	}
}

func TestMessageRowsPlainText(t *testing.T) {
	a := newTestRowsApp()
	rows := a.messageRows([]*domain.Message{
		{ID: 1, ChatID: 7, SenderID: 8, Text: "你好", Date: 1700000000, Kind: domain.KindText},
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
	msgs := []*domain.Message{
		{ID: 1, Text: "caption", Date: 1700000000, Kind: domain.KindPhoto,
			Media: &domain.MessageMedia{Width: 1280, Height: 720, ThumbHint: "1280×720"}},
		{ID: 2, Date: 1700000001, Kind: domain.KindVideo, Media: &domain.MessageMedia{
			FileName: "clip.mp4", MimeType: "video/mp4", SizeBytes: 2048,
			DurationSec: 12, Width: 640, Height: 480,
		}},
		{ID: 3, Date: 1700000002, Kind: domain.KindLink, Media: &domain.MessageMedia{
			URL: "https://example.com/a", Title: "链接标题", Description: "链接描述",
		}},
		{ID: 4, Date: 1700000003, Kind: domain.KindOther},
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
	a.users[8] = &domain.User{ID: 8, FirstName: "张", LastName: "三"}
	rows := a.messageRows([]*domain.Message{
		{ID: 1, ChatID: 7, SenderID: 8, Text: "hi", Date: 1700000000, Kind: domain.KindText},
	}, nil)
	if rows[0].SenderName != "张 三" {
		t.Fatalf("群聊发送者应为真实用户名，实际 %q", rows[0].SenderName)
	}
}

// TestMessageRowsDeletedUser 已注销用户：SenderName 为空、SenderDeleted 为 true，
// 不得默认成“我”。
func TestMessageRowsDeletedUser(t *testing.T) {
	a := newTestRowsApp()
	// SenderID 9 不在 users 中，模拟已注销用户。
	rows := a.messageRows([]*domain.Message{
		{ID: 1, ChatID: 7, SenderID: 9, Text: "hi", Date: 1700000000, Kind: domain.KindText},
	}, nil)
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	r := rows[0]
	if r.SenderName != "" {
		t.Fatalf("已注销用户 SenderName 应为空，实际 %q", r.SenderName)
	}
	if !r.SenderDeleted {
		t.Fatalf("已注销用户 SenderDeleted 应为 true")
	}
	if r.SenderInitial != "" {
		t.Fatalf("已注销用户 SenderInitial 应为空，实际 %q", r.SenderInitial)
	}
	if r.SenderColor != 0 {
		t.Fatalf("已注销用户 SenderColor 应为 0，实际 %d", r.SenderColor)
	}
}

// TestMessageRowsChannel 频道消息：SenderID 为 0，SenderName 为空，
// SenderDeleted 为 false，AvatarPath 保留会话头像路径。
func TestMessageRowsChannel(t *testing.T) {
	a := newTestRowsApp()
	a.avatars[7] = "/avatars/channel-7.jpg"
	rows := a.messageRows([]*domain.Message{
		{ID: 1, ChatID: 7, SenderID: 0, Text: "channel post", Date: 1700000000, Kind: domain.KindText},
	}, nil)
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	r := rows[0]
	if r.SenderName != "" {
		t.Fatalf("频道消息 SenderName 应为空，实际 %q", r.SenderName)
	}
	if r.SenderDeleted {
		t.Fatalf("频道消息 SenderDeleted 应为 false")
	}
	if r.SenderInitial != "" {
		t.Fatalf("频道消息 SenderInitial 应为空，实际 %q", r.SenderInitial)
	}
	if r.AvatarPath != "/avatars/channel-7.jpg" {
		t.Fatalf("频道消息 AvatarPath 应保留会话头像路径，实际 %q", r.AvatarPath)
	}
}
