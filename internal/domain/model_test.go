package domain

import (
	"testing"
	"time"
)

// 充血模型（docs/035 v2 D1）行为单测：方法语义与旧自由函数一致。

var modelLoc = time.FixedZone("CST", 8*3600)

func TestModelMessageSummaryAndLabel(t *testing.T) {
	text := &Message{Text: "hello   world", Kind: KindText}
	if got := text.Summary(); got != "hello world" {
		t.Fatalf("Summary 压缩空白: %q", got)
	}
	photo := &Message{Kind: KindPhoto}
	if got := photo.Summary(); got != "[图片]" {
		t.Fatalf("纯媒体走 Label: %q", got)
	}
	if (&Message{Kind: KindText}).Label() != "" {
		t.Fatal("纯文本 Label 应为空")
	}
	if (&Message{}).Summary() != "" || (*Message)(nil).Summary() != "" {
		t.Fatal("空消息 Summary 应为空")
	}
}

func TestModelMessageTimeLabels(t *testing.T) {
	m := &Message{Date: time.Date(2026, 12, 3, 10, 30, 0, 0, modelLoc).Unix()}
	if got := m.TimeLabel(modelLoc); got != "10:30" {
		t.Fatalf("TimeLabel: %q", got)
	}
	if got := m.DayKey(modelLoc); got != "2026-12-03" {
		t.Fatalf("DayKey: %q", got)
	}
	if got := m.DateKey(modelLoc); got != "2026-12-03" {
		t.Fatalf("DateKey: %q", got)
	}
	if got := m.DayLabel(modelLoc); got != "2026年12月3日" {
		t.Fatalf("DayLabel: %q", got)
	}
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, modelLoc)
	sameDay := &Message{Date: time.Date(2026, 12, 7, 8, 5, 0, 0, modelLoc).Unix()}
	if got := sameDay.ChatTimeLabel(now, modelLoc); got != "08:05" {
		t.Fatalf("当天: %q", got)
	}
	yesterday := &Message{Date: time.Date(2026, 12, 6, 23, 59, 0, 0, modelLoc).Unix()}
	if got := yesterday.ChatTimeLabel(now, modelLoc); got != "昨天" {
		t.Fatalf("昨天: %q", got)
	}
	thisYear := &Message{Date: time.Date(2026, 3, 2, 10, 0, 0, 0, modelLoc).Unix()}
	if got := thisYear.ChatTimeLabel(now, modelLoc); got != "03-02" {
		t.Fatalf("今年: %q", got)
	}
	lastYear := &Message{Date: time.Date(2025, 12, 31, 10, 0, 0, 0, modelLoc).Unix()}
	if got := lastYear.ChatTimeLabel(now, modelLoc); got != "2025-12-31" {
		t.Fatalf("跨年: %q", got)
	}
	if (&Message{}).TimeLabel(modelLoc) != "" || (*Message)(nil).DayKey(modelLoc) != "" {
		t.Fatal("Date<=0 / nil 应返回空串")
	}
}

func TestModelMessageFlagsAndSender(t *testing.T) {
	m := &Message{ReplyTo: 42, Forwarded: true, Post: true}
	if !m.IsReply() || !m.IsForwarded() || !m.IsPost() {
		t.Fatal("布尔标记应读字段")
	}
	if (&Message{}).IsReply() || (*Message)(nil).IsForwarded() {
		t.Fatal("零值 / nil 应为 false")
	}
	users := map[int64]*User{7: {ID: 7, FirstName: "Ada"}}
	msg := &Message{SenderID: 7}
	if got := msg.SenderName(users); got != "Ada" {
		t.Fatalf("SenderName: %q", got)
	}
	if (&Message{SenderID: 8}).SenderName(users) != "" || (&Message{}).SenderName(nil) != "" {
		t.Fatal("查不到应返回空串")
	}
}

func TestModelBeforeMsg(t *testing.T) {
	a := &Message{ID: 1, Date: 100}
	b := &Message{ID: 2, Date: 100}
	c := &Message{ID: 3, Date: 99}
	if !BeforeMsg(c, a) || !BeforeMsg(a, b) || BeforeMsg(b, a) || BeforeMsg(nil, a) {
		t.Fatal("BeforeMsg 应按 (Date, ID) 升序")
	}
}

func TestModelUser(t *testing.T) {
	u := &User{ID: 7, FirstName: "Ada", LastName: "Lovelace", Username: "ada", Phone: "+8613800001234"}
	if got := u.DisplayName(); got != "Ada Lovelace" {
		t.Fatalf("DisplayName: %q", got)
	}
	if got := u.Handle(); got != "@ada" {
		t.Fatalf("Handle: %q", got)
	}
	if got := u.Initial(); got != "A" {
		t.Fatalf("Initial: %q", got)
	}
	if got := u.MaskedPhone(); got != "+86 **** 1234" {
		t.Fatalf("MaskedPhone: %q", got)
	}
	if !u.IsSelf() == true && u.Self {
		t.Fatal("IsSelf 应读 Self 字段")
	}
	self := &User{ID: 1, Self: true}
	if !self.IsSelf() {
		t.Fatal("IsSelf true")
	}
	now := time.Unix(1000, 0)
	online := &User{ID: 2, OnlineAt: 2000}
	if !online.IsOnlineAt(now) || (&User{ID: 3}).IsOnlineAt(now) {
		t.Fatal("IsOnlineAt 应比较 OnlineAt 与 now")
	}
	// 名字为空回退 @username，再回退手机号末位。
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
	if (&User{ID: 9, FirstName: "X"}).AvatarColor() == 0 {
		t.Fatal("AvatarColor 不应为 0")
	}
	if (*User)(nil).DisplayName() != "" || (*User)(nil).Handle() != "" {
		t.Fatal("nil User 方法应安全返回零值")
	}
}

func TestModelKindValuesMatchView(t *testing.T) {
	// Kind 取值必须与 view.MessageKind 一致（投影时直接强转），这里锁死关键值。
	want := map[MessageKind]string{
		KindText: "text", KindPhoto: "photo", KindVoice: "voice", KindVideoNote: "video_note",
		KindGIF: "gif", KindOther: "other", KindLink: "link",
	}
	for k, w := range want {
		if string(k) != w {
			t.Fatalf("Kind %q 期望 %q", k, w)
		}
	}
}
