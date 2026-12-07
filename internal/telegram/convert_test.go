package telegram

// 边界转换（tg → domain 充血对象）单测，全部合成数据（docs/035 v2 D1）。

import (
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

func TestMessageFromTGBasic(t *testing.T) {
	m := &tg.Message{
		ID:      42,
		Message: "hello",
		Date:    1700000000,
		Out:     true,
		PeerID:  &tg.PeerUser{UserID: 7},
		FromID:  &tg.PeerUser{UserID: 1},
	}
	m.SetEditDate(1700000001)
	replyHdr := &tg.MessageReplyHeader{}
	replyHdr.SetReplyToMsgID(40)
	m.SetReplyTo(replyHdr)
	m.SetFwdFrom(tg.MessageFwdHeader{})

	got := messageFromTG(m)
	if got == nil {
		t.Fatal("转换结果不应为 nil")
	}
	if got.ID != 42 || got.ChatID != 7 || got.SenderID != 1 || got.Text != "hello" {
		t.Fatalf("基本字段: %+v", got)
	}
	if got.Kind != domain.KindText {
		t.Fatalf("纯文本 Kind: %q", got.Kind)
	}
	if !got.Edited || !got.IsReply() || !got.IsForwarded() || got.ReplyTo != 40 {
		t.Fatalf("标记: edited=%v reply=%v(%d) fwd=%v", got.Edited, got.IsReply(), got.ReplyTo, got.IsForwarded())
	}
	if got.Date != 1700000000 || !got.Out || got.Status != domain.StatusSent {
		t.Fatalf("日期/方向/状态: %+v", got)
	}
	if len(got.Raw) == 0 {
		t.Fatal("应带 TL 原始字节")
	}
	// TL 往返：Raw 解码后字段一致。
	back, err := DecodeMessageTL(got.Raw)
	if err != nil || back.ID != 42 || back.Message != "hello" {
		t.Fatalf("TL 往返: %v %+v", err, back)
	}
	if messageFromTG(nil) != nil {
		t.Fatal("nil 输入应返回 nil")
	}
}

func TestMessageFromTGMedia(t *testing.T) {
	doc := &tg.Document{
		ID: 1, Size: 2048, MimeType: "audio/ogg",
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeAudio{Duration: 83, Voice: true, Title: "voice msg"},
			&tg.DocumentAttributeFilename{FileName: "a.ogg"},
		},
	}
	m := &tg.Message{
		ID: 1, Date: 100,
		PeerID: &tg.PeerChat{ChatID: 9},
		Media:  &tg.MessageMediaDocument{Document: doc, Voice: true},
	}
	got := messageFromTG(m)
	if got.Kind != domain.KindVoice {
		t.Fatalf("Kind 应为 voice: %q", got.Kind)
	}
	if got.ChatID != 9 || got.Media == nil {
		t.Fatalf("群聊 ChatID / Media: %+v", got)
	}
	// Filename 属性在 Audio 之后，覆盖 FileName（与旧 viewMediaFromTG 行为一致）。
	if got.Media.DurationSec != 83 || got.Media.FileName != "a.ogg" || got.Media.SizeBytes != 2048 || got.Media.MimeType != "audio/ogg" {
		t.Fatalf("媒体元数据: %+v", got.Media)
	}

	link := &tg.Message{
		ID: 2, Date: 100, PeerID: &tg.PeerUser{UserID: 3},
		Media: &tg.MessageMediaWebPage{Webpage: &tg.WebPage{URL: "https://example.com", Title: "T", Description: "D"}},
	}
	got = messageFromTG(link)
	if got.Kind != domain.KindLink || got.Media.URL != "https://example.com" || got.Media.Title != "T" || got.Media.Description != "D" {
		t.Fatalf("链接媒体: %+v", got)
	}

	// Empty 归为 text；Unsupported 归为 other；两者 Media 都为 nil（与旧投影一致）。
	empty := messageFromTG(&tg.Message{ID: 3, Date: 1, PeerID: &tg.PeerUser{UserID: 1}, Media: &tg.MessageMediaEmpty{}})
	if empty.Kind != domain.KindText || empty.Media != nil {
		t.Fatalf("Empty 应为 text 且 Media=nil: %q %+v", empty.Kind, empty.Media)
	}
	unsup := messageFromTG(&tg.Message{ID: 4, Date: 1, PeerID: &tg.PeerUser{UserID: 1}, Media: &tg.MessageMediaUnsupported{}})
	if unsup.Kind != domain.KindOther || unsup.Media != nil {
		t.Fatalf("Unsupported 应为 other 且 Media=nil: %q %+v", unsup.Kind, unsup.Media)
	}
}

