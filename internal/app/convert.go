package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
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

func chatRowFromDomain(c domain.Chat, last domain.Message, now time.Time) view.ChatRow {
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = fmt.Sprintf("会话 %d", c.ID)
	}
	stamp := c.SortKey
	text := ""
	if last.Text != "" {
		text = last.Text
		if last.Date > 0 {
			stamp = last.Date
		}
	}
	return view.ChatRow{
		ID:          c.ID,
		Title:       title,
		Initial:     initial(title),
		AvatarColor: avatarColor(title, c.ID),
		LastMessage: text,
		TimeLabel:   chatTimeLabel(stamp, now),
		UnreadCount: c.UnreadCount,
		IsGroup:     c.Type != domain.ChatPrivate,
		Muted:       c.Muted,
		Pinned:      c.Pinned,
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
		if !m.Outgoing {
			name = a.chatTitle(m.ChatID)
		}
		rows = append(rows, view.MessageRow{
			ID:         m.ID,
			ChatID:     m.ChatID,
			SenderID:   m.SenderID,
			SenderName: name,
			Text:       m.Text,
			TimeLabel:  timeLabel(m.Date),
			Outgoing:   m.Outgoing,
			Status:     statusFromDomain(m.Status),
			DateLabel:  dateLabel(m.Date, previous),
		})
		previous = m.Date
	}
	return rows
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
