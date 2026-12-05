package cache

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

// encodeEntity 用 bin.Buffer 编码任意 TL 实体（tg.User / tg.ChatClass 等）。
func encodeEntity(v bin.Encoder) ([]byte, error) {
	var b bin.Buffer
	if err := v.Encode(&b); err != nil {
		return nil, err
	}
	return append([]byte(nil), b.Buf...), nil
}

func (s *sqliteStore) SaveUsers(ctx context.Context, users ...*tg.User) error {
	start := time.Now()
	if len(users) == 0 {
		return nil
	}
	raws := make([][]byte, len(users))
	for i, u := range users {
		if u == nil {
			return logError(actionSaveUsers, "用户为空", sql.ErrNoRows, "index", i)
		}
		raw, err := encodeEntity(u)
		if err != nil {
			return logError(actionSaveUsers, "编码用户失败", err, "index", i)
		}
		raws[i] = raw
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
	for i, u := range users {
		username, _ := u.GetUsername()
		if _, err := stmt.ExecContext(ctx, u.GetID(), username, raws[i], now); err != nil {
			return logError(actionSaveUsers, "写入用户失败", err, "user_id", u.GetID())
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveUsers, "提交用户事务失败", err)
	}
	slog.Default().Info("用户保存完成", "action", actionSaveUsers, "count", len(users),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) FindUser(ctx context.Context, id int64) (*tg.User, bool, error) {
	start := time.Now()
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT raw FROM user WHERE id = ?`, id).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, logError(actionFindUser, "读取用户失败", err, "user_id", id)
	}
	var u tg.User
	var b bin.Buffer
	b.ResetTo(raw)
	if err := u.Decode(&b); err != nil {
		slog.Default().Warn("用户解码失败，删除缓存条目", "action", actionFindUser,
			"user_id", id, "raw_len", len(raw), "err", err)
		if _, delErr := s.db.ExecContext(ctx, `DELETE FROM user WHERE id = ?`, id); delErr != nil {
			slog.Default().Warn("删除损坏用户失败", "action", actionFindUser, "user_id", id, "err", delErr)
		}
		return nil, false, nil
	}
	slog.Default().Debug("用户读取完成", "action", actionFindUser, "user_id", id,
		"raw_len", len(raw), "duration_ms", time.Since(start).Milliseconds())
	return &u, true, nil
}

// ensureChatPhoto 保证可编码的会话对象 Photo 字段非 nil。
// tg.Chat / tg.Channel 的 Encode 遇到 nil Photo 会报错，这里浅拷贝后补空值，
// 不修改调用方传入的对象；其他类型（如 ChatForbidden）无此要求，原样返回。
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

func (s *sqliteStore) SaveChats(ctx context.Context, chats ...tg.ChatClass) error {
	start := time.Now()
	if len(chats) == 0 {
		return nil
	}
	// raw 写入时自带 TypeID（tg.ChatClass.Encode 会写入构造器 ID），
	// 解码时用 tg.DecodeChat 还原具体类型，无需单独存 TypeID 列。
	raws := make([][]byte, len(chats))
	for i, c := range chats {
		if c == nil {
			return logError(actionSaveChats, "会话为空", sql.ErrNoRows, "index", i)
		}
		// tg.Chat / tg.Channel 的 Encode 要求 Photo 非 nil；用浅拷贝补一个
		// ChatPhotoEmpty，避免修改调用方传入的对象。
		encodable := ensureChatPhoto(c)
		raw, err := encodeEntity(encodable)
		if err != nil {
			return logError(actionSaveChats, "编码会话失败", err, "index", i)
		}
		raws[i] = raw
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
	for i, c := range chats {
		title := ""
		if named, ok := c.(interface{ GetTitle() string }); ok {
			title = named.GetTitle()
		}
		if _, err := stmt.ExecContext(ctx, c.GetID(), title, raws[i]); err != nil {
			return logError(actionSaveChats, "写入会话失败", err, "chat_id", c.GetID())
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveChats, "提交会话事务失败", err)
	}
	slog.Default().Info("会话保存完成", "action", actionSaveChats, "count", len(chats),
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) FindChat(ctx context.Context, id int64) (tg.ChatClass, bool, error) {
	start := time.Now()
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT raw FROM chat WHERE id = ?`, id).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, logError(actionFindChat, "读取会话失败", err, "chat_id", id)
	}
	var b bin.Buffer
	b.ResetTo(raw)
	c, err := tg.DecodeChat(&b)
	if err != nil {
		slog.Default().Warn("会话解码失败，删除缓存条目", "action", actionFindChat,
			"chat_id", id, "raw_len", len(raw), "err", err)
		if _, delErr := s.db.ExecContext(ctx, `DELETE FROM chat WHERE id = ?`, id); delErr != nil {
			slog.Default().Warn("删除损坏会话失败", "action", actionFindChat, "chat_id", id, "err", delErr)
		}
		return nil, false, nil
	}
	slog.Default().Debug("会话读取完成", "action", actionFindChat, "chat_id", id,
		"raw_len", len(raw), "duration_ms", time.Since(start).Milliseconds())
	return c, true, nil
}

