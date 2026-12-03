// Package store 提供基于 SQLite 的本地仓储。
//
// 驱动使用 modernc.org/sqlite（纯 Go，无 cgo）。所有用户设置统一存放在
// state 表中，不生成独立配置文件。
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/idealisan/white-sail/internal/domain"

	_ "modernc.org/sqlite"
)

// state 表中的键名。
const (
	keyTheme             = "theme"
	keyNotifications     = "notifications_enabled"
	keyAPIID             = "api_id"
	keyAPIHash           = "api_hash"
	keyProxyEnabled      = "proxy_enabled"
	keyProxyList         = "proxy_list"
	defaultTheme         = "light"
	settingsKeyCount     = 6
	defaultPageSize      = 20
	defaultBusyTimeoutMS = 5000
)

// 日志 action 字段，便于从日志定位到具体仓储操作。
const (
	actionOpen         = "store.Open"
	actionClose        = "store.Close"
	actionSettings     = "store.Settings"
	actionSaveSettings = "store.SaveSettings"
	actionChats        = "store.Chats"
	actionSaveChats    = "store.SaveChats"
	actionMessages     = "store.Messages"
	actionSaveMessages = "store.SaveMessages"
)

// Store 是仓储对外固定接口。dbPath 由调用方传入，本包不依赖 internal/config。
type Store interface {
	// Settings 返回全部用户设置；缺失项返回默认值。
	Settings() (domain.Settings, error)
	// SaveSettings 以键值方式将全部设置写入 state 表（事务）。
	SaveSettings(domain.Settings) error
	// Chats 按 sort_key 降序返回全部会话。
	Chats() ([]domain.Chat, error)
	// SaveChats 按 id upsert 会话（事务）。
	SaveChats([]domain.Chat) error
	// Messages 返回 chatID 的一页消息，按时间升序。
	// before 为 Unix 秒游标：0 表示取最新一页；>0 表示只取 date < before 的消息。
	// limit <= 0 时使用默认页大小 20。
	Messages(chatID int64, before int64, limit int) ([]domain.Message, error)
	// SaveMessages 按 (chat_id, id) upsert 消息（事务）。
	SaveMessages([]domain.Message) error
	Close() error
}

type sqliteStore struct {
	db *sql.DB
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY,
		first_name TEXT NOT NULL DEFAULT '',
		last_name TEXT NOT NULL DEFAULT '',
		username TEXT NOT NULL DEFAULT '',
		display_name TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS chats (
		id INTEGER PRIMARY KEY,
		type TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		last_message_id INTEGER NOT NULL DEFAULT 0,
		unread_count INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		muted INTEGER NOT NULL DEFAULT 0,
		sort_key INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_chats_sort_key ON chats(sort_key DESC, id DESC)`,
	`CREATE TABLE IF NOT EXISTS messages (
		chat_id INTEGER NOT NULL,
		id INTEGER NOT NULL,
		sender_id INTEGER NOT NULL DEFAULT 0,
		text TEXT NOT NULL DEFAULT '',
		date INTEGER NOT NULL DEFAULT 0,
		outgoing INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (chat_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_messages_chat_date ON messages(chat_id, date DESC, id DESC)`,
	`CREATE TABLE IF NOT EXISTS state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	)`,
}

// logError 记录带 action / err 字段的错误日志，并返回带 store 前缀的包装错误。
// 所有错误路径都经此函数，避免静默吞错。
func logError(action, msg string, err error, args ...any) error {
	attrs := make([]any, 0, len(args)+4)
	attrs = append(attrs, "action", action, "err", err)
	attrs = append(attrs, args...)
	slog.Default().Error(msg, attrs...)
	return fmt.Errorf("store: %s: %w", msg, err)
}

// logRollback 记录事务回滚异常；sql.ErrTxDone 表示已提交，属正常情况。
func logRollback(err error, action string) {
	if err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Default().Warn("事务回滚失败", "action", action, "err", err)
	}
}

// Open 打开（必要时创建）dbPath 指向的 SQLite 数据库并建表。
func Open(dbPath string) (Store, error) {
	start := time.Now()
	slog.Default().Debug("打开数据库", "action", actionOpen, "db_path", dbPath)
	if strings.TrimSpace(dbPath) == "" {
		return nil, logError(actionOpen, "dbPath 不能为空", errors.New("empty dbPath"), "db_path", dbPath)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, logError(actionOpen, "打开数据库失败", err, "db_path", dbPath)
	}
	// SQLite 单写者；单连接可避免同一进程内的数据库锁竞争。
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA busy_timeout = %d`, defaultBusyTimeoutMS)); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			slog.Default().Warn("关闭失败连接时出错", "action", actionOpen, "err", closeErr, "db_path", dbPath)
		}
		return nil, logError(actionOpen, "设置 busy_timeout 失败", err, "db_path", dbPath)
	}
	for i, stmt := range schemaStatements {
		if _, err := db.Exec(stmt); err != nil {
			if closeErr := db.Close(); closeErr != nil {
				slog.Default().Warn("关闭失败连接时出错", "action", actionOpen, "err", closeErr, "db_path", dbPath)
			}
			return nil, logError(actionOpen, "初始化表结构失败", err, "db_path", dbPath, "stmt_index", i)
		}
	}
	slog.Default().Info("数据库已打开并完成建表建索引", "action", actionOpen, "db_path", dbPath,
		"statements", len(schemaStatements), "duration_ms", time.Since(start).Milliseconds())
	return &sqliteStore{db: db}, nil
}

