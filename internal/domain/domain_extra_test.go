package domain

import (
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

var testLoc = time.FixedZone("CST", 8*3600)

func TestDayKeysAndLabels(t *testing.T) {
	m := &tg.Message{Date: int(time.Date(2026, 12, 3, 10, 30, 0, 0, testLoc).Unix())}
	if got := DayKey(m, testLoc); got != "2026-12-03" {
		t.Fatalf("DayKey: %q", got)
	}
	if got := DateKey(m, testLoc); got != "2026-12-03" {
		t.Fatalf("DateKey: %q", got)
	}
	if got := DayLabel(m, testLoc); got != "2026年12月3日" {
		t.Fatalf("DayLabel: %q", got)
	}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, testLoc)
	if got := TodayKey(now, testLoc); got != "2026-12-07" {
		t.Fatalf("TodayKey: %q", got)
	}
	if DayKey(nil, testLoc) != "" || DayLabel(nil, testLoc) != "" || DateKey(nil, testLoc) != "" {
		t.Fatal("nil 消息应返回空串")
	}
	if DayKey(&tg.Message{}, testLoc) != "" {
		t.Fatal("Date<=0 应返回空串")
	}
}

func TestChatTimeLabelFormats(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, testLoc)
	sameDay := &tg.Message{Date: int(time.Date(2026, 12, 7, 8, 5, 0, 0, testLoc).Unix())}
	if got := ChatTimeLabel(sameDay, now, testLoc); got != "08:05" {
		t.Fatalf("今天应显示 15:04 格式: %q", got)
	}
	yesterday := &tg.Message{Date: int(time.Date(2026, 12, 6, 23, 59, 0, 0, testLoc).Unix())}
	if got := ChatTimeLabel(yesterday, now, testLoc); got != "昨天" {
		t.Fatalf("昨天: %q", got)
	}
	thisYear := &tg.Message{Date: int(time.Date(2026, 3, 2, 10, 0, 0, 0, testLoc).Unix())}
	if got := ChatTimeLabel(thisYear, now, testLoc); got != "03-02" {
		t.Fatalf("今年: %q", got)
	}
	lastYear := &tg.Message{Date: int(time.Date(2025, 12, 31, 10, 0, 0, 0, testLoc).Unix())}
	if got := ChatTimeLabel(lastYear, now, testLoc); got != "2025-12-31" {
		t.Fatalf("往年: %q", got)
	}
	if ChatTimeLabel(nil, now, testLoc) != "" || ChatTimeLabel(&tg.Message{}, now, testLoc) != "" {
		t.Fatal("nil / Date<=0 应返回空串")
	}
}

func TestMessageBoolFlags(t *testing.T) {
	m := &tg.Message{}
	m.SetEditDate(100)
	if !IsEdited(m) {
		t.Fatal("SetEditDate 后 IsEdited 应为 true")
	}
	m.SetReplyTo(&tg.MessageReplyHeader{})
	if !IsReply(m) {
		t.Fatal("SetReplyTo 后 IsReply 应为 true")
	}
	m.SetFwdFrom(tg.MessageFwdHeader{})
	if !IsForwarded(m) {
		t.Fatal("SetFwdFrom 后 IsForwarded 应为 true")
	}
	post := &tg.Message{Post: true}
	if !IsPost(post) || IsPost(&tg.Message{}) || IsPost(nil) {
		t.Fatal("IsPost")
	}
	if IsEdited(nil) || IsReply(nil) || IsForwarded(nil) {
		t.Fatal("nil 应全 false")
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
	for _, v := range []int64{0, 1, -1, 42, -987654321, 9223372036854775807} {
		if got := itoa(v); got != itoa(v) {
			t.Fatal("不确定")
		}
	}
	if itoa(0) != "0" || itoa(-42) != "-42" || itoa(123) != "123" {
		t.Fatal("itoa 基本用例")
	}
}

func TestChatClassHelpers(t *testing.T) {
	if Title(nil) != "" {
		t.Fatal("nil chat 标题应为空")
	}
	if got := Title(&tg.Chat{Title: "  群名  "}); got != "群名" {
		t.Fatalf("Title 应 trim: %q", got)
	}
	if got := Title(&tg.Channel{Title: "频道"}); got != "频道" {
		t.Fatalf("Channel Title: %q", got)
	}
	if ChatIDOf(nil) != 0 || ChatIDOf(&tg.Chat{ID: 5}) != 5 || ChatIDOf(&tg.Channel{ID: 6}) != 6 {
		t.Fatal("ChatIDOf")
	}
	if !IsChannel(&tg.Channel{Broadcast: true}) || IsChannel(&tg.Channel{Broadcast: true, Megagroup: true}) || IsChannel(&tg.Chat{}) {
		t.Fatal("IsChannel")
	}
	if !IsGroup(&tg.Chat{}) || !IsGroup(&tg.Channel{Megagroup: true}) || IsGroup(&tg.Channel{}) {
		t.Fatal("IsGroup")
	}
	if !IsPrivateChat(&tg.InputPeerUser{}) || IsPrivateChat(&tg.InputPeerChat{}) || IsPrivateChat(nil) {
		t.Fatal("IsPrivateChat")
	}
	if CanPost(&tg.Channel{Broadcast: true}) || !CanPost(&tg.Channel{Megagroup: true}) || !CanPost(&tg.Chat{}) || CanPost(nil) {
		t.Fatal("CanPost")
	}
	if ChatTitle("  标题 ", 1) != "标题" || ChatTitle("", 42) != "会话 42" {
		t.Fatal("ChatTitle")
	}
	now := time.Unix(1000, 0)
	if !Muted(2000, now) || Muted(500, now) || Muted(1000, now) {
		t.Fatal("Muted")
	}
}

func TestMediaDimensions(t *testing.T) {
	photo := &tg.MessageMediaPhoto{Photo: &tg.Photo{Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{W: 100, H: 50},
		&tg.PhotoSizeProgressive{W: 640, H: 480},
		&tg.PhotoCachedSize{W: 10, H: 10}, // 不支持的类型应跳过
	}}}
	if w, h := Dimensions(photo); w != 640 || h != 480 {
		t.Fatalf("应取最大面积尺寸: %dx%d", w, h)
	}
	if r := AspectRatio(photo); r < 1.33 || r > 1.34 {
		t.Fatalf("宽高比: %f", r)
	}
	if got := ThumbHint(photo); got != "640×480" {
		t.Fatalf("ThumbHint: %q", got)
	}
	video := &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeVideo{W: 320, H: 240},
	}}}
	if w, h := Dimensions(video); w != 320 || h != 240 {
		t.Fatalf("视频尺寸: %dx%d", w, h)
	}
	img := &tg.MessageMediaDocument{Document: &tg.Document{Attributes: []tg.DocumentAttributeClass{
		&tg.DocumentAttributeImageSize{W: 200, H: 100},
	}}}
	if w, h := Dimensions(img); w != 200 || h != 100 {
		t.Fatalf("图片尺寸: %dx%d", w, h)
	}
	// 未知类型返回零值。
	if w, h := Dimensions(&tg.MessageMediaPoll{}); w != 0 || h != 0 {
		t.Fatal("未知媒体应 (0,0)")
	}
	if AspectRatio(&tg.MessageMediaPoll{}) != 0 || ThumbHint(&tg.MessageMediaPoll{}) != "" {
		t.Fatal("未知媒体 ratio/hint 应为 0/空串")
	}
	if w, h := Dimensions(&tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}); w != 0 || h != 0 {
		t.Fatal("PhotoEmpty 应 (0,0)")
	}
	if w, h := Dimensions(&tg.MessageMediaDocument{}); w != 0 || h != 0 {
		t.Fatal("无 Document 应 (0,0)")
	}
}

