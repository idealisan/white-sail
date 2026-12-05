package store

// outbox.go 实现主库中的草稿与未发消息（docs/026 §3）：
//   - drafts：每个会话一条输入草稿，切换会话与退出时保存，重启后回填输入框；
//   - outbox：发送中 / 发送失败的文本消息，进程退出不丢失，重启后按 failed 恢复。
//
// 两者都是用户数据，属于主库；剪贴板 / 媒体等不含在本次范围。

import (
	"errors"
	"log/slog"
	"strings"
	"time"
)

// 草稿与未发消息的日志 action。
const (
	actionDrafts      = "store.Drafts"
	actionSaveDraft   = "store.SaveDraft"
	actionDeleteDraft = "store.DeleteDraft"
	actionOutbox      = "store.Outbox"
	actionSaveOutbox  = "store.SaveOutbox"
	actionDeleteOut   = "store.DeleteOutbox"
)

// OutboxStatus 是未发消息的本地状态。
type OutboxStatus string

const (
	// OutboxSending 表示发送请求还没结束；进程重启后视为失败（可重试）。
	OutboxSending OutboxStatus = "sending"
	// OutboxFailed 表示发送失败，等待用户重试或删除。
	OutboxFailed OutboxStatus = "failed"
)

// OutboxMessage 是 outbox 中的一条文本消息。
// LocalID 是本地递增 ID，App 侧把它当作 tg.Message.ID 的负值使用，不占用服务端 ID。
type OutboxMessage struct {
	LocalID   int64
	ChatID    int64
	Text      string
	Status    OutboxStatus
	CreatedAt int64
}

// Draft 是一个会话的输入草稿。
type Draft struct {
	ChatID    int64
	Text      string
	UpdatedAt int64
}

// SaveDraft 写入草稿；text 为空时删除该会话的草稿行。
func (s *sqliteStore) SaveDraft(chatID int64, text string, updatedAt int64) error {
	if chatID == 0 {
		return logError(actionSaveDraft, "chatID 不能为空", errors.New("empty chatID"))
	}
	if updatedAt == 0 {
		updatedAt = time.Now().UnixMilli()
	}
	if strings.TrimSpace(text) == "" {
		return s.DeleteDraft(chatID)
	}
	_, err := s.db.Exec(`INSERT INTO drafts (chat_id, text, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(chat_id) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at`,
		chatID, text, updatedAt)
	if err != nil {
		return logError(actionSaveDraft, "写入草稿失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("草稿已保存", "action", actionSaveDraft, "chat_id", chatID, "text_len", len(text))
	return nil
}

// DeleteDraft 删除会话草稿；行不存在时视为成功。
func (s *sqliteStore) DeleteDraft(chatID int64) error {
	if _, err := s.db.Exec(`DELETE FROM drafts WHERE chat_id = ?`, chatID); err != nil {
		return logError(actionDeleteDraft, "删除草稿失败", err, "chat_id", chatID)
	}
	return nil
}

// Drafts 返回全部草稿，按更新时间升序（重启回填时顺序稳定）。
func (s *sqliteStore) Drafts() ([]Draft, error) {
	rows, err := s.db.Query(`SELECT chat_id, text, updated_at FROM drafts ORDER BY updated_at ASC, chat_id ASC`)
	if err != nil {
		return nil, logError(actionDrafts, "读取草稿失败", err)
	}
	defer rows.Close()
	out := make([]Draft, 0)
	for rows.Next() {
		var d Draft
		if err := rows.Scan(&d.ChatID, &d.Text, &d.UpdatedAt); err != nil {
			return nil, logError(actionDrafts, "扫描草稿失败", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, logError(actionDrafts, "遍历草稿失败", err)
	}
	slog.Default().Info("草稿读取完成", "action", actionDrafts, "count", len(out))
	return out, nil
}

// SaveOutbox 插入或更新一条未发消息；LocalID 为 0 时插入并回填新 ID。
func (s *sqliteStore) SaveOutbox(msg OutboxMessage) (int64, error) {
	if msg.ChatID == 0 {
		return 0, logError(actionSaveOutbox, "chatID 不能为空", errors.New("empty chatID"))
	}
	status := msg.Status
	if status == "" {
		status = OutboxSending
	}
	if msg.CreatedAt == 0 {
		msg.CreatedAt = time.Now().Unix()
	}
	if msg.LocalID == 0 {
		res, err := s.db.Exec(`INSERT INTO outbox (chat_id, text, status, created_at) VALUES(?, ?, ?, ?)`,
			msg.ChatID, msg.Text, string(status), msg.CreatedAt)
		if err != nil {
			return 0, logError(actionSaveOutbox, "写入未发消息失败", err, "chat_id", msg.ChatID)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return 0, logError(actionSaveOutbox, "读取未发消息 ID 失败", err, "chat_id", msg.ChatID)
		}
		return id, nil
	}
	_, err := s.db.Exec(`UPDATE outbox SET chat_id = ?, text = ?, status = ? WHERE local_id = ?`,
		msg.ChatID, msg.Text, string(status), msg.LocalID)
	if err != nil {
		return 0, logError(actionSaveOutbox, "更新未发消息失败", err, "chat_id", msg.ChatID, "local_id", msg.LocalID)
	}
	return msg.LocalID, nil
}

// DeleteOutbox 删除一条未发消息；行不存在时视为成功。
func (s *sqliteStore) DeleteOutbox(localID int64) error {
	if _, err := s.db.Exec(`DELETE FROM outbox WHERE local_id = ?`, localID); err != nil {
		return logError(actionDeleteOut, "删除未发消息失败", err, "local_id", localID)
	}
	return nil
}

// Outbox 返回全部未发消息，按写入顺序排列。
//
// 进程内遗留的 sending 状态说明上次退出时请求还没结束，此时改为 failed：
// 服务端可能已收到，一味重发会产生重复消息，交给用户决定是否重试。
func (s *sqliteStore) Outbox() ([]OutboxMessage, error) {
	if _, err := s.db.Exec(`UPDATE outbox SET status = ? WHERE status = ?`,
		string(OutboxFailed), string(OutboxSending)); err != nil {
		return nil, logError(actionOutbox, "重置未完成的未发消息失败", err)
	}
	rows, err := s.db.Query(`SELECT local_id, chat_id, text, status, created_at FROM outbox ORDER BY local_id ASC`)
	if err != nil {
		return nil, logError(actionOutbox, "读取未发消息失败", err)
	}
	defer rows.Close()
	out := make([]OutboxMessage, 0)
	for rows.Next() {
		var m OutboxMessage
		var status string
		if err := rows.Scan(&m.LocalID, &m.ChatID, &m.Text, &status, &m.CreatedAt); err != nil {
			return nil, logError(actionOutbox, "扫描未发消息失败", err)
		}
		m.Status = OutboxStatus(status)
		if m.Status != OutboxFailed {
			m.Status = OutboxFailed
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, logError(actionOutbox, "遍历未发消息失败", err)
	}
	slog.Default().Info("未发消息读取完成", "action", actionOutbox, "count", len(out))
	return out, nil
}
