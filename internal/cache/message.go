package cache

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// EncodeMessage 把 tg.Message 编码为 TL 二进制。
func EncodeMessage(m *tg.Message) ([]byte, error) {
	if m == nil {
		return nil, sql.ErrNoRows
	}
	var b bin.Buffer
	if err := m.Encode(&b); err != nil {
		return nil, err
	}
	return append([]byte(nil), b.Buf...), nil
}

// DecodeMessage 从 TL 二进制还原 tg.Message。
func DecodeMessage(raw []byte) (*tg.Message, error) {
	var m tg.Message
	var b bin.Buffer
	b.ResetTo(raw)
	if err := m.Decode(&b); err != nil {
		return nil, err
	}
	return &m, nil
}

// messageMeta 是从 tg.Message 提取出的索引列，不参与业务判断。
type messageMeta struct {
	chatID   int64
	id       int
	date     int
	senderID int64
	outgoing bool
	kind     string
}

func extractMessageMeta(m *tg.Message) messageMeta {
	meta := messageMeta{kind: domain.Kind(m.Media)}
	if m == nil {
		return meta
	}
	meta.id = m.ID
	meta.date = m.Date
	meta.outgoing = m.Out
	switch p := m.PeerID.(type) {
	case *tg.PeerUser:
		meta.chatID = p.UserID
	case *tg.PeerChat:
		meta.chatID = p.ChatID
	case *tg.PeerChannel:
		meta.chatID = p.ChannelID
	}
	switch p := m.FromID.(type) {
	case *tg.PeerUser:
		meta.senderID = p.UserID
	case *tg.PeerChat:
		meta.senderID = p.ChatID
	case *tg.PeerChannel:
		meta.senderID = p.ChannelID
	}
	return meta
}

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

// decodeOrDelete 解码 raw；解码失败即删除该行并视为未命中。
func (s *sqliteStore) decodeOrDelete(ctx context.Context, chatID int64, id int, raw []byte) (*tg.Message, bool) {
	m, err := DecodeMessage(raw)
	if err != nil {
		slog.Default().Warn("消息解码失败，删除缓存条目", "action", actionLoadMessage,
			"chat_id", chatID, "message_id", id, "raw_len", len(raw), "err", err)
		if delErr := s.DeleteMessage(ctx, chatID, id); delErr != nil {
			slog.Default().Warn("删除损坏消息失败", "action", actionLoadMessage,
				"chat_id", chatID, "message_id", id, "err", delErr)
		}
		return nil, false
	}
	return m, true
}

