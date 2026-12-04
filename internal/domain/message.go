package domain

import (
	"hash/fnv"
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

// Summary 生成会话列表摘要：正文压缩空白后展示；纯媒体走 Label。
// 唯一真相：任何地方要显示会话摘要都必须调本函数，不得手填。
func Summary(m *tg.Message) string {
	if m == nil {
		return ""
	}
	text := strings.Join(strings.Fields(m.Message), " ")
	if text != "" {
		return text
	}
	return Label(m)
}

// Label 返回方括号媒体标签，如 "[图片]" / "[语音]"；纯文本或未知返回空串。
func Label(m *tg.Message) string {
	if m == nil {
		return ""
	}
	k := Kind(m.Media)
	return kindLabel(k)
}

// kindLabel 把媒体种类转成中文方括号摘要。
func kindLabel(k string) string {
	switch k {
	case "photo":
		return "[图片]"
	case "video":
		return "[视频]"
	case "video_note":
		return "[视频消息]"
	case "voice":
		return "[语音]"
	case "audio":
		return "[音频]"
	case "sticker":
		return "[贴纸]"
	case "gif":
		return "[动图]"
	case "file":
		return "[文件]"
	case "link":
		return "[链接]"
	case "location":
		return "[位置]"
	case "contact":
		return "[联系人]"
	case "poll":
		return "[投票]"
	case "dice":
		return "[骰子]"
	case "game":
		return "[游戏]"
	case "story":
		return "[故事]"
	case "other":
		return "[附件]"
	default:
		return ""
	}
}

// TimeLabel 返回 "15:04"。
func TimeLabel(m *tg.Message, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(int64(m.Date), 0).In(loc).Format("15:04")
}

// ChatTimeLabel 返回 "15:04" / "昨天" / "01-02" / "2006-01-02"。
func ChatTimeLabel(m *tg.Message, now time.Time, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	d := time.Unix(int64(m.Date), 0).In(loc)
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
func DayKey(m *tg.Message, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(int64(m.Date), 0).In(loc).Format("2006-01-02")
}

// DayLabel 返回悬浮日期胶囊文案："2026年12月3日"；今年内省略年份更简洁？保留完整年月日。
func DayLabel(m *tg.Message, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	d := time.Unix(int64(m.Date), 0).In(loc)
	return d.Format("2006年1月2日")
}

// TodayKey 返回 now 当天的日期键。
func TodayKey(now time.Time, loc *time.Location) string {
	return now.In(loc).Format("2006-01-02")
}

// DateKey 返回 "2006-01-02"，用于日期分隔行判定。
func DateKey(m *tg.Message, loc *time.Location) string {
	if m == nil || m.Date <= 0 {
		return ""
	}
	return time.Unix(int64(m.Date), 0).In(loc).Format("2006-01-02")
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// SenderID 返回 FromID 中的用户 ID；非用户（匿名管理员 / 频道帖）返回 0。
func SenderID(m *tg.Message) int64 {
	if m == nil {
		return 0
	}
	if p, ok := m.FromID.(*tg.PeerUser); ok {
		return p.UserID
	}
	return 0
}

// ChatID 返回 PeerID 中的会话 ID；无法识别返回 0。
func ChatID(m *tg.Message) int64 {
	if m == nil {
		return 0
	}
	switch p := m.PeerID.(type) {
	case *tg.PeerUser:
		return p.UserID
	case *tg.PeerChat:
		return p.ChatID
	case *tg.PeerChannel:
		return p.ChannelID
	}
	return 0
}

// SenderName 解析发送者名称：FromID 是用户时查 users，查不到返回空串。
func SenderName(m *tg.Message, users map[int64]*tg.User) string {
	id := SenderID(m)
	if id == 0 || users == nil {
		return ""
	}
	if u := users[id]; u != nil {
		return DisplayName(u)
	}
	return ""
}

// Before 是消息排序谓词：(Date, ID) 字典序升序。
func Before(a, b *tg.Message) bool {
	if a == nil || b == nil {
		return a != nil
	}
	if a.Date != b.Date {
		return a.Date < b.Date
	}
	return a.ID < b.ID
}

// IsEdited / IsReply / IsForwarded / IsPost 是消息布尔判断。
func IsEdited(m *tg.Message) bool {
	if m == nil {
		return false
	}
	_, ok := m.GetEditDate()
	return ok
}

func IsReply(m *tg.Message) bool {
	if m == nil {
		return false
	}
	_, ok := m.GetReplyTo()
	return ok
}

func IsForwarded(m *tg.Message) bool {
	if m == nil {
		return false
	}
	_, ok := m.GetFwdFrom()
	return ok
}

func IsPost(m *tg.Message) bool {
	return m != nil && m.Post
}

// AvatarColor 按标题与 ID 的 FNV 哈希生成确定性浅色（0xRRGGBB）。
func AvatarColor(title string, id int64) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(title + "#" + itoa(id)))
	v := h.Sum32()
	r := 0x80 + int((v>>16)&0x7f)
	g := 0x80 + int((v>>8)&0x7f)
	b := 0x80 + int(v&0x7f)
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
