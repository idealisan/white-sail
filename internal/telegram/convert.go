package telegram

// 本文件是 tg → domain 的边界转换（docs/035 v2 D1）：
// 适配器持有全部 gotd 类型，在这里一次性转换为充血领域对象，
// app / cache 之后不再碰 tg。TL 编解码也集中在本文件（缓存字节口的权威实现）。

import (
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// messageFromTG 把 tg.Message 转成充血 domain.Message（含 TL 原始字节，供缓存预热）。
func messageFromTG(m *tg.Message) *domain.Message {
	if m == nil {
		return nil
	}
	out := &domain.Message{
		ID:        m.ID,
		ChatID:    idFromPeer(m.PeerID),
		SenderID:  senderIDFromPeer(m.FromID),
		Text:      m.Message,
		Kind:      domain.MessageKind(domain.Kind(m.Media)),
		Media:     mediaFromTG(m.Media),
		Date:      int64(m.Date),
		Out:       m.Out,
		Post:      m.Post,
		Edited:    hasEditDate(m),
		Forwarded: hasFwdFrom(m),
		ReplyTo:   replyToID(m),
		Status:    domain.StatusSent,
	}
	if raw, err := EncodeMessageTL(m); err == nil {
		out.Raw = raw
	}
	return out
}

// senderIDFromPeer 从 FromID 提取用户 ID；非用户返回 0。
func senderIDFromPeer(p tg.PeerClass) int64 {
	if pu, ok := p.(*tg.PeerUser); ok {
		return pu.UserID
	}
	return 0
}

func hasEditDate(m *tg.Message) bool {
	_, ok := m.GetEditDate()
	return ok
}

func hasFwdFrom(m *tg.Message) bool {
	_, ok := m.GetFwdFrom()
	return ok
}

// replyToID 取回复目标消息 ID；非消息回复头返回 0。
func replyToID(m *tg.Message) int64 {
	h, ok := m.GetReplyTo()
	if !ok {
		return 0
	}
	hdr, ok := h.(*tg.MessageReplyHeader)
	if !ok || hdr == nil {
		return 0
	}
	id, ok := hdr.GetReplyToMsgID()
	if !ok {
		return 0
	}
	return int64(id)
}

// mediaFromTG 把 tg 媒体投影为 domain.MessageMedia（只留展示字段）。
// 无展示内容的类型（Empty / Unsupported）返回 nil，走纯文本气泡。
func mediaFromTG(media tg.MessageMediaClass) *domain.MessageMedia {
	switch media.(type) {
	case nil, *tg.MessageMediaEmpty, *tg.MessageMediaUnsupported:
		return nil
	}
	w, h := domain.Dimensions(media)
	out := &domain.MessageMedia{ThumbHint: domain.ThumbHint(media), Width: w, Height: h}
	switch v := media.(type) {
	case *tg.MessageMediaDocument:
		if doc, ok := v.Document.(*tg.Document); ok {
			out.MimeType = doc.MimeType
			out.SizeBytes = doc.Size
			for _, attr := range doc.Attributes {
				switch a := attr.(type) {
				case *tg.DocumentAttributeAudio:
					out.DurationSec = a.Duration
					if a.Title != "" {
						out.FileName = a.Title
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

// userFromTG 把 tg.User 转成充血 domain.User。
func userFromTG(u *tg.User) *domain.User {
	if u == nil {
		return nil
	}
	out := &domain.User{
		ID:        u.ID,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Self:      u.GetSelf(),
	}
	if name, ok := u.GetUsername(); ok {
		out.Username = name
	}
	if phone, ok := u.GetPhone(); ok {
		out.Phone = phone
	}
	if status, ok := u.GetStatus(); ok {
		if online, ok := status.(*tg.UserStatusOnline); ok {
			out.OnlineAt = int64(online.Expires)
		}
	}
	return out
}

// dialogFromTG 把会话原始字段组装成充血 domain.Dialog。
func dialogFromTG(id int64, chatType, title string, d *tg.Dialog, last *tg.Message, u *tg.User, nowUnix int64) domain.Dialog {
	out := domain.Dialog{
		ID:             id,
		Type:           chatType,
		Title:          title,
		LastMessageID:  int64(d.GetTopMessage()),
		ReadInboxMaxID: int64(d.GetReadInboxMaxID()),
		User:           userFromTG(u),
		Last:           messageFromTG(last),
	}
	if d != nil {
		out.UnreadCount = d.UnreadCount
		out.Pinned = d.Pinned
		ns := d.GetNotifySettings()
		if mute, ok := ns.GetMuteUntil(); ok {
			out.MuteUntil = int64(mute)
		}
	}
	if out.Last != nil {
		out.SortKey = out.Last.Date
		out.RawLast = out.Last.Raw
	}
	_ = nowUnix
	return out
}

// EncodeMessageTL 把 tg.Message 编码为 TL 二进制（缓存 raw 列的权威副本来源）。
func EncodeMessageTL(m *tg.Message) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	var b bin.Buffer
	if err := m.Encode(&b); err != nil {
		return nil, err
	}
	return append([]byte(nil), b.Buf...), nil
}

// DecodeMessageTL 从 TL 二进制还原 tg.Message。
func DecodeMessageTL(raw []byte) (*tg.Message, error) {
	var m tg.Message
	var b bin.Buffer
	b.ResetTo(raw)
	if err := m.Decode(&b); err != nil {
		return nil, err
	}
	return &m, nil
}
