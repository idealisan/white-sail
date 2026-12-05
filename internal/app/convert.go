package app

import (
	"hash/fnv"
	"strings"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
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

// selectedProxy 返回启用状态下被选中的代理条目（委托 domain）。
func selectedProxy(s domain.Settings) (domain.ProxyEntry, bool) {
	return domain.SelectedProxy(s)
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

// statusToView 把本地消息状态投影到 view。乐观消息状态由 app 的 pending 承载。
func statusToView(s view.MessageStatus) view.MessageStatus {
	switch s {
	case view.MessageSending, view.MessageRead, view.MessageFailed:
		return s
	default:
		return view.MessageSent
	}
}

// kindToView 把 domain.Kind 的字符串投影到 view.MessageKind（两者取值一致）。
func kindToView(k string) view.MessageKind {
	switch k {
	case "photo":
		return view.KindPhoto
	case "audio":
		return view.KindAudio
	case "voice":
		return view.KindVoice
	case "video":
		return view.KindVideo
	case "video_note":
		return view.KindVideoNote
	case "file":
		return view.KindFile
	case "link":
		return view.KindLink
	case "sticker":
		return view.KindSticker
	case "gif":
		return view.KindGIF
	case "location":
		return view.KindLocation
	case "contact":
		return view.KindContact
	case "poll":
		return view.KindPoll
	case "dice":
		return view.KindDice
	case "game":
		return view.KindGame
	case "story":
		return view.KindStory
	case "other":
		return view.KindOther
	default:
		return view.KindText
	}
}

// viewMediaFromTG 从 tg.Message 的媒体投影到 view.MessageMedia（app 做 view 投影）。
func viewMediaFromTG(m *tg.Message) *view.MessageMedia {
	if m == nil {
		return nil
	}
	media := m.Media
	if media == nil {
		return nil
	}
	// 无展示内容的类型（Unsupported / Empty）返回 nil，走纯文本气泡。
	switch media.(type) {
	case *tg.MessageMediaEmpty, *tg.MessageMediaUnsupported:
		return nil
	}
	w, h := domain.Dimensions(media)
	out := &view.MessageMedia{ThumbHint: domain.ThumbHint(media), Width: w, Height: h}
	switch v := media.(type) {
	case *tg.MessageMediaDocument:
		if doc, ok := v.Document.(*tg.Document); ok {
			out.MimeType = doc.MimeType
			out.SizeBytes = doc.Size
			for _, attr := range doc.Attributes {
				switch a := attr.(type) {
				case *tg.DocumentAttributeAudio:
					out.DurationSec = a.Duration
					if title := a.Title; title != "" {
						out.Title = title
					}
					// 语音波形随消息缓存在 tg.Message 里（TL 二进制），
					// 渲染层直接用，不再造合成数据（docs/026 §5）。
					if len(a.Waveform) > 0 {
						out.Waveform = append([]byte(nil), a.Waveform...)
					}
				case *tg.DocumentAttributeVideo:
					out.DurationSec = int(a.Duration)
					out.Width, out.Height = a.W, a.H
				case *tg.DocumentAttributeFilename:
					out.FileName = a.FileName
				}
			}
		}
	case *tg.MessageMediaWebPage:
		if page, ok := v.Webpage.(*tg.WebPage); ok {
			out.URL = page.URL
			out.Title = page.Title
			out.Description = page.Description
		}
	}
	return out
}

// chatRowFrom 把会话记录 + 最后一条消息投影到 view.ChatRow。
func (a *App) chatRowFrom(c store.ChatRecord, last *tg.Message, now time.Time) view.ChatRow {
	title := domain.ChatTitle(c.Title, c.ID)
	stamp := c.SortKey
	text := domain.Summary(last)
	if text != "" && last != nil && last.Date > 0 {
		stamp = int64(last.Date)
	}
	return view.ChatRow{
		ID:           c.ID,
		Title:        title,
		Initial:      firstRune(title),
		AvatarColor:  domain.AvatarColor(title, c.ID),
		AvatarPath:   a.avatarPathFor(c.ID),
		LastMessage:  text,
		TimeLabel:    chatStampLabel(stamp, now),
		UnreadCount:  c.UnreadCount,
		IsGroup:      c.Type != "private",
		Muted:        c.Muted,
		Pinned:       c.Pinned,
		ReadPosition: c.ReadInboxMaxID,
	}
}

// contactRowFrom 把会话记录投影到 view.ContactRow。
func (a *App) contactRowFrom(c store.ChatRecord) view.ContactRow {
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = "联系人 " + itoa64(c.ID)
	}
	return view.ContactRow{
		ID:          c.ID,
		Title:       title,
		Initial:     firstRune(title),
		AvatarColor: domain.AvatarColor(title, c.ID),
		AvatarPath:  a.avatarPathFor(c.ID),
		IsGroup:     c.Type != "private",
	}
}

func firstRune(s string) string {
	for _, r := range strings.TrimSpace(s) {
		return string(r)
	}
	return "?"
}

// maskPhone 对手机号字符串脱敏（登录阶段只有字符串，尚无 tg.User）。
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

// avatarColor 用 seed 字符串与 ID 的 FNV 哈希生成确定性浅色（本地占位）。
func avatarColor(seed string, id int64) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed + "#" + itoa64(id)))
	v := h.Sum32()
	r := 0x80 + int((v>>16)&0x7f)
	g := 0x80 + int((v>>8)&0x7f)
	b := 0x80 + int(v&0x7f)
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func itoa64(v int64) string {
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

func chatStampLabel(date int64, now time.Time) string {
	if date <= 0 {
		return ""
	}
	d := time.Unix(date, 0)
	if d.Year() == now.Year() && d.YearDay() == now.YearDay() {
		return d.Format("15:04")
	}
	if d.Year() == now.AddDate(0, 0, -1).Year() && d.YearDay() == now.AddDate(0, 0, -1).YearDay() {
		return "昨天"
	}
	if d.Year() == now.Year() {
		return d.Format("01-02")
	}
	return d.Format("2006-01-02")
}

// messageRows 把 tg.Message + 乐观消息投影到 view.MessageRow。
func (a *App) messageRows(msgs []*tg.Message, statuses map[int]view.MessageStatus) []view.MessageRow {
	rows := make([]view.MessageRow, 0, len(msgs))
	var previous int64
	for _, m := range msgs {
		if m == nil {
			continue
		}
		name := "我"
		avatarPath := a.avatarPathFor(domain.ChatID(m))
		senderInitial := "我"
		senderColor := domain.AvatarColor("我", 0)
		if m.Out {
			avatarPath = a.selfAvatarPath()
		} else {
			sender := domain.SenderName(m, a.users)
			if sender != "" {
				name = sender
			}
			senderID := domain.SenderID(m)
			// 发送者头像优先用用户缓存；没有时用首字占位。
			if senderID > 0 {
				if p := a.avatarPathFor(senderID); p != "" {
					avatarPath = p
				} else {
					avatarPath = ""
				}
			}
			senderInitial = firstRune(name)
			senderColor = domain.AvatarColor(name, senderID)
		}
		status := view.MessageSent
		if s, ok := statuses[m.ID]; ok {
			status = statusToView(s)
		}
		date := int64(m.Date)
		var dateLabelStr string
		if date > 0 && !sameDayInt(date, previous) {
			dateLabelStr = chatStampLabel(date, time.Now())
		}
		kind := domain.Kind(m.Media)
		media := viewMediaFromTG(m)
		if media != nil {
			// 缩略图路径只填已缓存的；未命中时留空由调度器下载，渲染占位。
			media.ThumbPath = a.thumbPathFor(m.Media)
		}
		rows = append(rows, view.MessageRow{
			ID:            int64(m.ID),
			ChatID:        domain.ChatID(m),
			SenderID:      domain.SenderID(m),
			SenderName:    name,
			SenderInitial: senderInitial,
			SenderColor:   senderColor,
			Text:          m.Message,
			AvatarPath:    avatarPath,
			TimeLabel:     domain.TimeLabel(m, time.Local),
			Outgoing:      m.Out,
			Status:        status,
			Kind:          kindToView(kind),
			Media:         media,
			DateLabel:     dateLabelStr,
			Date:          date,
			DayKey:        domain.DayKey(m, time.Local),
			DayLabel:      domain.DayLabel(m, time.Local),
		})
		previous = date
	}
	return rows
}

func sameDayInt(a, b int64) bool {
	if a <= 0 || b <= 0 {
		return false
	}
	ta, tb := time.Unix(a, 0), time.Unix(b, 0)
	return ta.Year() == tb.Year() && ta.YearDay() == tb.YearDay()
}

// appendUnique 按 ID 去重；乐观消息（ID<=0）由调用方单独管理。
func appendUnique(dst []*tg.Message, msgs ...*tg.Message) []*tg.Message {
	seen := make(map[int]bool, len(dst)+len(msgs))
	out := make([]*tg.Message, 0, len(dst)+len(msgs))
	for _, m := range dst {
		if m != nil && m.ID > 0 && !seen[m.ID] {
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	for _, m := range msgs {
		if m != nil && m.ID > 0 && !seen[m.ID] {
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	return out
}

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

func codeHint(delivery view.CodeDelivery, maskedPhone string) string {
	switch delivery {
	case view.CodeDeliveryApp:
		return "验证码已发送到你已登录的 Telegram 客户端，请在已登录设备上查看。"
	case view.CodeDeliverySMS:
		return "验证码已通过短信发送至 " + maskedPhone
	case view.CodeDeliveryCall:
		return "正在通过电话语音播报验证码至 " + maskedPhone
	case view.CodeDeliveryFlashCall:
		return "正在通过闪呼验证 " + maskedPhone
	case view.CodeDeliveryMissedCall:
		return "验证码将通过未接来电发送至 " + maskedPhone
	case view.CodeDeliveryEmail:
		return "验证码已发送至你的登录邮箱"
	case view.CodeDeliveryFragment:
		return "验证码已通过 Fragment 发送"
	case view.CodeDeliveryFirebase:
		return "验证码已通过 Firebase 短信发送至 " + maskedPhone
	case view.CodeDeliverySMSWord:
		return "请输入短信中的单词验证码"
	case view.CodeDeliverySMSPhrase:
		return "请输入短信中的短语验证码"
	default:
		return "验证码已发送到 Telegram 客户端或短信，请输入收到的验证码"
	}
}
