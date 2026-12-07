package domain

// 本文件是充血领域模型（docs/035 v2 D1）：领域对象自有类型、自带行为与不变量，
// 不依赖 gotd/td。tg 原始类型只在 internal/telegram 适配器边界转换一次。

import (
	"strings"
	"time"
)

// MessageKind 是消息种类，取值与 view.MessageKind 一致（投影时可直接强转）。
type MessageKind string

const (
	KindText      MessageKind = "text"
	KindPhoto     MessageKind = "photo"
	KindAudio     MessageKind = "audio"
	KindVoice     MessageKind = "voice"
	KindVideo     MessageKind = "video"
	KindVideoNote MessageKind = "video_note"
	KindFile      MessageKind = "file"
	KindLink      MessageKind = "link"
	KindSticker   MessageKind = "sticker"
	KindGIF       MessageKind = "gif"
	KindLocation  MessageKind = "location"
	KindContact   MessageKind = "contact"
	KindPoll      MessageKind = "poll"
	KindDice      MessageKind = "dice"
	KindGame      MessageKind = "game"
	KindStory     MessageKind = "story"
	KindOther     MessageKind = "other"
)

// MessageStatus 是消息发送状态（本地概念，Telegram 没有）。
type MessageStatus string

const (
	StatusSending MessageStatus = "sending"
	StatusSent    MessageStatus = "sent"
	StatusRead    MessageStatus = "read"
	StatusFailed  MessageStatus = "failed"
)

// MessageMedia 是媒体元数据的领域投影（只含展示所需字段）。
type MessageMedia struct {
	Width       int
	Height      int
	ThumbHint   string
	DurationSec int
	FileName    string
	MimeType    string
	SizeBytes   int64
	URL         string
	Title       string
	Description string
}

// Message 是充血消息实体：展示所需字段 + 行为。不变量：Date 为 Unix 秒，
// ReplyTo > 0 表示回复某条消息，ID <= 0 为本地乐观消息。
type Message struct {
	ID        int
	ChatID    int64
	SenderID  int64
	Text      string
	Kind      MessageKind
	Media     *MessageMedia
	Date      int64 // Unix 秒
	Out       bool
	Edited    bool
	Forwarded bool
	Post      bool
	ReplyTo   int64
	Status    MessageStatus
	// Raw 是消息的 TL 原始字节（适配器在边界生成），缓存 raw 列全保真存储用；
	// 领域行为不依赖它，可为空。
	Raw []byte
}

// Summary 生成会话列表摘要：正文压缩空白后展示；纯媒体走 Label。
// 唯一真相：任何地方要显示会话摘要都必须调本方法，不得手填。
func (m *Message) Summary() string {
	if m == nil {
		return ""
	}
	text := strings.Join(strings.Fields(m.Text), " ")
	if text != "" {
		return text
	}
	return m.Label()
}

// Label 返回方括号媒体标签，如 "[图片]" / "[语音]"；纯文本或未知返回空串。
// 复用既有 kindLabel（取值与 view 一致）。
func (m *Message) Label() string {
	if m == nil {
		return ""
	}
	return kindLabel(string(m.Kind))
}

// TimeLabel 返回 "15:04"。
func (m *Message) TimeLabel(loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(m.Date, 0).In(loc).Format("15:04")
}

// ChatTimeLabel 返回 "15:04" / "昨天" / "01-02" / "2006-01-02"。
func (m *Message) ChatTimeLabel(now time.Time, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	d := time.Unix(m.Date, 0).In(loc)
	n := now.In(loc)
	if sameDay(d, n) {
		return d.Format("15:04")
	}
	if sameDay(d, n.AddDate(0, 0, -1)) {
		return "昨天"
	}
	if d.Year() == n.Year() {
		return d.Format("01-02")
	}
	return d.Format("2006-01-02")
}

// DayKey 返回消息所在日期的键 "2006-01-02"（用于判断是否同一天）。
func (m *Message) DayKey(loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(m.Date, 0).In(loc).Format("2006-01-02")
}

// DayLabel 返回悬浮日期胶囊文案："2026年12月3日"。
func (m *Message) DayLabel(loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(m.Date, 0).In(loc).Format("2006年1月2日")
}

// DateKey 返回 "2006-01-02"，用于日期分隔行判定。
func (m *Message) DateKey(loc *time.Location) string {
	return m.DayKey(loc)
}

// IsReply / IsForwarded / IsPost 是消息布尔判断（字段即真相）。
func (m *Message) IsReply() bool     { return m != nil && m.ReplyTo > 0 }
func (m *Message) IsForwarded() bool { return m != nil && m.Forwarded }
func (m *Message) IsPost() bool      { return m != nil && m.Post }

// SenderName 解析发送者名称：查 users，查不到返回空串。
func (m *Message) SenderName(users map[int64]*User) string {
	if m == nil || m.SenderID == 0 || users == nil {
		return ""
	}
	if u := users[m.SenderID]; u != nil {
		return u.DisplayName()
	}
	return ""
}

// BeforeMsg 是充血 Message 的排序谓词：(Date, ID) 字典序升序。
// （既有 Before 操作 tg.Message，过渡期两者并存，tg 版随适配器改造清理。）
func BeforeMsg(a, b *Message) bool {
	if a == nil || b == nil {
		return a != nil
	}
	if a.Date != b.Date {
		return a.Date < b.Date
	}
	return a.ID < b.ID
}

// User 是充血用户实体。
type User struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
	Phone     string
	Self      bool
	// OnlineAt 为 Unix 秒，>0 表示该时刻在线（由适配器根据 status 计算）。
	OnlineAt int64
	// Raw 是用户的 TL 原始字节（适配器在边界生成），缓存全保真存储用；可为空。
	Raw []byte
}

// DisplayName 返回「名 姓」；都为空时回退 @username；再为空返回空串。
func (u *User) DisplayName() string {
	if u == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name != "" {
		return name
	}
	if h := u.Handle(); h != "" {
		return h
	}
	return ""
}

// Initial 返回显示名的首个字符；为空时回退手机号末位数字，再为空返回空串。
func (u *User) Initial() string {
	if u == nil {
		return ""
	}
	if name := u.DisplayName(); name != "" {
		for _, r := range name {
			return string(r)
		}
	}
	for i := len(u.Phone) - 1; i >= 0; i-- {
		if u.Phone[i] >= '0' && u.Phone[i] <= '9' {
			return string(u.Phone[i])
		}
	}
	return ""
}

// Handle 返回 "@username"；无用户名返回空串。
func (u *User) Handle() string {
	if u == nil || u.Username == "" {
		return ""
	}
	return "@" + u.Username
}

// IsSelf 判断是否当前登录账号。
func (u *User) IsSelf() bool { return u != nil && u.Self }

// MaskedPhone 返回脱敏手机号 "+86 **** 1234"；无号码返回空串。
func (u *User) MaskedPhone() string {
	if u == nil || u.Phone == "" {
		return ""
	}
	s := strings.TrimSpace(u.Phone)
	if len(s) < 8 {
		return "***"
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	suffix := digits
	if len(digits) > 4 {
		suffix = digits[len(digits)-4:]
	}
	return s[:3] + " **** " + suffix
}

// AvatarColor 按显示名与 ID 生成确定性浅色，返回 0xRRGGBB。
func (u *User) AvatarColor() uint32 {
	if u == nil {
		return AvatarColor("", 0)
	}
	return AvatarColor(u.DisplayName(), u.ID)
}

// IsOnlineAt 判断用户在 now 时刻是否在线。
func (u *User) IsOnlineAt(now time.Time) bool {
	return u != nil && u.OnlineAt > now.Unix()
}