// SaveChannels 把频道 / 超级群写进 chat 表（tg.DecodeChat 能还原 Channel）。
// 频道与普通群共用一张表：id 全局唯一，raw 自带构造器 ID。
func (s *sqliteStore) SaveChannels(ctx context.Context, channels ...*tg.Channel) error {
	chats := make([]tg.ChatClass, 0, len(channels))
	for _, ch := range channels {
		if ch == nil {
			continue
		}
		chats = append(chats, ch)
	}
	return s.SaveChats(ctx, chats...)
}

// FindChannel 从 chat 表读取频道 / 超级群；实体不是频道时返回未命中。
func (s *sqliteStore) FindChannel(ctx context.Context, id int64) (*tg.Channel, bool, error) {
	c, ok, err := s.FindChat(ctx, id)
	if err != nil || !ok {
		return nil, false, err
	}
	ch, ok := c.(*tg.Channel)
	return ch, ok, nil
}

// saveFull 把 *_full 表写入（或覆盖）一行 TL 原始数据。
func (s *sqliteStore) saveFull(ctx context.Context, table, action string, id int64, v bin.Encoder) error {
	if v == nil {
		return logError(action, "全量实体为空", sql.ErrNoRows, "id", id)
	}
	raw, err := encodeEntity(v)
	if err != nil {
		return logError(action, "编码全量实体失败", err, "id", id)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO `+table+`(id, raw) VALUES(?, ?)
		ON CONFLICT(id) DO UPDATE SET raw = excluded.raw`, id, raw); err != nil {
		return logError(action, "写入全量实体失败", err, "id", id)
	}
	slog.Default().Debug("全量实体保存完成", "action", action, "id", id, "raw_len", len(raw))
	return nil
}

// loadFull 从 *_full 表读取一行 TL 原始数据；解码失败即删除并视为未命中。
func (s *sqliteStore) loadFull(ctx context.Context, table, action string, id int64,
	decode func(*bin.Buffer) error) (bool, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT raw FROM `+table+` WHERE id = ?`, id).Scan(&raw)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, logError(action, "读取全量实体失败", err, "id", id)
	}
	var b bin.Buffer
	b.ResetTo(raw)
	if err := decode(&b); err != nil {
		slog.Default().Warn("全量实体解码失败，删除缓存条目", "action", action,
			"id", id, "raw_len", len(raw), "err", err)
		if _, delErr := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id); delErr != nil {
			slog.Default().Warn("删除损坏全量实体失败", "action", action, "id", id, "err", delErr)
		}
		return false, nil
	}
	slog.Default().Debug("全量实体读取完成", "action", action, "id", id, "raw_len", len(raw))
	return true, nil
}

func (s *sqliteStore) SaveUserFull(ctx context.Context, id int64, full *tg.UserFull) error {
	return s.saveFull(ctx, "user_full", actionSaveUserFull, id, full)
}

func (s *sqliteStore) FindUserFull(ctx context.Context, id int64) (*tg.UserFull, bool, error) {
	full := &tg.UserFull{}
	ok, err := s.loadFull(ctx, "user_full", actionFindUserFull, id, full.Decode)
	if err != nil || !ok {
		return nil, false, err
	}
	return full, true, nil
}

func (s *sqliteStore) SaveChatFull(ctx context.Context, id int64, full *tg.ChatFull) error {
	return s.saveFull(ctx, "chat_full", actionSaveChatFull, id, full)
}

func (s *sqliteStore) FindChatFull(ctx context.Context, id int64) (*tg.ChatFull, bool, error) {
	full := &tg.ChatFull{}
	ok, err := s.loadFull(ctx, "chat_full", actionFindChatFull, id, full.Decode)
	if err != nil || !ok {
		return nil, false, err
	}
	return full, true, nil
}

func (s *sqliteStore) SaveChannelFull(ctx context.Context, id int64, full *tg.ChannelFull) error {
	return s.saveFull(ctx, "channel_full", actionSaveChannelFull, id, full)
}

func (s *sqliteStore) FindChannelFull(ctx context.Context, id int64) (*tg.ChannelFull, bool, error) {
	full := &tg.ChannelFull{}
	ok, err := s.loadFull(ctx, "channel_full", actionFindChannelFull, id, full.Decode)
	if err != nil || !ok {
		return nil, false, err
	}
	return full, true, nil
}
