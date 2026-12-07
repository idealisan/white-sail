package cache

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
)

// 实体缓存同样只搬运 TL 原始字节（domain.RawUser / RawChat），
// 编码由 telegram 适配器完成（含 tg.Chat / tg.Channel 的 Photo 补空），
// 解码失败的清理也由适配器在取出后负责。

func (s *sqliteStore) SaveUsers(ctx context.Context, users ...domain.RawUser) error {
	start := time.Now()
	if len(users) == 0 {
		return nil
	}
	for i, u := range users {
		if len(u.Raw) == 0 {
			return logError(actionSaveUsers, "用户缺少 TL 原始字节", sql.ErrNoRows, "index", i, "user_id", u.ID)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return logError(actionSaveUsers, "开始保存用户事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveUsers) }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO user(id, username, raw, updated_at)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			username = excluded.username,
			raw = excluded.raw,
			updated_at = excluded.updated_at`)
	if err != nil {
		return logError(actionSaveUsers, "准备保存用户语句失败", err)
	}
	defer stmt.Close()
	now := time.Now().Unix()
	for _, u := range users {
		if _, err := stmt.ExecContext(ctx, u.ID, u.Username, u.Raw, now); err != nil {
			return logError(actionSaveUsers, "写入用户失败", err, "user_id", u.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveUsers, "提交用户事务失败", err)
	}
	slog.Default().Info("用户保存完成", "action", actionSaveUsers, "count", len(users),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) FindUser(ctx context.Context, id int64) (domain.RawUser, bool, error) {
	start := time.Now()
	var u domain.RawUser
	err := s.db.QueryRowContext(ctx, `SELECT id, username, raw FROM user WHERE id = ?`, id).
		Scan(&u.ID, &u.Username, &u.Raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return domain.RawUser{}, false, nil
		}
		return domain.RawUser{}, false, logError(actionFindUser, "读取用户失败", err, "user_id", id)
	}
	slog.Default().Debug("用户读取完成", "action", actionFindUser, "user_id", id,
		"raw_len", len(u.Raw), "duration_ms", time.Since(start).Milliseconds())
	return u, true, nil
}

// SaveChats 原样写入 RawChat；raw 写入时自带构造器 ID，
// 解码还原具体类型由 telegram 适配器用 tg.DecodeChat 完成。
func (s *sqliteStore) SaveChats(ctx context.Context, chats ...domain.RawChat) error {
	start := time.Now()
	if len(chats) == 0 {
		return nil
	}
	for i, c := range chats {
		if len(c.Raw) == 0 {
			return logError(actionSaveChats, "会话缺少 TL 原始字节", sql.ErrNoRows, "index", i, "chat_id", c.ID)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return logError(actionSaveChats, "开始保存会话事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveChats) }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO chat(id, title, raw)
		VALUES(?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			raw = excluded.raw`)
	if err != nil {
		return logError(actionSaveChats, "准备保存会话语句失败", err)
	}
	defer stmt.Close()
	for _, c := range chats {
		if _, err := stmt.ExecContext(ctx, c.ID, c.Title, c.Raw); err != nil {
			return logError(actionSaveChats, "写入会话失败", err, "chat_id", c.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveChats, "提交会话事务失败", err)
	}
	slog.Default().Info("会话保存完成", "action", actionSaveChats, "count", len(chats),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) FindChat(ctx context.Context, id int64) (domain.RawChat, bool, error) {
	start := time.Now()
	var c domain.RawChat
	err := s.db.QueryRowContext(ctx, `SELECT id, title, raw FROM chat WHERE id = ?`, id).
		Scan(&c.ID, &c.Title, &c.Raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return domain.RawChat{}, false, nil
		}
		return domain.RawChat{}, false, logError(actionFindChat, "读取会话失败", err, "chat_id", id)
	}
	slog.Default().Debug("会话读取完成", "action", actionFindChat, "chat_id", id,
		"raw_len", len(c.Raw), "duration_ms", time.Since(start).Milliseconds())
	return c, true, nil
}