func (s *sqliteStore) Close() error {
	start := time.Now()
	err := s.db.Close()
	if err != nil {
		return logError(actionClose, "关闭数据库失败", err, "duration_ms", time.Since(start).Milliseconds())
	}
	slog.Default().Info("数据库已关闭", "action", actionClose, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *sqliteStore) Settings() (settings domain.Settings, err error) {
	start := time.Now()
	slog.Default().Debug("读取设置", "action", actionSettings)
	defer func() {
		slog.Default().Info("设置读取完成", "action", actionSettings,
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	settings = domain.Settings{
		Theme:                defaultTheme,
		NotificationsEnabled: true,
		ProxyList:            []domain.ProxyEntry{},
	}
	rows, err := s.db.Query(`SELECT key, value FROM state`)
	if err != nil {
		return settings, logError(actionSettings, "读取设置失败", err)
	}
	defer rows.Close()
	keysRead := 0
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return settings, logError(actionSettings, "扫描设置失败", err, "key", key)
		}
		keysRead++
		switch key {
		case keyTheme:
			settings.Theme = value
		case keyNotifications:
			enabled, parseErr := strconv.ParseBool(value)
			if parseErr != nil {
				return settings, logError(actionSettings, "解析通知设置失败", parseErr, "key", key)
			}
			settings.NotificationsEnabled = enabled
		case keyAPIID:
			id, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil {
				return settings, logError(actionSettings, "解析 api_id 失败", parseErr, "key", key)
			}
			settings.APIID = id
		case keyAPIHash:
			settings.APIHash = value
		case keyProxyEnabled:
			enabled, parseErr := strconv.ParseBool(value)
			if parseErr != nil {
				return settings, logError(actionSettings, "解析代理开关失败", parseErr, "key", key)
			}
			settings.ProxyEnabled = enabled
		case keyProxyList:
			var list []domain.ProxyEntry
			if parseErr := json.Unmarshal([]byte(value), &list); parseErr != nil {
				return settings, logError(actionSettings, "解析代理列表失败", parseErr, "key", key)
			}
			if list == nil {
				list = []domain.ProxyEntry{}
			}
			settings.ProxyList = list
		}
	}
	if err := rows.Err(); err != nil {
		return settings, logError(actionSettings, "遍历设置失败", err)
	}
	// 不记录任何设置值（api_id / api_hash 属于敏感信息），只记录读取到的键数量。
	slog.Default().Debug("设置键值已读取", "action", actionSettings, "keys_count", keysRead)
	return settings, nil
}

func (s *sqliteStore) SaveSettings(settings domain.Settings) (err error) {
	start := time.Now()
	// 只记录键名与数量，绝不记录 api_id / api_hash 的值。
	slog.Default().Debug("保存设置", "action", actionSaveSettings, "keys_count", settingsKeyCount)
	defer func() {
		slog.Default().Info("设置保存完成", "action", actionSaveSettings, "keys_count", settingsKeyCount,
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	tx, err := s.db.Begin()
	if err != nil {
		return logError(actionSaveSettings, "开始保存设置事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveSettings) }()
	stmt, err := tx.Prepare(`INSERT INTO state(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		return logError(actionSaveSettings, "准备保存设置语句失败", err)
	}
	defer stmt.Close()
	proxyJSON, err := json.Marshal(settings.ProxyList)
	if err != nil {
		return logError(actionSaveSettings, "序列化代理列表失败", err)
	}
	entries := [][2]string{
		{keyTheme, settings.Theme},
		{keyNotifications, strconv.FormatBool(settings.NotificationsEnabled)},
		{keyAPIID, strconv.FormatInt(settings.APIID, 10)},
		{keyAPIHash, settings.APIHash},
		{keyProxyEnabled, strconv.FormatBool(settings.ProxyEnabled)},
		{keyProxyList, string(proxyJSON)},
	}
	for _, entry := range entries {
		if _, err := stmt.Exec(entry[0], entry[1]); err != nil {
			return logError(actionSaveSettings, "写入设置失败", err, "key", entry[0])
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveSettings, "提交设置事务失败", err)
	}
	return nil
}

func (s *sqliteStore) Chats() (chats []domain.Chat, err error) {
	start := time.Now()
	slog.Default().Debug("读取会话列表", "action", actionChats)
	defer func() {
		slog.Default().Info("会话列表读取完成", "action", actionChats, "count", len(chats),
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	rows, err := s.db.Query(`SELECT id, type, title, last_message_id, unread_count, pinned, muted, sort_key
		FROM chats ORDER BY sort_key DESC, id DESC`)
	if err != nil {
		return nil, logError(actionChats, "读取会话失败", err)
	}
	defer rows.Close()
	chats = make([]domain.Chat, 0)
	for rows.Next() {
		var chat domain.Chat
		var chatType string
		var pinned, muted int
		if err := rows.Scan(&chat.ID, &chatType, &chat.Title, &chat.LastMessageID,
			&chat.UnreadCount, &pinned, &muted, &chat.SortKey); err != nil {
			return nil, logError(actionChats, "扫描会话失败", err)
		}
		chat.Type = domain.ChatType(chatType)
		chat.Pinned = pinned != 0
		chat.Muted = muted != 0
		chats = append(chats, chat)
	}
	if err := rows.Err(); err != nil {
		return nil, logError(actionChats, "遍历会话失败", err)
	}
	return chats, nil
}

func (s *sqliteStore) SaveChats(input []domain.Chat) (err error) {
	start := time.Now()
	slog.Default().Debug("保存会话列表", "action", actionSaveChats, "count", len(input))
	defer func() {
		slog.Default().Info("会话列表保存完成", "action", actionSaveChats, "count", len(input),
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	if len(input) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return logError(actionSaveChats, "开始保存会话事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveChats) }()
	stmt, err := tx.Prepare(`INSERT INTO chats
		(id, type, title, last_message_id, unread_count, pinned, muted, sort_key)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			type = excluded.type,
			title = excluded.title,
			last_message_id = excluded.last_message_id,
			unread_count = excluded.unread_count,
			pinned = excluded.pinned,
			muted = excluded.muted,
			sort_key = excluded.sort_key`)
	if err != nil {
		return logError(actionSaveChats, "准备保存会话语句失败", err)
	}
	defer stmt.Close()
	for _, chat := range input {
		if _, err := stmt.Exec(chat.ID, string(chat.Type), chat.Title, chat.LastMessageID,
			chat.UnreadCount, boolInt(chat.Pinned), boolInt(chat.Muted), chat.SortKey); err != nil {
			return logError(actionSaveChats, "写入会话失败", err, "chat_id", chat.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveChats, "提交会话事务失败", err)
	}
	return nil
}

func (s *sqliteStore) Messages(chatID int64, before int64, limit int) (messages []domain.Message, err error) {
	start := time.Now()
	slog.Default().Debug("读取消息", "action", actionMessages, "chat_id", chatID, "before", before, "limit", limit)
	defer func() {
		slog.Default().Info("消息读取完成", "action", actionMessages, "chat_id", chatID, "before", before, "limit", limit,
			"count", len(messages), "duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	if limit <= 0 {
		limit = defaultPageSize
	}
	query := `SELECT id, chat_id, sender_id, text, date, outgoing, status FROM messages WHERE chat_id = ?`
	args := []any{chatID}
	if before > 0 {
		query += ` AND date < ?`
		args = append(args, before)
	}
	query += ` ORDER BY date DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, logError(actionMessages, "读取消息失败", err, "chat_id", chatID, "before", before, "limit", limit)
	}
	defer rows.Close()
	messages = make([]domain.Message, 0)
	for rows.Next() {
		var message domain.Message
		var outgoing int
		var status string
		if err := rows.Scan(&message.ID, &message.ChatID, &message.SenderID, &message.Text,
			&message.Date, &outgoing, &status); err != nil {
			return nil, logError(actionMessages, "扫描消息失败", err, "chat_id", chatID)
		}
		message.Outgoing = outgoing != 0
		message.Status = domain.MessageStatus(status)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, logError(actionMessages, "遍历消息失败", err, "chat_id", chatID)
	}
	// 内部按时间倒序取一页，返回时反转成时间升序（旧 -> 新），方便 UI 直接渲染。
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

func (s *sqliteStore) SaveMessages(input []domain.Message) (err error) {
	start := time.Now()
	slog.Default().Debug("保存消息", "action", actionSaveMessages, "count", len(input))
	defer func() {
		slog.Default().Info("消息保存完成", "action", actionSaveMessages, "count", len(input),
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	if len(input) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return logError(actionSaveMessages, "开始保存消息事务失败", err)
	}
	defer func() { logRollback(tx.Rollback(), actionSaveMessages) }()
	stmt, err := tx.Prepare(`INSERT INTO messages
		(id, chat_id, sender_id, text, date, outgoing, status)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, id) DO UPDATE SET
			sender_id = excluded.sender_id,
			text = excluded.text,
			date = excluded.date,
			outgoing = excluded.outgoing,
			status = excluded.status`)
	if err != nil {
		return logError(actionSaveMessages, "准备保存消息语句失败", err)
	}
	defer stmt.Close()
	for _, message := range input {
		if _, err := stmt.Exec(message.ID, message.ChatID, message.SenderID, message.Text,
			message.Date, boolInt(message.Outgoing), string(message.Status)); err != nil {
			return logError(actionSaveMessages, "写入消息失败", err, "chat_id", message.ChatID, "message_id", message.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveMessages, "提交消息事务失败", err)
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
