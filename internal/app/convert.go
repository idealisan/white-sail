package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// maskSecret 只保留前 4 后 4 位，用于 UI 回显 api_hash；短值全部遮蔽。
func maskSecret(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return strings.Repeat("*", len(s))
	}
	return s[:4] + "…" + s[len(s)-4:]
}

// selectedProxy 返回启用状态下被选中的代理条目。
func selectedProxy(s domain.Settings) (domain.ProxyEntry, bool) {
	if !s.ProxyEnabled {
		return domain.ProxyEntry{}, false
	}
	for _, entry := range s.ProxyList {
		if entry.Selected {
			return entry, true
		}
	}
	return domain.ProxyEntry{}, false
}

// proxyResolverLabel 描述交给 telegram 包的 resolver 选择意图。
func proxyResolverLabel(s domain.Settings) string {
	entry, ok := selectedProxy(s)
	if !ok {
		return "env_or_direct"
	}
	switch strings.ToLower(strings.TrimSpace(entry.Type)) {
	case "socks5":
		return "explicit_socks5"
	case "http":
		return "explicit_http"
	default:
		return "invalid"
	}
}

// proxyLogAttrs 返回可安全写日志的代理上下文：地址与端口可记录，
// 用户名只记录是否设置，密码绝不出现。
func proxyLogAttrs(s domain.Settings) []any {
	entry, ok := selectedProxy(s)
	if !ok {
		return []any{"proxy_enabled", false}
	}
	attrs := []any{"proxy_enabled", true, "proxy_type", entry.Type}
	if entry.Addr != "" {
		attrs = append(attrs, "proxy_addr", entry.Addr+":"+entry.Port)
	}
	return append(attrs, "proxy_user_set", entry.User != "", "proxy_pass_set", entry.Pass != "")
}

func maskPhone(phone string) string {
	s := strings.TrimSpace(phone)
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

func initial(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return "?"
	}
	for _, r := range s {
		return string(r)
	}
	return "?"
}

// avatarColor 用标题与 ID 的 FNV 哈希生成确定性浅色，不依赖随机源。
func avatarColor(title string, id int64) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(fmt.Sprintf("%s#%d", title, id)))
	v := h.Sum32()
	r := 0x80 + int((v>>16)&0x7f)
	g := 0x80 + int((v>>8)&0x7f)
	b := 0x80 + int(v&0x7f)
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func statusFromDomain(s domain.MessageStatus) view.MessageStatus {
	switch s {
	case domain.MessageSending:
		return view.MessageSending
	case domain.MessageRead:
		return view.MessageRead
	case domain.MessageFailed:
		return view.MessageFailed
	default:
		return view.MessageSent
	}
}

// viewKindFromDomain 把领域层内容类型映射为视图层类型（018-B / docs/019 §7）。
// 领域层零值（纯文本）映射为 view.KindText，渲染层同时兼容 "" 零值。
func viewKindFromDomain(k domain.MessageKind) view.MessageKind {
	switch k {
	case domain.MessageKindPhoto:
		return view.KindPhoto
	case domain.MessageKindAudio:
		return view.KindAudio
	case domain.MessageKindVoice:
		return view.KindVoice
	case domain.MessageKindVideo:
		return view.KindVideo
	case domain.MessageKindVideoNote:
		return view.KindVideoNote
	case domain.MessageKindFile:
		return view.KindFile
	case domain.MessageKindLink:
		return view.KindLink
	case domain.MessageKindSticker:
		return view.KindSticker
	case domain.MessageKindGIF:
		return view.KindGIF
	case domain.MessageKindLocation:
		return view.KindLocation
	case domain.MessageKindContact:
		return view.KindContact
	case domain.MessageKindPoll:
		return view.KindPoll
	case domain.MessageKindDice:
		return view.KindDice
	case domain.MessageKindGame:
		return view.KindGame
	case domain.MessageKindStory:
		return view.KindStory
	case domain.MessageKindOther:
		return view.KindOther
	default:
		return view.KindText
	}
}

// viewMediaFromDomain 拷贝富媒体元数据到视图层（018-B），nil 原样返回。
func viewMediaFromDomain(m *domain.MessageMedia) *view.MessageMedia {
	if m == nil {
		return nil
	}
	return &view.MessageMedia{
		FileName:    m.FileName,
		MimeType:    m.MimeType,
		SizeBytes:   m.SizeBytes,
		DurationSec: m.DurationSec,
		Width:       m.Width,
		Height:      m.Height,
		URL:         m.URL,
		Title:       m.Title,
		Description: m.Description,
		ThumbHint:   m.ThumbHint,
	}
}

