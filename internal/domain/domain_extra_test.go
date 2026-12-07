package domain

import (
	"testing"
	"time"
)

var testLoc = time.FixedZone("CST", 8*3600)

func TestDayKeysAndLabels(t *testing.T) {
	m := &Message{Date: time.Date(2026, 12, 3, 10, 30, 0, 0, testLoc).Unix()}
	if got := m.DayKey(testLoc); got != "2026-12-03" {
		t.Fatalf("DayKey: %q", got)
	}
	if got := m.DateKey(testLoc); got != "2026-12-03" {
		t.Fatalf("DateKey: %q", got)
	}
	if got := m.DayLabel(testLoc); got != "2026年12月3日" {
		t.Fatalf("DayLabel: %q", got)
	}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, testLoc)
	if got := TodayKey(now, testLoc); got != "2026-12-07" {
		t.Fatalf("TodayKey: %q", got)
	}
	if (*Message)(nil).DayKey(testLoc) != "" || (&Message{}).DayLabel(testLoc) != "" {
		t.Fatal("nil / Date<=0 应返回空串")
	}
}

func TestMessageBoolFlags(t *testing.T) {
	m := &Message{ReplyTo: 1, Forwarded: true, Post: true, Edited: true}
	if !m.IsReply() || !m.IsForwarded() || !m.IsPost() {
		t.Fatal("布尔标记应读字段")
	}
	if (&Message{}).IsReply() || (*Message)(nil).IsForwarded() || (*Message)(nil).IsPost() {
		t.Fatal("零值 / nil 应全 false")
	}
}

func TestAvatarColorAndItoa(t *testing.T) {
	c1 := AvatarColor("群", 42)
	c2 := AvatarColor("群", 42)
	if c1 != c2 {
		t.Fatal("AvatarColor 应确定")
	}
	if c1>>24 != 0 { // 高 8 位应为 0（0xRRGGBB）
		t.Fatalf("AvatarColor 应为 0xRRGGBB: %#x", c1)
	}
	if r := uint8(c1 >> 16); r < 0x80 {
		t.Fatalf("R 应 >= 0x80: %#x", c1)
	}
	if itoa(0) != "0" || itoa(-42) != "-42" || itoa(123) != "123" {
		t.Fatal("itoa 基本用例")
	}
	for _, v := range []int64{0, 1, -1, 42, -987654321, 9223372036854775807} {
		if got := itoa(v); got == "" {
			t.Fatalf("itoa(%d) 不应为空", v)
		}
	}
}

func TestUserOnlineAndAvatarColor(t *testing.T) {
	now := time.Unix(1000, 0)
	if (*User)(nil).IsOnlineAt(now) {
		t.Fatal("nil 用户不在线")
	}
	u := &User{ID: 1}
	if u.IsOnlineAt(now) {
		t.Fatal("无 OnlineAt 不在线")
	}
	u.OnlineAt = 2000
	if !u.IsOnlineAt(now) {
		t.Fatal("OnlineAt 未过期应在线")
	}
	u.OnlineAt = 500
	if u.IsOnlineAt(now) {
		t.Fatal("已过期应不在线")
	}
	if (*User)(nil).AvatarColor() != AvatarColor("", 0) {
		t.Fatal("nil user 应等于 AvatarColor(\"\",0)")
	}
	if (&User{ID: 7, FirstName: "A"}).AvatarColor() != AvatarColor("A", 7) {
		t.Fatal("UserAvatarColor 应等于 AvatarColor(DisplayName, ID)")
	}
}

func TestUserFallbackAndMask(t *testing.T) {
	noName := &User{ID: 4, Username: "bob", Phone: "13800001234"}
	if got := noName.DisplayName(); got != "@bob" {
		t.Fatalf("回退 username: %q", got)
	}
	phoneOnly := &User{ID: 5, Phone: "13800001234"}
	if got := phoneOnly.Initial(); got != "4" {
		t.Fatalf("回退手机号末位: %q", got)
	}
	if got := (&User{Phone: "123"}).MaskedPhone(); got != "***" {
		t.Fatalf("短号全遮蔽: %q", got)
	}
	if (*User)(nil).DisplayName() != "" || (*User)(nil).Handle() != "" || (*User)(nil).Initial() != "" {
		t.Fatal("nil User 展示方法应安全返回空串")
	}
}

func TestSelectedProxy(t *testing.T) {
	s := Settings{ProxyEnabled: false, ProxyList: []ProxyEntry{{ID: "a", Selected: true}}}
	if _, ok := SelectedProxy(s); ok {
		t.Fatal("未启用代理时应返回 false")
	}
	s.ProxyEnabled = true
	p, ok := SelectedProxy(s)
	if !ok || p.ID != "a" {
		t.Fatalf("应选中 a: %+v", p)
	}
	s.ProxyList = nil
	if _, ok := SelectedProxy(s); ok {
		t.Fatal("启用但无选中项应返回 false")
	}
}
