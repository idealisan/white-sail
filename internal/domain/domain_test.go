package domain

import (
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	cases := []struct {
		name string
		m    *Message
		want string
	}{
		{"nil", nil, ""},
		{"纯文本", &Message{Text: "  你好  世界 ", Kind: KindText}, "你好 世界"},
		{"图片", &Message{Kind: KindPhoto}, "[图片]"},
		{"caption", &Message{Text: "周末爬山", Kind: KindPhoto}, "周末爬山"},
		{"语音", &Message{Kind: KindVoice}, "[语音]"},
		{"未知类型无文案", &Message{Kind: MessageKind("mystery")}, ""},
	}
	for _, c := range cases {
		if got := c.m.Summary(); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestKindLabel(t *testing.T) {
	cases := []struct {
		kind MessageKind
		want string
	}{
		{KindText, ""},
		{KindPhoto, "[图片]"},
		{KindVideo, "[视频]"},
		{KindVideoNote, "[视频消息]"},
		{KindAudio, "[音频]"},
		{KindVoice, "[语音]"},
		{KindSticker, "[贴纸]"},
		{KindGIF, "[动图]"},
		{KindFile, "[文件]"},
		{KindLink, "[链接]"},
		{KindLocation, "[位置]"},
		{KindContact, "[联系人]"},
		{KindPoll, "[投票]"},
		{KindDice, "[骰子]"},
		{KindGame, "[游戏]"},
		{KindStory, "[故事]"},
		{KindOther, "[附件]"},
	}
	for _, c := range cases {
		m := &Message{Kind: c.kind}
		if got := m.Label(); got != c.want {
			t.Errorf("kind=%q: got %q want %q", c.kind, got, c.want)
		}
	}
}

func TestSenderName(t *testing.T) {
	users := map[int64]*User{7: {ID: 7, FirstName: "张", LastName: "三"}}
	m := &Message{SenderID: 7}
	if got := m.SenderName(users); got != "张 三" {
		t.Errorf("SenderName=%q want 张 三", got)
	}
	if got := (&Message{SenderID: 8}).SenderName(users); got != "" {
		t.Errorf("未知发送者应为空: %q", got)
	}
}

func TestTimeLabels(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 12, 4, 13, 0, 0, 0, loc)
	today := &Message{Date: now.Add(-30 * time.Minute).Unix()}
	if got := today.ChatTimeLabel(now, loc); got != "12:30" {
		t.Errorf("today: %q", got)
	}
	yesterday := &Message{Date: now.AddDate(0, 0, -1).Unix()}
	if got := yesterday.ChatTimeLabel(now, loc); got != "昨天" {
		t.Errorf("yesterday: %q", got)
	}
	if got := today.TimeLabel(loc); got != "12:30" {
		t.Errorf("TimeLabel: %q", got)
	}
	if got := TodayKey(now, loc); got != "2026-12-04" {
		t.Errorf("TodayKey: %q", got)
	}
}

func TestChatTitle(t *testing.T) {
	if got := ChatTitle("  合成群  ", 7); got != "合成群" {
		t.Errorf("ChatTitle=%q", got)
	}
	if got := ChatTitle("  ", 7); got != "会话 7" {
		t.Errorf("ChatTitle兜底=%q", got)
	}
}

func TestBeforeMsg(t *testing.T) {
	a := &Message{ID: 2, Date: 100}
	b := &Message{ID: 1, Date: 100}
	if !BeforeMsg(b, a) {
		t.Error("同秒按 ID 升序")
	}
	c := &Message{ID: 1, Date: 99}
	if !BeforeMsg(c, a) {
		t.Error("按 Date 升序")
	}
}

func TestUserHelpers(t *testing.T) {
	u := &User{ID: 1, FirstName: "张", LastName: "三", Username: "zhangsan", Phone: "+8613800001234", Self: true}
	if got := u.DisplayName(); got != "张 三" {
		t.Errorf("DisplayName=%q", got)
	}
	if got := u.Initial(); got != "张" {
		t.Errorf("Initial=%q", got)
	}
	if got := u.Handle(); got != "@zhangsan" {
		t.Errorf("Handle=%q", got)
	}
	if !u.IsSelf() {
		t.Error("IsSelf")
	}
	if got := u.MaskedPhone(); got != "+86 **** 1234" {
		t.Errorf("MaskedPhone=%q", got)
	}
}