func TestUserFromTG(t *testing.T) {
	u := &tg.User{ID: 7, FirstName: "Ada", LastName: "L"}
	u.SetUsername("ada")
	u.SetPhone("+8613800001234")
	u.SetSelf(true)
	u.SetStatus(&tg.UserStatusOnline{Expires: int(time.Now().Unix()) + 60})
	got := userFromTG(u)
	if got == nil || got.ID != 7 || got.DisplayName() != "Ada L" || got.Handle() != "@ada" {
		t.Fatalf("用户基本字段: %+v", got)
	}
	if got.Phone != "+8613800001234" || !got.IsSelf() || got.MaskedPhone() != "+86 **** 1234" {
		t.Fatalf("手机号/脱敏/Self: %+v", got)
	}
	if !got.IsOnlineAt(time.Now()) || got.IsOnlineAt(time.Now().Add(2*time.Hour)) {
		t.Fatalf("在线状态: OnlineAt=%d", got.OnlineAt)
	}
	if userFromTG(nil) != nil {
		t.Fatal("nil 输入应返回 nil")
	}
	// 无 status → OnlineAt=0。
	plain := userFromTG(&tg.User{ID: 8})
	if plain.OnlineAt != 0 || plain.IsOnlineAt(time.Now()) {
		t.Fatal("无 status 不应在线")
	}
}

func TestDialogFromTG(t *testing.T) {
	d := &tg.Dialog{
		Peer:           &tg.PeerUser{UserID: 42},
		TopMessage:     100,
		ReadInboxMaxID: 60,
		UnreadCount:    5,
		Pinned:         true,
	}
	ns := tg.PeerNotifySettings{}
	ns.SetMuteUntil(int(time.Now().Unix()) + 3600)
	d.NotifySettings = ns
	last := &tg.Message{ID: 100, Message: "hi", Date: 1700000000, PeerID: &tg.PeerUser{UserID: 42}}
	u := &tg.User{ID: 42, FirstName: "Bob"}

	got := dialogFromTG(42, domain.ChatPrivate, "Bob", d, last, u, time.Now().Unix())
	if got.ID != 42 || got.Type != domain.ChatPrivate || got.Title != "Bob" {
		t.Fatalf("会话基本字段: %+v", got)
	}
	if got.UnreadCount != 5 || !got.Pinned || got.LastMessageID != 100 || got.ReadInboxMaxID != 60 {
		t.Fatalf("计数/已读: %+v", got)
	}
	if !got.IsMutedAt(time.Now()) || got.IsMutedAt(time.Now().Add(2*time.Hour)) {
		t.Fatalf("静音判断: MuteUntil=%d", got.MuteUntil)
	}
	if got.Last == nil || got.LastSummary() != "hi" || got.SortKey != 1700000000 || len(got.RawLast) == 0 {
		t.Fatalf("最后一条: %+v", got.Last)
	}
	if got.User == nil || got.User.DisplayName() != "Bob" || !got.IsPrivate() {
		t.Fatalf("私聊用户: %+v", got.User)
	}
}

func TestEncodeDecodeMessageTLNil(t *testing.T) {
	raw, err := EncodeMessageTL(nil)
	if err != nil || raw != nil {
		t.Fatalf("nil 消息应返回 nil,nil: %v %v", raw, err)
	}
	if _, err := DecodeMessageTL([]byte{0xFF}); err == nil {
		t.Fatal("非法 TL 应报错")
	}
}