func timeLabel(date int64) string {
	if date <= 0 {
		return ""
	}
	return time.Unix(date, 0).Format("15:04")
}

func chatTimeLabel(date int64, now time.Time) string {
	if date <= 0 {
		return ""
	}
	d := time.Unix(date, 0)
	if sameDay(date, now.Unix()) {
		return d.Format("15:04")
	}
	if sameDay(date, now.AddDate(0, 0, -1).Unix()) {
		return "昨天"
	}
	if d.Year() == now.Year() {
		return d.Format("01-02")
	}
	return d.Format("2006-01-02")
}

func dateLabel(date, previous int64) string {
	if date <= 0 || sameDay(date, previous) {
		return ""
	}
	return chatTimeLabel(date, time.Now())
}

func sameDay(a, b int64) bool {
	if a <= 0 || b <= 0 {
		return false
	}
	ta, tb := time.Unix(a, 0), time.Unix(b, 0)
	return ta.Year() == tb.Year() && ta.YearDay() == tb.YearDay()
}

func (a *App) chatRowFromDomain(c domain.Chat, last domain.Message, now time.Time) view.ChatRow {
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = fmt.Sprintf("会话 %d", c.ID)
	}
	stamp := c.SortKey
	text := messageSummary(last)
	if text != "" && last.Date > 0 {
		stamp = last.Date
	}
	return view.ChatRow{
		ID:          c.ID,
		Title:       title,
		Initial:     initial(title),
		AvatarColor: avatarColor(title, c.ID),
		AvatarPath:  a.avatarPathFor(c.ID),
		LastMessage: text,
		TimeLabel:   chatTimeLabel(stamp, now),
		UnreadCount: c.UnreadCount,
		IsGroup:     c.Type != domain.ChatPrivate,
		Muted:       c.Muted,
		Pinned:      c.Pinned,
	}
}

// contactRowFromDomain 把私聊会话转换为联系人行，不包含任何消息内容。
func (a *App) contactRowFromDomain(c domain.Chat) view.ContactRow {
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = fmt.Sprintf("联系人 %d", c.ID)
	}
	return view.ContactRow{
		ID:          c.ID,
		Title:       title,
		Initial:     initial(title),
		AvatarColor: avatarColor(title, c.ID),
		AvatarPath:  a.avatarPathFor(c.ID),
		IsGroup:     c.Type != domain.ChatPrivate,
	}
}

// chatTitle 从已加载的会话列表中取标题，仅用于消息发送者占位名。
func (a *App) chatTitle(chatID int64) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, c := range a.allChats {
		if c.ID == chatID {
			if t := strings.TrimSpace(c.Title); t != "" {
				return t
			}
		}
	}
	return "对方"
}

func (a *App) messageRows(msgs []domain.Message) []view.MessageRow {
	rows := make([]view.MessageRow, 0, len(msgs))
	var previous int64
	for _, m := range msgs {
		name := "我"
		avatarPath := a.avatarPathFor(m.ChatID)
		if m.Outgoing {
			avatarPath = a.selfAvatarPath()
		} else {
			name = a.chatTitle(m.ChatID)
		}
		rows = append(rows, view.MessageRow{
			ID:         m.ID,
			ChatID:     m.ChatID,
			SenderID:   m.SenderID,
			SenderName: name,
			Text:       m.Text,
			AvatarPath: avatarPath,
			TimeLabel:  timeLabel(m.Date),
			Outgoing:   m.Outgoing,
			Status:     statusFromDomain(m.Status),
			Kind:       viewKindFromDomain(m.Kind),   // 018-B：内容类型
			Media:      viewMediaFromDomain(m.Media), // 018-B：富媒体元数据，纯文本为 nil
			DateLabel:  dateLabel(m.Date, previous),
		})
		previous = m.Date
	}
	return rows
}

// messageSummary 生成会话列表摘要：有文本（含 caption）就压缩空白后展示，
// 纯媒体则用方括号类型占位。
func messageSummary(m domain.Message) string {
	text := strings.Join(strings.Fields(m.Text), " ")
	if text != "" {
		return text
	}
	return mediaLabel(m.Kind)
}

