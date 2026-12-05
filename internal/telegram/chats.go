package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"time"

	"github.com/gotd/td/telegram/message/peer"
	"github.com/gotd/td/telegram/query"
	"github.com/gotd/td/tg"
)

const defaultHistoryLimit = 20

// Dialogs 拉取会话列表并按最近活动排序（AC-02）。
func (c *client) Dialogs(ctx context.Context) ([]DialogEntry, error) {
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

	out := make([]DialogEntry, 0, len(elems))
	for _, e := range elems {
		d, ok := e.Dialog.(*tg.Dialog)
		if !ok {
			continue
		}
		last, _ := e.Last.(*tg.Message)
		id := idFromInputPeer(e.Peer)
		if id == 0 {
			id = idFromPeer(d.Peer)
		}
		entry := DialogEntry{Dialog: d, Last: last}
		switch e.Peer.(type) {
		case *tg.InputPeerUser:
			if u, ok := e.Entities.User(id); ok {
				entry.User = u
			}
		default:
			entry.Chat = chatFromEntities(id, e.Peer, e.Entities)
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool { return dialogDate(out[i]) > dialogDate(out[j]) })
	slog.Info("telegram dialogs fetch ok", "count", len(out), "elapsed_ms", time.Since(started).Milliseconds())
	return out, nil
}

func dialogDate(e DialogEntry) int {
	if e.Last == nil {
		return 0
	}
	return e.Last.Date
}

// chatFromEntities 按会话 ID 从实体集合中解析出群 / 频道 ChatClass；未知返回 nil。
func chatFromEntities(id int64, p tg.InputPeerClass, ent peer.Entities) tg.ChatClass {
	if id == 0 {
		return nil
	}
	switch p.(type) {
	case *tg.InputPeerChat:
		if ch, ok := ent.Chat(id); ok {
			return ch
		}
	case *tg.InputPeerChannel:
		if ch, ok := ent.Channel(id); ok {
			return ch
		}
	}
	return nil
}

// Self 返回当前登录账号的原始资料，用于左侧个人头像与设置页。
func (c *client) Self(ctx context.Context) (*tg.User, error) {
	u, err := c.raw.Self(ctx)
	if err != nil {
		slog.Warn("telegram self fetch failed", "err", err)
		return nil, fmt.Errorf("读取当前账号资料: %w", err)
	}
	c.mu.Lock()
	c.peers[u.ID] = &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
	if photoID := profilePhotoID(u.Photo); photoID != 0 {
		c.photos[u.ID] = photoID
	}
	c.mu.Unlock()
	return u, nil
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
func (c *client) History(ctx context.Context, chatID int64, limit int) ([]*tg.Message, error) {
	return c.history(ctx, chatID, 0, 0, limit)
}

// HistoryBefore 取 minID（当前窗口最老一条）之前（更早）的紧邻一页，按时间
// 升序返回。参照 tdesktop：messages.getHistory 用 offset_id = minMsgId、
// add_offset = 0；offset_id 排他（返回 ID 更小的），因此正好取紧邻的更早一页，
// 不重复、不跳段。普通翻页不用 offset_date，否则会在日期边界跳过中间消息。
func (c *client) HistoryBefore(ctx context.Context, chatID int64, minID int64, limit int) ([]*tg.Message, error) {
	return c.history(ctx, chatID, minID, 0, limit)
}

// HistoryAfter 取 maxID（当前窗口最新一条）之后（更新）的紧邻一页，按时间
// 升序返回。参照 tdesktop：offset_id = maxMsgId+1、add_offset = -limit，取紧贴
// 该条之后的更晚一页；若用 MinID 会一下跳到最新一批、跳过中间几个月。
func (c *client) HistoryAfter(ctx context.Context, chatID int64, maxID int64, limit int) ([]*tg.Message, error) {
	return c.history(ctx, chatID, maxID+1, -limit, limit)
}

// HistoryFrom 从 offsetID 这条消息（含）开始往更早方向取 limit 条，按时间升序返回。
func (c *client) HistoryFrom(ctx context.Context, chatID int64, offsetID int64, limit int) ([]*tg.Message, error) {
	return c.history(ctx, chatID, offsetID+1, 0, limit)
}

// HistoryAround 以 offsetId 消息为中心，向上/下各取约 limit/2 条（参照 Telegram
// Desktop：offsetId=第一条未读、add_offset=-limit/2），按时间升序返回。
// 这样第一条未读大致位于窗口中部，上方是已读历史、下方是未读。
func (c *client) HistoryAround(ctx context.Context, chatID int64, offsetID int64, limit int) ([]*tg.Message, error) {
	return c.history(ctx, chatID, offsetID+1, -(limit / 2), limit)
}

func (c *client) history(ctx context.Context, chatID int64, offsetID int64, addOffset int, limit int) ([]*tg.Message, error) {
	started := time.Now()
	slog.Info("telegram history fetch", "chat_id", chatID, "offset_id", offsetID,
		"add_offset", addOffset, "limit", limit)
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
	if offsetID > 0 {
		// offset_id 排他：返回比它更早的消息。调用方按 tdesktop 的语义传最终
		// 值（往上 minID、往下 maxID+1 配 add_offset=-limit），普通翻页不设
		// offset_date / min_id / max_id，避免按日期或按最小 ID 跳段。
		request.OffsetID = int(offsetID)
		request.AddOffset = addOffset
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
	out := make([]*tg.Message, 0, len(msgs))
	for _, m := range msgs {
		msg, ok := m.(*tg.Message)
		if !ok {
			// service message 等没有文本内容，正式版不展示。
			continue
		}
		if msg.FromID == nil && hasSelf {
			msg.SetFromID(&tg.PeerUser{UserID: selfID})
		}
		out = append(out, msg)
	}
	// 服务端按时间倒序返回，store 的分页语义是升序。
	slices.Reverse(out)
	slog.Info("telegram history fetch ok", "chat_id", chatID, "count", len(out), "elapsed_ms", time.Since(started).Milliseconds())
	return out, nil
}

// SendText 发送文本消息，返回服务端确认后的消息（AC-05）。
func (c *client) SendText(ctx context.Context, chatID int64, text string) (*tg.Message, error) {
	started := time.Now()
	slog.Info("telegram send_text", "chat_id", chatID, "text_len", len(text))
	p, err := c.peer(chatID)
	if err != nil {
		slog.Error("telegram send_text peer lookup failed", "chat_id", chatID, "err", err)
		return nil, err
	}
	randomID, err := newRandomID()
	if err != nil {
		slog.Error("telegram send_text random id failed", "chat_id", chatID, "err", err)
		return nil, fmt.Errorf("生成消息随机 ID: %w", err)
	}
	res, err := c.raw.API().MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{
		Peer:     p,
		Message:  text,
		RandomID: randomID,
	})
	if err != nil {
		slog.Error("telegram send_text failed", "chat_id", chatID, "err", err, "elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("发送消息: %w", err)
	}

	msg := &tg.Message{
		Out:     true,
		Message: text,
		PeerID:  peerIDForInputPeer(p, chatID),
		Date:    int(time.Now().Unix()),
	}
	if selfID, _, ok := c.raw.SelfID(); ok {
		msg.SetFromID(&tg.PeerUser{UserID: selfID})
	}
	if id, date, ok := sentMessageInfo(res); ok {
		msg.ID = id
		if date > 0 {
			msg.Date = date
		}
	}
	slog.Info("telegram send_text ok", "chat_id", chatID, "id", msg.ID, "elapsed_ms", time.Since(started).Milliseconds())
	return msg, nil
}

// peerIDForInputPeer 按已解析的 InputPeer 类型构造消息 PeerID。
func peerIDForInputPeer(p tg.InputPeerClass, chatID int64) tg.PeerClass {
	switch p.(type) {
	case *tg.InputPeerChat:
		return &tg.PeerChat{ChatID: chatID}
	case *tg.InputPeerChannel:
		return &tg.PeerChannel{ChannelID: chatID}
	default:
		return &tg.PeerUser{UserID: chatID}
	}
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

func newRandomID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}
