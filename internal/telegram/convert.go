package telegram

// 本文件是 tg → domain 的边界转换（docs/035 v2 D1）：
// 适配器持有全部 gotd 类型，在这里一次性转换为充血领域对象，
// app / cache 之后不再碰 tg。TL 编解码也集中在本文件
// （缓存字节口的权威实现，docs/035 §4.3）。

import (
	"fmt"
	"strings"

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
		Kind:      domain.MessageKind(mediaKind(m.Media)),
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
	w, h := mediaDimensions(media)
	out := &domain.MessageMedia{ThumbHint: mediaThumbHint(media), Width: w, Height: h}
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

// userFromTG 把 tg.User 转成充血 domain.User（含 TL 原始字节）。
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
	if raw, err := EncodeUserTL(u); err == nil {
		out.Raw = raw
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

// chatTitle 取会话标题（基础群与频道统一处理）。
func chatTitle(chat tg.ChatClass) string {
	if chat == nil {
		return ""
	}
	if ne, ok := chat.AsNotEmpty(); ok {
		return strings.TrimSpace(ne.GetTitle())
	}
	return ""
}

// chatKindOf 判断会话类型：private / group / channel。
func chatKindOf(chat tg.ChatClass) string {
	switch c := chat.(type) {
	case *tg.Chat:
		return domain.ChatGroup
	case *tg.Channel:
		if c.Megagroup {
			return domain.ChatGroup
		}
		return domain.ChatChannel
	}
	return domain.ChatGroup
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

// EncodeUserTL 把 tg.User 编码为 TL 二进制。
func EncodeUserTL(u *tg.User) ([]byte, error) {
	if u == nil {
		return nil, nil
	}
	var b bin.Buffer
	if err := u.Encode(&b); err != nil {
		return nil, err
	}
	return append([]byte(nil), b.Buf...), nil
}

// DecodeUserTL 从 TL 二进制还原 tg.User。
func DecodeUserTL(raw []byte) (*tg.User, error) {
	var u tg.User
	var b bin.Buffer
	b.ResetTo(raw)
	if err := u.Decode(&b); err != nil {
		return nil, err
	}
	return &u, nil
}

// ensureChatPhoto 保证可编码的会话对象 Photo 字段非 nil。
// tg.Chat / tg.Channel 的 Encode 遇到 nil Photo 会报错，这里浅拷贝后补空值，
// 不修改调用方传入的对象；其他类型原样返回。
func ensureChatPhoto(c tg.ChatClass) bin.Encoder {
	switch v := c.(type) {
	case *tg.Chat:
		if v.Photo == nil {
			copy := *v
			copy.Photo = &tg.ChatPhotoEmpty{}
			return &copy
		}
	case *tg.Channel:
		if v.Photo == nil {
			copy := *v
			copy.Photo = &tg.ChatPhotoEmpty{}
			return &copy
		}
	}
	return c
}

// RawChatFromTG 把 tg.ChatClass 编码为缓存形态（ID / 标题 / TL 原始字节）。
func RawChatFromTG(chat tg.ChatClass) (domain.RawChat, error) {
	if chat == nil {
		return domain.RawChat{}, fmt.Errorf("telegram: 会话为空")
	}
	var b bin.Buffer
	if err := ensureChatPhoto(chat).Encode(&b); err != nil {
		return domain.RawChat{}, err
	}
	return domain.RawChat{
		ID:    chat.GetID(),
		Title: chatTitle(chat),
		Raw:   append([]byte(nil), b.Buf...),
	}, nil
}

// DecodeChatTL 从 TL 二进制还原 tg.ChatClass。
func DecodeChatTL(raw []byte) (tg.ChatClass, error) {
	var b bin.Buffer
	b.ResetTo(raw)
	return tg.DecodeChat(&b)
}

// MessageFromRaw 把缓存形态的消息还原为充血 domain.Message：
// TL 解码（权威）→ 边界转换。raw 损坏时返回 error，调用方视为未命中。
func MessageFromRaw(r domain.RawMessage) (*domain.Message, error) {
	m, err := DecodeMessageTL(r.Raw)
	if err != nil {
		return nil, err
	}
	return messageFromTG(m), nil
}

// MessagesFromRaw 批量还原；损坏条目单独收集，调用方决定是否删缓存行。
func MessagesFromRaw(raws []domain.RawMessage) (msgs []*domain.Message, corrupt []domain.RawMessage) {
	for _, r := range raws {
		m, err := MessageFromRaw(r)
		if err != nil {
			corrupt = append(corrupt, r)
			continue
		}
		msgs = append(msgs, m)
	}
	return msgs, corrupt
}

// UserFromRaw 把缓存形态的用户还原为充血 domain.User。
func UserFromRaw(r domain.RawUser) (*domain.User, error) {
	u, err := DecodeUserTL(r.Raw)
	if err != nil {
		return nil, err
	}
	return userFromTG(u), nil
}

// RawUserFromTG 把 tg.User 投影为缓存形态。
func RawUserFromTG(u *tg.User) (domain.RawUser, error) {
	if u == nil {
		return domain.RawUser{}, fmt.Errorf("telegram: 用户为空")
	}
	raw, err := EncodeUserTL(u)
	if err != nil {
		return domain.RawUser{}, err
	}
	name, _ := u.GetUsername()
	return domain.RawUser{ID: u.ID, Username: name, Raw: raw}, nil
}

// EncodeMessageFromDomain 把充血消息编码为 tg.Message TL。
// 主要用于合成测试数据与本地乐观消息补 Raw；生产入站消息一律使用
// messageFromTG 生成的原始字节，保证全保真。
func EncodeMessageFromDomain(m *domain.Message) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	t := &tg.Message{
		ID:      m.ID,
		Message: m.Text,
		Date:    int(m.Date),
	}
	t.SetOut(m.Out)
	t.SetPost(m.Post)
	if m.ChatID != 0 {
		t.PeerID = &tg.PeerChat{ChatID: m.ChatID}
	}
	if m.SenderID != 0 {
		t.SetFromID(&tg.PeerUser{UserID: m.SenderID})
	}
	if m.Edited {
		t.SetEditDate(int(m.Date))
	}
	if m.Forwarded {
		t.SetFwdFrom(tg.MessageFwdHeader{})
	}
	if m.ReplyTo > 0 {
		t.SetReplyTo(&tg.MessageReplyHeader{ReplyToMsgID: int(m.ReplyTo)})
	}
	if media := mediaToTG(m); media != nil {
		t.SetMedia(media)
	}
	return EncodeMessageTL(t)
}

// mediaToTG 是 mediaFromTG 的逆投影，用于合成测试数据。
func mediaToTG(m *domain.Message) tg.MessageMediaClass {
	if m == nil || m.Media == nil {
		return nil
	}
	d := m.Media
	switch m.Kind {
	case domain.KindPhoto:
		return &tg.MessageMediaPhoto{Photo: &tg.Photo{Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{W: d.Width, H: d.Height},
		}}}
	case domain.KindLink:
		return &tg.MessageMediaWebPage{Webpage: &tg.WebPage{
			URL: d.URL, Title: d.Title, Description: d.Description,
		}}
	case domain.KindAudio, domain.KindVoice, domain.KindVideo, domain.KindVideoNote,
		domain.KindFile, domain.KindSticker, domain.KindGIF:
		doc := &tg.Document{MimeType: d.MimeType, Size: d.SizeBytes}
		var attrs []tg.DocumentAttributeClass
		if d.FileName != "" {
			attrs = append(attrs, &tg.DocumentAttributeFilename{FileName: d.FileName})
		}
		switch m.Kind {
		case domain.KindVoice:
			attrs = append(attrs, &tg.DocumentAttributeAudio{Voice: true, Duration: d.DurationSec})
		case domain.KindAudio:
			attrs = append(attrs, &tg.DocumentAttributeAudio{Duration: d.DurationSec, Title: d.FileName})
		case domain.KindVideo:
			attrs = append(attrs, &tg.DocumentAttributeVideo{Duration: float64(d.DurationSec), W: d.Width, H: d.Height})
		case domain.KindVideoNote:
			attrs = append(attrs, &tg.DocumentAttributeVideo{RoundMessage: true, Duration: float64(d.DurationSec), W: d.Width, H: d.Height})
		case domain.KindSticker:
			attrs = append(attrs, &tg.DocumentAttributeSticker{})
		case domain.KindGIF:
			attrs = append(attrs, &tg.DocumentAttributeAnimated{})
		}
		doc.Attributes = attrs
		return &tg.MessageMediaDocument{
			Voice:    m.Kind == domain.KindVoice,
			Video:    m.Kind == domain.KindVideo || m.Kind == domain.KindVideoNote,
			Document: doc,
		}
	case domain.KindLocation:
		return &tg.MessageMediaGeo{Geo: &tg.GeoPoint{}}
	case domain.KindContact:
		return &tg.MessageMediaContact{}
	case domain.KindPoll:
		return &tg.MessageMediaPoll{}
	case domain.KindDice:
		return &tg.MessageMediaDice{}
	case domain.KindGame:
		return &tg.MessageMediaGame{}
	case domain.KindStory:
		return &tg.MessageMediaStory{}
	case domain.KindOther:
		return &tg.MessageMediaUnsupported{}
	}
	return nil
}

// EncodeUserFromDomain 把充血用户编码为 tg.User TL（合成测试数据用）。
func EncodeUserFromDomain(u *domain.User) ([]byte, error) {
	if u == nil {
		return nil, nil
	}
	t := &tg.User{ID: u.ID, FirstName: u.FirstName, LastName: u.LastName}
	t.SetSelf(u.Self)
	if u.Username != "" {
		t.SetUsername(u.Username)
	}
	if u.Phone != "" {
		t.SetPhone(u.Phone)
	}
	if u.OnlineAt > 0 {
		t.SetStatus(&tg.UserStatusOnline{Expires: int(u.OnlineAt)})
	}
	return EncodeUserTL(t)
}

// RawMessagesFromDomain 把充血消息批量投影为缓存形态。
func RawMessagesFromDomain(msgs []*domain.Message) []domain.RawMessage {
	out := make([]domain.RawMessage, 0, len(msgs))
	for _, m := range msgs {
		if m == nil || len(m.Raw) == 0 {
			continue
		}
		out = append(out, m.RawMessage())
	}
	return out
}

// RawUsersFromDomain 把充血用户批量投影为缓存形态。
func RawUsersFromDomain(users []*domain.User) []domain.RawUser {
	out := make([]domain.RawUser, 0, len(users))
	for _, u := range users {
		if u == nil || len(u.Raw) == 0 {
			continue
		}
		out = append(out, u.RawUser())
	}
	return out
}