func (s *sqliteStore) LoadMessage(ctx context.Context, chatID int64, id int) (*tg.Message, bool, error) {
	start := time.Now()
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT raw FROM message WHERE chat_id = ? AND id = ?`, chatID, id).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, logError(actionLoadMessage, "读取消息失败", err, "chat_id", chatID, "message_id", id)
	}
	m, ok := s.decodeOrDelete(ctx, chatID, id, raw)
	if !ok {
		return nil, false, nil
	}
	// 更新时间戳（失败不影响命中结果）。
	if _, err := s.db.ExecContext(ctx, `UPDATE message SET last_access = ? WHERE chat_id = ? AND id = ?`,
		time.Now().Unix(), chatID, id); err != nil {
		slog.Default().Warn("更新消息访问时间失败", "action", actionLoadMessage,
			"chat_id", chatID, "message_id", id, "err", err)
	}
	slog.Default().Debug("消息读取完成", "action", actionLoadMessage, "chat_id", chatID,
		"message_id", id, "raw_len", len(raw), "duration_ms", time.Since(start).Milliseconds())
	return m, true, nil
}

func (s *sqliteStore) SaveMessages(ctx context.Context, msgs ...*tg.Message) error {
	start := time.Now()
	if len(msgs) == 0 {
		return nil
	}
	raws := make([][]byte, len(msgs))
	for i, m := range msgs {
		if m == nil {
			return logError(actionSaveMessages, "消息为空", sql.ErrNoRows, "index", i)
		}
		raw, err := EncodeMessage(m)
		if err != nil {
			return logError(actionSaveMessages, "编码消息失败", err, "index", i, "message_id", m.ID)
		}
		raws[i] = raw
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
	for i, m := range msgs {
		meta := extractMessageMeta(m)
		if _, err := stmt.ExecContext(ctx, meta.chatID, meta.id, meta.date, meta.senderID,
			boolInt(meta.outgoing), meta.kind, raws[i], now, now); err != nil {
			return logError(actionSaveMessages, "写入消息失败", err,
				"chat_id", meta.chatID, "message_id", meta.id)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveMessages, "提交消息事务失败", err)
	}
	slog.Default().Info("消息保存完成", "action", actionSaveMessages, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// scanMessages 按 (chat_id, id, raw) 顺序扫描查询结果，并逐个解码。
// 解码失败的行会被删除并跳过，视为未命中。
func (s *sqliteStore) scanMessages(ctx context.Context, rows *sql.Rows) ([]*tg.Message, error) {
	var result []*tg.Message
	for rows.Next() {
		var chatID int64
		var id int
		var raw []byte
		if err := rows.Scan(&chatID, &id, &raw); err != nil {
			return nil, err
		}
		m, ok := s.decodeOrDelete(ctx, chatID, id, raw)
		if !ok {
			continue
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// History 返回某会话最近 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) History(ctx context.Context, chatID int64, limit int) ([]*tg.Message, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	// 先按日期倒序取最近 limit 条，再反转成升序。
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, raw FROM (
		SELECT chat_id, id, raw, date FROM message WHERE chat_id = ?
		ORDER BY date DESC, id DESC LIMIT ?) ORDER BY date ASC, id ASC`, chatID, limit)
	if err != nil {
		return nil, logError(actionHistory, "读取历史消息失败", err, "chat_id", chatID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanMessages(ctx, rows)
	if err != nil {
		return nil, logError(actionHistory, "扫描历史消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("历史消息读取完成", "action", actionHistory, "chat_id", chatID,
		"limit", limit, "count", len(msgs), "duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LoadBefore 返回 id < beforeID 的最近 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) LoadBefore(ctx context.Context, chatID int64, beforeID int, limit int) ([]*tg.Message, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, raw FROM (
		SELECT chat_id, id, raw, date FROM message WHERE chat_id = ? AND id < ?
		ORDER BY date DESC, id DESC LIMIT ?) ORDER BY date ASC, id ASC`, chatID, beforeID, limit)
	if err != nil {
		return nil, logError(actionLoadBefore, "读取更早消息失败", err,
			"chat_id", chatID, "before_id", beforeID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanMessages(ctx, rows)
	if err != nil {
		return nil, logError(actionLoadBefore, "扫描更早消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("更早消息读取完成", "action", actionLoadBefore, "chat_id", chatID,
		"before_id", beforeID, "limit", limit, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LoadAfter 返回 id > afterID 的最早 limit 条消息，按 (Date, ID) 升序。
func (s *sqliteStore) LoadAfter(ctx context.Context, chatID int64, afterID int, limit int) ([]*tg.Message, error) {
	start := time.Now()
	if limit <= 0 {
		limit = defaultPageSize
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_id, id, raw FROM message
		WHERE chat_id = ? AND id > ? ORDER BY date ASC, id ASC LIMIT ?`, chatID, afterID, limit)
	if err != nil {
		return nil, logError(actionLoadAfter, "读取更新消息失败", err,
			"chat_id", chatID, "after_id", afterID, "limit", limit)
	}
	defer rows.Close()
	msgs, err := s.scanMessages(ctx, rows)
	if err != nil {
		return nil, logError(actionLoadAfter, "扫描更新消息失败", err, "chat_id", chatID)
	}
	slog.Default().Debug("更新消息读取完成", "action", actionLoadAfter, "chat_id", chatID,
		"after_id", afterID, "limit", limit, "count", len(msgs),
		"duration_ms", time.Since(start).Milliseconds())
	return msgs, nil
}

// LastMessage 返回 chats.last_message_id 指向的那条消息；未命中返回 nil。
func (s *sqliteStore) LastMessage(ctx context.Context, chatID int64, id int) (*tg.Message, error) {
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
	return m, nil
}
