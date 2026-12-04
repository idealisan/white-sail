package telegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/query"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

const defaultHistoryLimit = 20

// Dialogs 拉取会话列表并按最近活动排序（AC-02）。
func (c *client) Dialogs(ctx context.Context) ([]domain.Chat, error) {
	started := time.Now()
	slog.Info("telegram dialogs fetch")
	elems, err := query.GetDialogs(c.raw.API()).Collect(ctx)
	if err != nil {
		slog.Error("telegram dialogs fetch failed", "err", err, "elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("拉取会话列表: %w", err)
	}

	c.mu.Lock()
	for _, e := range elems {
		if e.Peer == nil {
			continue
		}
		if id := idFromInputPeer(e.Peer); id != 0 {
			c.peers[id] = e.Peer
		}
		c.cacheEntities(e.Entities)
	}
	c.mu.Unlock()

	chats := make([]domain.Chat, 0, len(elems))
	for _, e := range elems {
		chat, ok := chatFromDialog(e)
		if !ok {
			continue
		}
		chats = append(chats, chat)
	}
	sort.Slice(chats, func(i, j int) bool { return chats[i].SortKey > chats[j].SortKey })
	slog.Info("telegram dialogs fetch ok", "count", len(chats), "elapsed_ms", time.Since(started).Milliseconds())
	return chats, nil
}

// Self 返回当前登录账号的公开资料，用于左侧个人头像与设置页。
func (c *client) Self(ctx context.Context) (domain.User, error) {
	u, err := c.raw.Self(ctx)
	if err != nil {
		slog.Warn("telegram self fetch failed", "err", err)
		return domain.User{}, fmt.Errorf("读取当前账号资料: %w", err)
	}
	c.mu.Lock()
	c.peers[u.ID] = &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
	if photoID := profilePhotoID(u.Photo); photoID != 0 {
		c.photos[u.ID] = photoID
	}
	c.mu.Unlock()
	return domain.User{
		ID:          u.ID,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		Username:    u.Username,
		DisplayName: userTitle(u),
		Phone:       u.Phone,
	}, nil
}

// Avatar 下载指定会话 / 用户的头像。没有头像时返回空切片，不视为错误。
func (c *client) Avatar(ctx context.Context, chatID int64) ([]byte, error) {
	p, err := c.peer(chatID)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	photoID := c.photos[chatID]
	c.mu.RUnlock()
	if photoID == 0 {
		return nil, nil
	}
	started := time.Now()
	location := &tg.InputPeerPhotoFileLocation{Peer: p, PhotoID: photoID, Big: false}
	var buf bytes.Buffer
	if _, err := downloader.NewDownloader().Download(c.raw.API(), location).Stream(ctx, &buf); err != nil {
		slog.Warn("telegram avatar download failed", "chat_id", chatID, "err", err,
			"elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("下载头像: %w", err)
	}
	slog.Info("telegram avatar downloaded", "chat_id", chatID, "bytes", buf.Len(),
		"elapsed_ms", time.Since(started).Milliseconds())
	return buf.Bytes(), nil
}

// profilePhotoID 从用户头像对象中取 photo ID；没有头像返回 0。
func profilePhotoID(photo tg.UserProfilePhotoClass) int64 {
	if p, ok := photo.(*tg.UserProfilePhoto); ok {
		return p.PhotoID
	}
	return 0
}

func chatPhotoID(photo tg.ChatPhotoClass) int64 {
	if p, ok := photo.(*tg.ChatPhoto); ok {
		return p.PhotoID
	}
	return 0
}

// History 取最新 limit 条历史消息，按时间升序（旧 → 新）返回（AC-04）。
func (c *client) History(ctx context.Context, chatID int64, limit int) ([]domain.Message, error) {
	return c.history(ctx, chatID, 0, 0, limit)
}

// HistoryBefore 取指定时间之前的 limit 条历史消息（AC-04）。
func (c *client) HistoryBefore(ctx context.Context, chatID int64, before int64, limit int) ([]domain.Message, error) {
	return c.history(ctx, chatID, before, 0, limit)
}

// HistoryAfter 取指定消息之后（更新）的 limit 条消息（AC-04）。
func (c *client) HistoryAfter(ctx context.Context, chatID int64, afterID int64, limit int) ([]domain.Message, error) {
	return c.history(ctx, chatID, 0, afterID, limit)
}

func (c *client) history(ctx context.Context, chatID int64, before int64, afterID int64, limit int) ([]domain.Message, error) {
	started := time.Now()
	slog.Info("telegram history fetch", "chat_id", chatID, "before", before, "after_id", afterID, "limit", limit)
	p, err := c.peer(chatID)
	if err != nil {
		slog.Error("telegram history peer lookup failed", "chat_id", chatID, "err", err)
		return nil, err
	}
	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	if limit > 100 {
		limit = 100
	}
	request := &tg.MessagesGetHistoryRequest{Peer: p, Limit: limit}
	if before > 0 {
		request.OffsetDate = int(before)
	}
	if afterID > 0 {
		request.MinID = int(afterID)
	}
	res, err := c.raw.API().MessagesGetHistory(ctx, request)
	if err != nil {
		slog.Error("telegram history fetch failed", "chat_id", chatID, "err", err, "elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("拉取历史消息: %w", err)
	}

	msgs, users, chats := splitHistoryResult(res)
	c.mu.Lock()
	c.cacheUsersChats(users, chats)
	c.mu.Unlock()

	selfID, _, hasSelf := c.raw.SelfID()
	out := make([]domain.Message, 0, len(msgs))
	for _, m := range msgs {
		dm, ok := messageFromTG(m)
		if !ok {
			continue
		}
		if dm.SenderID == 0 && hasSelf {
			dm.SenderID = selfID
		}
		out = append(out, dm)
	}
	// 服务端按时间倒序返回，store 的分页语义是升序。
	slices.Reverse(out)
	slog.Info("telegram history fetch ok", "chat_id", chatID, "count", len(out), "elapsed_ms", time.Since(started).Milliseconds())
	return out, nil
}

// SendText 发送文本消息，返回服务端确认后的消息（AC-05）。
func (c *client) SendText(ctx context.Context, chatID int64, text string) (domain.Message, error) {
	started := time.Now()
	slog.Info("telegram send_text", "chat_id", chatID, "text_len", len(text))
	p, err := c.peer(chatID)
	if err != nil {
		slog.Error("telegram send_text peer lookup failed", "chat_id", chatID, "err", err)
		return domain.Message{}, err
	}
	randomID, err := newRandomID()
	if err != nil {
		slog.Error("telegram send_text random id failed", "chat_id", chatID, "err", err)
		return domain.Message{}, fmt.Errorf("生成消息随机 ID: %w", err)
	}
	res, err := c.raw.API().MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{
		Peer:     p,
		Message:  text,
		RandomID: randomID,
	})
	if err != nil {
		slog.Error("telegram send_text failed", "chat_id", chatID, "err", err, "elapsed_ms", time.Since(started).Milliseconds())
		return domain.Message{}, fmt.Errorf("发送消息: %w", err)
	}

	msg := domain.Message{
		ChatID:   chatID,
		Text:     text,
		Date:     time.Now().Unix(),
		Outgoing: true,
		Status:   domain.MessageSent,
	}
	if selfID, _, ok := c.raw.SelfID(); ok {
		msg.SenderID = selfID
	}
	if id, date, ok := sentMessageInfo(res); ok {
		msg.ID = int64(id)
		if date > 0 {
			msg.Date = int64(date)
		}
	}
	slog.Info("telegram send_text ok", "chat_id", chatID, "id", msg.ID, "elapsed_ms", time.Since(started).Milliseconds())
	return msg, nil
}

func chatFromDialog(e dialogs.Elem) (domain.Chat, bool) {
	d, ok := e.Dialog.(*tg.Dialog)
	if !ok {
		return domain.Chat{}, false
	}
	id := idFromInputPeer(e.Peer)
	if id == 0 {
		id = idFromPeer(d.Peer)
	}
	if id == 0 {
		return domain.Chat{}, false
	}

	chat := domain.Chat{
		ID:            id,
		UnreadCount:   d.UnreadCount,
		Pinned:        d.Pinned,
		LastMessageID: int64(d.TopMessage),
		SortKey:       int64(e.Last.GetDate()),
		Type:          domain.ChatPrivate,
	}
	switch e.Peer.(type) {
	case *tg.InputPeerUser:
		chat.Type = domain.ChatPrivate
		if u, ok := e.Entities.User(id); ok {
			chat.Title = userTitle(u)
		}
	case *tg.InputPeerChat:
		chat.Type = domain.ChatGroup
		if ch, ok := e.Entities.Chat(id); ok {
			chat.Title = ch.Title
		}
	case *tg.InputPeerChannel:
		chat.Type = domain.ChatGroup
		if ch, ok := e.Entities.Channel(id); ok {
			chat.Title = ch.Title
			if ch.Broadcast {
				chat.Type = domain.ChatChannel
			}
		}
	}
	ns := d.NotifySettings
	chat.Muted = int64(ns.MuteUntil) > time.Now().Unix()
	if chat.Title == "" {
		chat.Title = fmt.Sprintf("chat %d", id)
	}
	return chat, true
}

func userTitle(u *tg.User) string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	if u.Username != "" {
		return "@" + u.Username
	}
	return fmt.Sprintf("user %d", u.ID)
}

// cacheEntities 缓存会话实体，供 History / SendText 构造带 access hash 的 InputPeer。
// 调用方持有 c.mu 写锁。
func (c *client) cacheEntities(ent peer.Entities) {
	for id, u := range ent.Users() {
		if id == 0 || u == nil {
			continue
		}
		c.peers[id] = &tg.InputPeerUser{UserID: id, AccessHash: u.AccessHash}
		if photoID := profilePhotoID(u.Photo); photoID != 0 {
			c.photos[id] = photoID
		}
	}
	for id, ch := range ent.Chats() {
		if id == 0 || ch == nil {
			continue
		}
		c.peers[id] = &tg.InputPeerChat{ChatID: id}
		if photoID := chatPhotoID(ch.Photo); photoID != 0 {
			c.photos[id] = photoID
		}
	}
	for id, ch := range ent.Channels() {
		if id == 0 || ch == nil {
			continue
		}
		c.peers[id] = &tg.InputPeerChannel{ChannelID: id, AccessHash: ch.AccessHash}
		if photoID := chatPhotoID(ch.Photo); photoID != 0 {
			c.photos[id] = photoID
		}
	}
}

func (c *client) cacheUsersChats(users []tg.UserClass, chats []tg.ChatClass) {
	for _, uc := range users {
		u, ok := uc.(*tg.User)
		if !ok || u.ID == 0 || u.Min {
			continue
		}
		c.peers[u.ID] = &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
		if photoID := profilePhotoID(u.Photo); photoID != 0 {
			c.photos[u.ID] = photoID
		}
	}
	for _, cc := range chats {
		switch ch := cc.(type) {
		case *tg.Chat:
			if ch.ID != 0 {
				c.peers[ch.ID] = &tg.InputPeerChat{ChatID: ch.ID}
			}
			if photoID := chatPhotoID(ch.Photo); photoID != 0 {
				c.photos[ch.ID] = photoID
			}
		case *tg.Channel:
			if ch.ID != 0 && ch.AccessHash != 0 {
				c.peers[ch.ID] = &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}
			}
			if photoID := chatPhotoID(ch.Photo); photoID != 0 {
				c.photos[ch.ID] = photoID
			}
		}
	}
}

