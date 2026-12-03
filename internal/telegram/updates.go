package telegram

import (
	"context"
	"log/slog"
	"sync"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// updateHandler 实现 telegram.UpdateHandler，把 gotd/td 更新转成 domain.Message（AC-06）。
// 回调通过缓冲 channel 串行投递，避免在 gotd/td 的 update goroutine 中做阻塞操作。
type updateHandler struct {
	mu     sync.RWMutex
	cb     func(domain.Message)
	ch     chan domain.Message
	client *client
}

func newUpdateHandler() *updateHandler {
	h := &updateHandler{ch: make(chan domain.Message, 256)}
	go h.deliver()
	return h
}

func (h *updateHandler) bind(c *client) {
	h.mu.Lock()
	h.client = c
	h.mu.Unlock()
}

func (h *updateHandler) SetCallback(cb func(domain.Message)) {
	h.mu.Lock()
	h.cb = cb
	h.mu.Unlock()
}

func (h *updateHandler) deliver() {
	for msg := range h.ch {
		h.mu.RLock()
		cb := h.cb
		h.mu.RUnlock()
		if cb != nil {
			cb(msg)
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

	selfID, _, hasSelf := c.raw.SelfID()
	for _, m := range msgs {
		dm, ok := messageFromTG(m)
		if !ok {
			continue
		}
		if dm.ChatID == 0 {
			dm.ChatID = dm.SenderID
		}
		if hasSelf && dm.Outgoing {
			dm.SenderID = selfID
		}
		if dm.SenderID == 0 && hasSelf {
			dm.SenderID = selfID
		}
		slog.Info("telegram update message", "id", dm.ID, "chat_id", dm.ChatID,
			"sender_id", dm.SenderID, "outgoing", dm.Outgoing)
		select {
		case h.ch <- dm:
		default:
			slog.Warn("telegram update callback queue full", "id", dm.ID, "chat_id", dm.ChatID)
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
		slog.Warn("telegram updates too long, MVP 暂不做 getDifference 补偿")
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