func TestDocumentKindVariants(t *testing.T) {
	doc := func(attrs ...tg.DocumentAttributeClass) tg.MessageMediaClass {
		return &tg.MessageMediaDocument{Document: &tg.Document{Attributes: attrs}}
	}
	if k := Kind(doc(&tg.DocumentAttributeSticker{})); k != "sticker" {
		t.Fatalf("sticker: %q", k)
	}
	if k := Kind(doc(&tg.DocumentAttributeAnimated{})); k != "gif" {
		t.Fatalf("gif: %q", k)
	}
	if k := Kind(doc(&tg.DocumentAttributeAudio{Voice: true})); k != "voice" {
		t.Fatalf("voice: %q", k)
	}
	if k := Kind(doc(&tg.DocumentAttributeAudio{})); k != "audio" {
		t.Fatalf("audio: %q", k)
	}
	if k := Kind(doc(&tg.DocumentAttributeVideo{RoundMessage: true})); k != "video_note" {
		t.Fatalf("video_note: %q", k)
	}
	if k := Kind(doc(&tg.DocumentAttributeVideo{})); k != "video" {
		t.Fatalf("video: %q", k)
	}
	if k := Kind(doc()); k != "file" {
		t.Fatalf("默认 file: %q", k)
	}
	if k := Kind(&tg.MessageMediaDocument{Document: &tg.Document{}, Voice: true}); k != "voice" {
		t.Fatalf("顶层 Voice 标记: %q", k)
	}
	if k := Kind(&tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}); k != "other" {
		t.Fatalf("DocumentEmpty: %q", k)
	}
	if k := Kind(&tg.MessageMediaGeo{}); k != "location" {
		t.Fatalf("geo: %q", k)
	}
	if k := Kind(&tg.MessageMediaContact{}); k != "contact" {
		t.Fatalf("contact: %q", k)
	}
	if k := Kind(&tg.MessageMediaDice{}); k != "dice" {
		t.Fatalf("dice: %q", k)
	}
	if k := Kind(&tg.MessageMediaGame{}); k != "game" {
		t.Fatalf("game: %q", k)
	}
	if k := Kind(&tg.MessageMediaStory{}); k != "story" {
		t.Fatalf("story: %q", k)
	}
	if k := Kind(&tg.MessageMediaWebPage{}); k != "link" {
		t.Fatalf("link: %q", k)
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

func TestUserOnlineAndAvatarColor(t *testing.T) {
	now := time.Unix(1000, 0)
	if IsOnline(nil, now) {
		t.Fatal("nil 用户不在线")
	}
	u := &tg.User{ID: 1}
	if IsOnline(u, now) {
		t.Fatal("无 status 不在线")
	}
	u.SetStatus(&tg.UserStatusOnline{Expires: 2000})
	if !IsOnline(u, now) {
		t.Fatal("expires 未过期应在线")
	}
	u.SetStatus(&tg.UserStatusOnline{Expires: 500})
	if IsOnline(u, now) {
		t.Fatal("已过期应不在线")
	}
	u.SetStatus(&tg.UserStatusOffline{WasOnline: 900})
	if IsOnline(u, now) {
		t.Fatal("offline 状态不在线")
	}
	if UserAvatarColor(nil) != AvatarColor("", 0) {
		t.Fatal("nil user 应等于 AvatarColor(\"\",0)")
	}
	if UserAvatarColor(&tg.User{ID: 7, FirstName: "A"}) != AvatarColor("A", 7) {
		t.Fatal("UserAvatarColor 应等于 AvatarColor(DisplayName, ID)")
	}
}
