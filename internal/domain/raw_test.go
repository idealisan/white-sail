package domain

import "testing"

// 缓存字节形态（docs/035 v2 §4.3）单测：投影方法语义 + 零值安全。

func TestRawMessageFromMessage(t *testing.T) {
	m := &Message{
		ID: 42, ChatID: 7, SenderID: 1, Text: "hi", Kind: KindPhoto,
		Date: 1700000000, Out: true, Raw: []byte{0x01, 0x02},
	}
	r := m.RawMessage()
	if r.ID != 42 || r.ChatID != 7 || r.SenderID != 1 || r.Date != 1700000000 || !r.Outgoing {
		t.Fatalf("元数据投影错误: %+v", r)
	}
	if r.Kind != "photo" || string(r.Raw) != "\x01\x02" {
		t.Fatalf("Kind/Raw 投影错误: %+v", r)
	}
	if got := (*Message)(nil).RawMessage(); got.ID != 0 || got.Raw != nil {
		t.Fatalf("nil 消息应返回零值: %+v", got)
	}
}

func TestRawUserFromUser(t *testing.T) {
	u := &User{ID: 7, Username: "ada", Raw: []byte{0x09}}
	r := u.RawUser()
	if r.ID != 7 || r.Username != "ada" || string(r.Raw) != "\x09" {
		t.Fatalf("RawUser 投影错误: %+v", r)
	}
	if got := (*User)(nil).RawUser(); got.ID != 0 || got.Raw != nil {
		t.Fatalf("nil 用户应返回零值: %+v", got)
	}
}