func splitHistoryResult(res tg.MessagesMessagesClass) ([]tg.MessageClass, []tg.UserClass, []tg.ChatClass) {
	switch v := res.(type) {
	case *tg.MessagesMessages:
		return v.Messages, v.Users, v.Chats
	case *tg.MessagesMessagesSlice:
		return v.Messages, v.Users, v.Chats
	case *tg.MessagesChannelMessages:
		return v.Messages, v.Users, v.Chats
	default:
		return nil, nil, nil
	}
}

func sentMessageInfo(u tg.UpdatesClass) (int, int, bool) {
	switch v := u.(type) {
	case *tg.UpdateShortSentMessage:
		return v.ID, v.Date, true
	case *tg.Updates:
		for _, update := range v.Updates {
			if id, date, ok := sentMessageFromUpdate(update); ok {
				return id, date, true
			}
		}
	case *tg.UpdatesCombined:
		for _, update := range v.Updates {
			if id, date, ok := sentMessageFromUpdate(update); ok {
				return id, date, true
			}
		}
	}
	return 0, 0, false
}

func sentMessageFromUpdate(update tg.UpdateClass) (int, int, bool) {
	switch v := update.(type) {
	case *tg.UpdateNewMessage:
		if m, ok := v.Message.(*tg.Message); ok {
			return m.ID, m.Date, true
		}
	case *tg.UpdateNewChannelMessage:
		if m, ok := v.Message.(*tg.Message); ok {
			return m.ID, m.Date, true
		}
	}
	return 0, 0, false
}

