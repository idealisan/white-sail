package cache

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
)

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *sqliteStore) DeleteMessage(ctx context.Context, chatID int64, id int) error {
	start := time.Now()
	_, err := s.db.ExecContext(ctx, `DELETE FROM message WHERE chat_id = ? AND id = ?`, chatID, id)
	if err != nil {
		return logError(actionDeleteMsg, "删除消息失败", err, "chat_id", chatID, "message_id", id)
	}
	slog.Default().Debug("消息已删除", "action", actionDeleteMsg, "chat_id", chatID,
		"message_id", id, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) LoadMessage(ctx context.Context, chatID int64, id int) (domain.RawMessage, bool, error) {
	start := time.Now()
	var m domain.RawMessage
	var outgoing int
	err := s.db.QueryRowContext(ctx, `SELECT chat_id, id, date, sender_id, outgoing, kind, raw
		FROM message WHERE chat_id = ? AND id = ?`, chatID, id).
		Scan(&m.ChatID, &m.ID, &m.Date, &m.SenderID, &outgoing, &m.Kind, &m.Raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return domain.RawMessage{}, false, nil
		}
		return domain.RawMessage{}, false, logError(actionLoadMessage, "读取消息失败", err, "chat_id", chatID, "message_id", id)
	}
	m.Outgoing = outgoing != 0
	// 更新时间戳（失败不影响命中结果）。
	if _, err := s.db.ExecContext(ctx, `UPDATE message SET last_access = ? WHERE chat_id = ? AND id = ?`,
		time.Now().Unix(), chatID, id); err != nil {
		slog.Default().Warn("更新消息访问时间失败", "action", actionLoadMessage,
			"chat_id", chatID, "message_id", id, "err", err)
	}
	slog.Default().Debug("消息读取完成", "action", actionLoadMessage, "chat_id", chatID,
		"message_id", id, "raw_len", len(m.Raw), "duration_ms", time.Since(start).Milliseconds())
	return m, true, nil
}

// SaveMessages 原样写入调用方提供的元数据与 TL 原始字节；
// Raw 为空的条目报错（缓存只收全保真消息，本地乐观消息不落缓存）。
func (s *sqliteStore) SaveMessages(ctx context.Context, msgs ...domain.RawMessage) error {
	start := time.Now()
	if len(msgs) == 0 {
		return nil
	}
	for i, m := range msgs {
		if len(m.Raw) == 0 {
			return logError(actionSaveMessages, "消息缺少 TL 原始字节", sql.ErrNoRows,
				"index", i, "chat_id", m.ChatID, "message_id", m.ID)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return logError(actionSaveMessages, "开始保存消息事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveMessages) }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO message
		(chat_id, id, date, sender_id, outgoing, kind, raw, created_at, last_access)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, id) DO UPDATE SET
			date = excluded.date,
			sender_id = excluded.sender_id,
			outgoing = excluded.outgoing,
			kind = excluded.kind,
			raw = excluded.raw,
			last_access = excluded.last_access`)
	if err != nil {
		return logError(actionSaveMessages, "准备保存消息语句失败", err)
	}
	defer stmt.Close()
	now := time.Now().Unix()
	for _, m := range msgs {
		if _, err := stmt.ExecContext(ctx, m.ChatID, m.ID, m.Date, m.SenderID,
			boolInt(m.Outgoing), m.Kind, m.Raw, now, now); err != nil {
			return logError(actionSaveMessages, "写入消息失败", err,
				"chat_id", m.ChatID, "message_id", m.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveMessages, "提交消息事务失败", err)
	}
	slog.Default().Info("消息保存完成", "action", actionSaveMessages, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// scanRawMessages 按 (chat_id, id, date, sender_id, outgoing, kind, raw) 顺序扫描。
// 本包不解码 TL：raw 是否损坏由 telegram 适配器在取出后判断，再决定是否删行。
func (s *sqliteStore) scanRawMessages(rows *sql.Rows) ([]domain.RawMessage, error) {
	var result []domain.RawMessage
	for rows.Next() {
		var m domain.RawMessage
		var outgoing int
		if err := rows.Scan(&m.ChatID, &m.ID, &m.Date, &m.SenderID, &outgoing, &m.Kind, &m.Raw); err != nil {
			return nil, err
		}
		m.Outgoing = outgoing != 0
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// History 返回某会话最近 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) History(ctx context.Context, chatID int64, limit int) ([]domain.RawMessage, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	// 先按日期倒序取最近 limit 条，再反转成升序。
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, date, sender_id, outgoing, kind, raw FROM (
		SELECT chat_id, id, date, sender_id, outgoing, kind, raw FROM message WHERE chat_id = ?
		ORDER BY date DESC, id DESC LIMIT ?) ORDER BY date ASC, id ASC`, chatID, limit)
	if err != nil {
		return nil, logError(actionHistory, "读取历史消息失败", err, "chat_id", chatID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanRawMessages(rows)
	if err != nil {
		return nil, logError(actionHistory, "扫描历史消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("历史消息读取完成", "action", actionHistory, "chat_id", chatID,
		"limit", limit, "count", len(msgs), "duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LoadBefore 返回 id < beforeID 的最近 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) LoadBefore(ctx context.Context, chatID int64, beforeID int, limit int) ([]domain.RawMessage, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, date, sender_id, outgoing, kind, raw FROM (
		SELECT chat_id, id, date, sender_id, outgoing, kind, raw FROM message WHERE chat_id = ? AND id < ?
		ORDER BY date DESC, id DESC LIMIT ?) ORDER BY date ASC, id ASC`, chatID, beforeID, limit)
	if err != nil {
		return nil, logError(actionLoadBefore, "读取更早消息失败", err,
			"chat_id", chatID, "before_id", beforeID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanRawMessages(rows)
	if err != nil {
		return nil, logError(actionLoadBefore, "扫描更早消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("更早消息读取完成", "action", actionLoadBefore, "chat_id", chatID,
		"before_id", beforeID, "limit", limit, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LoadAfter 返回 id > afterID 的最早 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) LoadAfter(ctx context.Context, chatID int64, afterID int, limit int) ([]domain.RawMessage, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, date, sender_id, outgoing, kind, raw FROM message
		WHERE chat_id = ? AND id > ? ORDER BY date ASC, id ASC LIMIT ?`, chatID, afterID, limit)
	if err != nil {
		return nil, logError(actionLoadAfter, "读取更新消息失败", err,
			"chat_id", chatID, "after_id", afterID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanRawMessages(rows)
	if err != nil {
		return nil, logError(actionLoadAfter, "扫描更新消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("更新消息读取完成", "action", actionLoadAfter, "chat_id", chatID,
		"after_id", afterID, "limit", limit, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LastMessage 返回 chats.last_message_id 指向的那条消息；未命中返回 nil。
func (s *sqliteStore) LastMessage(ctx context.Context, chatID int64, id int) (*domain.RawMessage, error) {
	start := time.Now()
	if id == 0 {
		return nil, nil
	}
	m, ok, err := s.LoadMessage(ctx, chatID, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	slog.Default().Debug("最后一条消息读取完成", "action", actionLastMessage,
		"chat_id", chatID, "message_id", id, "duration_ms", time.Since(start).Milliseconds())
	return &m, nil
}