// mediaLabel 把内容类型转成中文方括号摘要；纯文本 / 未知类型返回空串。
func mediaLabel(k domain.MessageKind) string {
	switch k {
	case domain.MessageKindPhoto:
		return "[图片]"
	case domain.MessageKindVideo:
		return "[视频]"
	case domain.MessageKindVideoNote:
		return "[视频消息]"
	case domain.MessageKindVoice:
		return "[语音]"
	case domain.MessageKindAudio:
		return "[音频]"
	case domain.MessageKindSticker:
		return "[贴纸]"
	case domain.MessageKindGIF:
		return "[动图]"
	case domain.MessageKindFile:
		return "[文件]"
	case domain.MessageKindLink:
		return "[链接]"
	case domain.MessageKindLocation:
		return "[位置]"
	case domain.MessageKindContact:
		return "[联系人]"
	case domain.MessageKindPoll:
		return "[投票]"
	case domain.MessageKindDice:
		return "[骰子]"
	case domain.MessageKindGame:
		return "[游戏]"
	case domain.MessageKindStory:
		return "[故事]"
	case domain.MessageKindOther:
		return "[附件]"
	default:
		return ""
	}
}

// appendUnique 把 msgs 中未出现的消息追加到 dst；非正数 ID（乐观消息）由调用方单独管理。
func appendUnique(dst []domain.Message, msgs ...domain.Message) []domain.Message {
	seen := make(map[int64]bool, len(dst)+len(msgs))
	for _, m := range dst {
		seen[m.ID] = true
	}
	for _, m := range msgs {
		if m.ID <= 0 || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		dst = append(dst, m)
	}
	return dst
}

// viewCodeDelivery 把协议层渠道映射为视图层渠道（009）。
func viewCodeDelivery(delivery telegram.CodeDelivery) view.CodeDelivery {
	switch delivery {
	case telegram.CodeDeliveryApp:
		return view.CodeDeliveryApp
	case telegram.CodeDeliverySMS:
		return view.CodeDeliverySMS
	case telegram.CodeDeliveryCall:
		return view.CodeDeliveryCall
	case telegram.CodeDeliveryFlashCall:
		return view.CodeDeliveryFlashCall
	case telegram.CodeDeliveryMissedCall:
		return view.CodeDeliveryMissedCall
	case telegram.CodeDeliveryEmail:
		return view.CodeDeliveryEmail
	case telegram.CodeDeliveryFragment:
		return view.CodeDeliveryFragment
	case telegram.CodeDeliveryFirebase:
		return view.CodeDeliveryFirebase
	case telegram.CodeDeliverySMSWord:
		return view.CodeDeliverySMSWord
	case telegram.CodeDeliverySMSPhrase:
		return view.CodeDeliverySMSPhrase
	default:
		return view.CodeDeliveryUnknown
	}
}

// codeHint 按实际下发渠道生成提示文案（009）。手机号只使用脱敏值。
func codeHint(delivery view.CodeDelivery, maskedPhone string) string {
	switch delivery {
	case view.CodeDeliveryApp:
		return "渠道：Telegram 客户端消息。验证码已发送到你其他已登录的 Telegram 客户端，请在那台设备上查看。"
	case view.CodeDeliverySMS:
		return "渠道：短信。验证码已通过短信发送至 " + maskedPhone + "，请查看短信。"
	case view.CodeDeliveryCall:
		return "渠道：语音电话。验证码将通过电话语音告知，请注意接听。"
	case view.CodeDeliveryFlashCall:
		return "渠道：自动挂断来电。请查看来电号码以获取验证码。"
	case view.CodeDeliveryMissedCall:
		return "渠道：未接来电。请查看未接来电，来电号码末尾几位即为验证码。"
	case view.CodeDeliveryEmail:
		return "渠道：登录邮箱。验证码已发送至你的登录邮箱，请查收。"
	case view.CodeDeliveryFragment:
		return "渠道：Fragment。验证码已通过 Fragment 发送，请到 Fragment 平台查看。"
	case view.CodeDeliveryFirebase:
		return "渠道：短信。验证码将通过短信发送，请稍候。"
	case view.CodeDeliverySMSWord:
		return "渠道：短信单词。验证码已通过短信发送，形式为一个单词，请按提示输入。"
	case view.CodeDeliverySMSPhrase:
		return "渠道：短信短语。验证码已通过短信发送，形式为一个短语，请按提示输入。"
	default:
		return "渠道未确认。验证码已发送，请查看你的 Telegram 客户端或短信。"
	}
}
