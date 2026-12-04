package domain

import (
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func msg(text string, media tg.MessageMediaClass, date int, from *tg.PeerUser) *tg.Message {
	m := &tg.Message{ID: 1, Message: text, Media: media, Date: date, PeerID: from}
	if from != nil {
		m.FromID = from
	}
	return m
}

func TestSummary(t *testing.T) {
	cases := []struct {
		name string
		m    *tg.Message
		want string
	}{
		{"nil", nil, ""},
		{"纯文本", msg("  你好  世界 ", nil, 100, nil), "你好 世界"},
		{"图片", msg("", &tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}, 100, nil), "[图片]"},
		{"caption", msg("周末爬山", &tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}, 100, nil), "周末爬山"},
		{"语音", msg("", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true}}}}, 100, nil), "[语音]"},
	}
	for _, c := range cases {
		if got := Summary(c.m); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestKind(t *testing.T) {
	cases := []struct {
		name  string
		media tg.MessageMediaClass
		want  string
	}{
		{"nil", nil, "text"},
		{"empty", &tg.MessageMediaEmpty{}, "text"},
		{"photo", &tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}, "photo"},
		{"webpage", &tg.MessageMediaWebPage{Webpage: &tg.WebPageEmpty{}}, "link"},
		{"geo", &tg.MessageMediaGeo{Geo: &tg.GeoPointEmpty{}}, "location"},
		{"contact", &tg.MessageMediaContact{}, "contact"},
		{"poll", &tg.MessageMediaPoll{}, "poll"},
		{"dice", &tg.MessageMediaDice{}, "dice"},
		{"sticker", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{}}}}, "sticker"},
		{"gif", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAnimated{}}}}, "gif"},
		{"audio", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{}}}}, "audio"},
		{"voice", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true}}}}, "voice"},
		{"video", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{}}}}, "video"},
		{"video_note", &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{RoundMessage: true}}}}, "video_note"},
	}
	for _, c := range cases {
		if got := Kind(c.media); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestSenderAndChatID(t *testing.T) {
	m := &tg.Message{
		ID: 5, Date: 1700000000,
		PeerID: &tg.PeerChat{ChatID: 100},
		FromID: &tg.PeerUser{UserID: 7},
	}
	if got := SenderID(m); got != 7 {
		t.Errorf("SenderID=%d want 7", got)
	}
	if got := ChatID(m); got != 100 {
		t.Errorf("ChatID=%d want 100", got)
	}
	users := map[int64]*tg.User{7: {ID: 7, FirstName: "张", LastName: "三"}}
	if got := SenderName(m, users); got != "张 三" {
		t.Errorf("SenderName=%q want 张 三", got)
	}
}

func TestTimeLabels(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 12, 4, 13, 0, 0, 0, loc)
	// 今天 12:30
	today := msg("", nil, int(now.Add(-30*time.Minute).Unix()), nil)
	if got := ChatTimeLabel(today, now, loc); got != "12:30" {
		t.Errorf("today: %q", got)
	}
	// 昨天
	yesterday := msg("", nil, int(now.AddDate(0, 0, -1).Unix()), nil)
	if got := ChatTimeLabel(yesterday, now, loc); got != "昨天" {
		t.Errorf("yesterday: %q", got)
	}
	if got := TimeLabel(today, loc); got != "12:30" {
		t.Errorf("TimeLabel: %q", got)
	}
}

func TestSummaryFromMediaKind(t *testing.T) {
	// AC：会话摘要必须来自最后一条消息的类型，纯媒体显示方括号标签。
	cases := []struct {
		media tg.MessageMediaClass
		want  string
	}{
		{&tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}, "[图片]"},
		{&tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{}}}}, "[视频]"},
		{&tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeAudio{Voice: true}}}}, "[语音]"},
		{&tg.MessageMediaWebPage{Webpage: &tg.WebPageEmpty{}}, "[链接]"},
	}
	for _, c := range cases {
		m := msg("", c.media, 100, nil)
		if got := Summary(m); got != c.want {
			t.Errorf("Summary(media=%T)=%q want %q", c.media, got, c.want)
		}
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

func TestBefore(t *testing.T) {
	a := &tg.Message{ID: 2, Date: 100}
	b := &tg.Message{ID: 1, Date: 100}
	if !Before(b, a) {
		t.Error("同秒按 ID 升序")
	}
	c := &tg.Message{ID: 1, Date: 99}
	if !Before(c, a) {
		t.Error("按 Date 升序")
	}
}

func TestUserHelpers(t *testing.T) {
	u := &tg.User{ID: 1, FirstName: "张", LastName: "三"}
	u.SetUsername("zhangsan")
	u.SetPhone("+8613800001234")
	u.SetSelf(true)
	if got := DisplayName(u); got != "张 三" {
		t.Errorf("DisplayName=%q", got)
	}
	if got := Initial(u); got != "张" {
		t.Errorf("Initial=%q", got)
	}
	if got := Handle(u); got != "@zhangsan" {
		t.Errorf("Handle=%q", got)
	}
	if !IsSelf(u) {
		t.Error("IsSelf")
	}
	if got := MaskedPhone(u); got != "+86 **** 1234" {
		t.Errorf("MaskedPhone=%q", got)
	}
}
