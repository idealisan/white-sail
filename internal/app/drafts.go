package app

// drafts.go 接主库的草稿与未发消息（docs/026 §3 S2 的读写部分）：
//   - 草稿：输入框文本变化 / 切换会话时写入 drafts 表，打开会话时回填 view.DraftText；
//   - 未发消息：发送时写 outbox（sending），成功后删除，失败置 failed；
//     重启时把遗留的 sending 统一转为 failed，按普通乐观消息显示并可重试。
//
// 只记录 chat_id / local_id / 文本长度等元数据，不打印消息内容。

import (
	"log/slog"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/view"
)

// 草稿与未发消息的日志 action。
const (
	actionDraftSave = "app.draft_save"
	actionOutbox    = "app.outbox"
)

// OnDraftChanged 保存当前会话草稿；text 为空即删除。
func (a *App) OnDraftChanged(chatID int64, text string) {
	if chatID == 0 || a.st == nil {
		return
	}
	if err := a.st.SaveDraft(chatID, text, 0); err != nil {
		slog.Warn("保存草稿失败", "action", actionDraftSave, "chat_id", chatID, "text_len", len(text), "err", err)
		return
	}
	slog.Debug("草稿已保存", "action", actionDraftSave, "chat_id", chatID, "text_len", len(text))
}

// draftText 读取会话草稿；没有草稿时返回空串。
func (a *App) draftText(chatID int64) string {
	if a.st == nil {
		return ""
	}
	drafts, err := a.st.Drafts()
	if err != nil {
		slog.Warn("读取草稿失败", "action", actionDraftSave, "chat_id", chatID, "err", err)
		return ""
	}
	for _, d := range drafts {
		if d.ChatID == chatID {
			return d.Text
		}
	}
	return ""
}

// restoreOutbox 在启动时把主库里的未发消息恢复成内存中的失败消息，
// 用户重启后仍能在会话里看到它们并选择重发或丢弃。
func (a *App) restoreOutbox() {
	if a.st == nil {
		return
	}
	msgs, err := a.st.Outbox()
	if err != nil {
		slog.Warn("恢复未发消息失败", "action", actionOutbox, "err", err)
		return
	}
	if len(msgs) == 0 {
		return
	}
	a.mu.Lock()
	for _, m := range msgs {
		if m.ChatID == 0 || m.Text == "" {
			continue
		}
		status := view.MessageFailed
		msg := &tg.Message{
			ID:      int(-m.LocalID),
			Message: m.Text,
			Date:    int(m.CreatedAt),
			Out:     true,
			PeerID:  peerIDFor(m.ChatID),
		}
		a.pending[m.ChatID] = append(a.pending[m.ChatID], pendingMsg{
			msg: msg, status: status, localID: m.LocalID,
		})
	}
	a.mu.Unlock()
	slog.Info("未发消息已恢复", "action", actionOutbox, "count", len(msgs))
}

// saveOutboxSending 在发出前记录一条未发消息，返回 outbox 的本地 ID。
func (a *App) saveOutboxSending(chatID int64, text string, createdAt int) int64 {
	if a.st == nil {
		return 0
	}
	id, err := a.st.SaveOutbox(store.OutboxMessage{
		ChatID:    chatID,
		Text:      text,
		Status:    store.OutboxSending,
		CreatedAt: int64(createdAt),
	})
	if err != nil {
		slog.Warn("记录未发消息失败", "action", actionOutbox, "chat_id", chatID, "text_len", len(text), "err", err)
		return 0
	}
	return id
}

// markOutboxFailed 把未发消息标记为失败，重启后仍能恢复。
func (a *App) markOutboxFailed(chatID, localID int64, text string) {
	if a.st == nil || localID == 0 {
		return
	}
	if _, err := a.st.SaveOutbox(store.OutboxMessage{
		LocalID: localID, ChatID: chatID, Text: text, Status: store.OutboxFailed,
	}); err != nil {
		slog.Warn("标记未发消息失败", "action", actionOutbox, "chat_id", chatID, "local_id", localID, "err", err)
	}
}

// deleteOutbox 删除已发出的未发消息。
func (a *App) deleteOutbox(localID int64) {
	if a.st == nil || localID == 0 {
		return
	}
	if err := a.st.DeleteOutbox(localID); err != nil {
		slog.Warn("删除未发消息失败", "action", actionOutbox, "local_id", localID, "err", err)
	}
}

// OnRetrySend 重发一条失败消息：复用本地消息 ID 与文本，重新走发送流程。
func (a *App) OnRetrySend(chatID int64, messageID int64) {
	a.mu.Lock()
	var target *pendingMsg
	for i := range a.pending[chatID] {
		if int64(a.pending[chatID][i].msg.ID) == messageID &&
			a.pending[chatID][i].status == view.MessageFailed {
			target = &a.pending[chatID][i]
			break
		}
	}
	if target == nil {
		a.mu.Unlock()
		return
	}
	text := target.msg.Message
	localID := target.localID
	target.status = view.MessageSending
	a.mu.Unlock()
	// 重新发送前把主库记录改回 sending，进程中断时仍会被当作失败恢复。
	if a.st != nil && localID != 0 {
		if _, err := a.st.SaveOutbox(store.OutboxMessage{
			LocalID: localID, ChatID: chatID, Text: text, Status: store.OutboxSending,
		}); err != nil {
			slog.Warn("重置未发消息状态失败", "action", actionOutbox, "chat_id", chatID, "local_id", localID, "err", err)
		}
	}
	a.refreshMessages(chatID)
	slog.Info("重发未发消息", "action", actionOutbox, "chat_id", chatID, "message_id", messageID, "text_len", len(text))
	a.sendPending(chatID, messageID, localID, text)
}

// OnDiscardSend 丢弃一条失败消息（同时删除主库里的未发消息）。
func (a *App) OnDiscardSend(chatID int64, messageID int64) {
	a.mu.Lock()
	localID := int64(0)
	items := a.pending[chatID]
	out := items[:0]
	for _, p := range items {
		if int64(p.msg.ID) == messageID && p.status == view.MessageFailed {
			localID = p.localID
			continue
		}
		out = append(out, p)
	}
	a.pending[chatID] = out
	a.mu.Unlock()
	a.deleteOutbox(localID)
	a.refreshMessages(chatID)
	slog.Info("丢弃未发消息", "action", actionOutbox, "chat_id", chatID, "message_id", messageID)
}
