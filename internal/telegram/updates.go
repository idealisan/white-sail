package telegram

import (
	"context"
	"log/slog"
	"sync"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// updateHandler 实现 telegram.UpdateHandler，把 gotd/td 更新转成 (chatID, *domain.Message) 投递（AC-06）。
// 回调通过缓冲 channel 串行投递，避免在 gotd/td 的 update goroutine 中做阻塞操作。
// tg→domain 转换在投递前完成，gotd 类型不跨出本包。
type updateHandler struct {
	mu     sync.RWMutex
	cb     func(chatID int64, m *domain.Message)
	ch     chan updateMessage
	client *client
}

type updateMessage struct {
	chatID int64
	msg    *domain.Message
}

func newUpdateHandler() *updateHandler {
	h := &updateHandler{ch: make(chan updateMessage, 256)}
	go h.deliver()
	return h
}

func (h *updateHandler) bind(c *client) {
	h.mu.Lock()
	h.client = c
	h.mu.Unlock()
}

func (h *updateHandler) SetCallback(cb func(chatID int64, m *domain.Message)) {
	h.mu.Lock()
	h.cb = cb
	h.mu.Unlock()
}

func (h *updateHandler) deliver() {
	for item := range h.ch {
		h.mu.RLock()
		cb := h.cb
		h.mu.RUnlock()
		if cb != nil {
			cb(item.chatID, item.msg)
		}
	}
}

func (h *updateHandler) Handle(ctx context.Context, u tg.UpdatesClass) error {
	slog.Debug("telegram update received", "type", u.TypeName())
	msgs, users, chats := splitUpdates(u)

	h.mu.RLock()
	c := h.client
	h.mu.RUnlock()
	if c == nil {
		slog.Warn("telegram update dropped: client not bound")
		return nil
	}
	c.mu.Lock()
	c.cacheUsersChats(users, chats)
	c.mu.Unlock()

	selfID, hasSelf := c.selfInfo()
	for _, m := range msgs {
		msg, ok := m.(*tg.Message)
		if !ok {
			// service message 等没有文本内容，正式版不展示。
			continue
		}
		chatID := idFromPeer(msg.PeerID)
		if chatID == 0 && hasSelf {
			chatID = selfID
		}
		if msg.FromID == nil && hasSelf {
			msg.SetFromID(&tg.PeerUser{UserID: selfID})
		}
		// 只记元数据，不记消息正文。
		slog.Info("telegram update message", "id", msg.ID, "chat_id", chatID, "outgoing", msg.Out)
		select {
		case h.ch <- updateMessage{chatID: chatID, msg: messageFromTG(msg)}:
		default:
			slog.Warn("telegram update callback queue full", "id", msg.ID, "chat_id", chatID)
		}
	}
	return nil
}

func splitUpdates(u tg.UpdatesClass) ([]tg.MessageClass, []tg.UserClass, []tg.ChatClass) {
	switch v := u.(type) {
	case *tg.Updates:
		return collectUpdateMessages(v.Updates), v.Users, v.Chats
	case *tg.UpdatesCombined:
		return collectUpdateMessages(v.Updates), v.Users, v.Chats
	case *tg.UpdateShortMessage:
		m := &tg.Message{
			Out:     v.Out,
			ID:      v.ID,
			PeerID:  &tg.PeerUser{UserID: v.UserID},
			FromID:  &tg.PeerUser{UserID: v.UserID},
			Message: v.Message,
			Date:    v.Date,
		}
		return []tg.MessageClass{m}, nil, nil
	case *tg.UpdateShortChatMessage:
		m := &tg.Message{
			Out:     v.Out,
			ID:      v.ID,
			PeerID:  &tg.PeerChat{ChatID: v.ChatID},
			FromID:  &tg.PeerUser{UserID: v.FromID},
			Message: v.Message,
			Date:    v.Date,
		}
		return []tg.MessageClass{m}, nil, nil
	case *tg.UpdateShort:
		return collectUpdateMessages([]tg.UpdateClass{v.Update}), nil, nil
	case *tg.UpdatesTooLong:
		slog.Warn("telegram updates too long, 首版暂不做 getDifference 补偿")
	}
	return nil, nil, nil
}

func collectUpdateMessages(updates []tg.UpdateClass) []tg.MessageClass {
	var out []tg.MessageClass
	for _, u := range updates {
		switch v := u.(type) {
		case *tg.UpdateNewMessage:
			if v.Message != nil {
				out = append(out, v.Message)
			}
		case *tg.UpdateNewChannelMessage:
			if v.Message != nil {
				out = append(out, v.Message)
			}
		}
	}
	return out
}