func idFromInputPeer(p tg.InputPeerClass) int64 {
	switch v := p.(type) {
	case *tg.InputPeerUser:
		return v.UserID
	case *tg.InputPeerChat:
		return v.ChatID
	case *tg.InputPeerChannel:
		return v.ChannelID
	default:
		return 0
	}
}

func idFromPeer(p tg.PeerClass) int64 {
	switch v := p.(type) {
	case *tg.PeerUser:
		return v.UserID
	case *tg.PeerChat:
		return v.ChatID
	case *tg.PeerChannel:
		return v.ChannelID
	default:
		return 0
	}
}

func messageFromTG(m tg.MessageClass) (domain.Message, bool) {
	msg, ok := m.(*tg.Message)
	if !ok {
		// service message 等没有文本内容，正式版 不展示。
		return domain.Message{}, false
	}
	// 018-B：按 msg.Media 解析内容类型与媒体元数据；caption（msg.Message）始终进 Text。
	kind, media := mediaFromTG(msg.Media)
	return domain.Message{
		ID:       int64(msg.ID),
		ChatID:   idFromPeer(msg.PeerID),
		SenderID: idFromPeer(msg.FromID),
		Text:     msg.Message,
		Date:     int64(msg.Date),
		Outgoing: msg.Out,
		Status:   domain.MessageSent,
		Kind:     kind,
		Media:    media,
	}, true
}

func newRandomID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}
