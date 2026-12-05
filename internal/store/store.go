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
	keyCacheLimit        = "cache_limit_bytes"
	defaultTheme         = "light"
	settingsKeyCount     = 7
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
)

// ChatRecord 是主库中保存的轻量会话记录，仅含本地展示与排序所需字段。
// 消息历史不再保存在主库，由 internal/cache 负责。
type ChatRecord struct {
	ID            int64
	Type          string
	Title         string
	UnreadCount   int
	Pinned        bool
	Muted         bool
	SortKey       int64
	LastMessageID int64
	// ReadInboxMaxID 是 Telegram 服务端记录的已读位置：该会话读到这条消息为止。
	// 打开会话时 UI 停在这里，而不是最新一条。
	ReadInboxMaxID int64
}

// Store 是仓储对外固定接口。dbPath 由调用方传入，本包不依赖 internal/config。
type Store interface {
	// Settings 返回全部用户设置；缺失项返回默认值。
	Settings() (domain.Settings, error)
	// SaveSettings 以键值方式将全部设置写入 state 表（事务）。
	SaveSettings(domain.Settings) error
	// Chats 按 sort_key 降序返回全部会话。
	Chats() ([]ChatRecord, error)
	// SaveChats 按 id upsert 会话（事务）。
	SaveChats([]ChatRecord) error
	// Drafts 返回全部输入草稿。
	Drafts() ([]Draft, error)
	// SaveDraft 写入草稿（空文本等于删除）。
	SaveDraft(chatID int64, text string, updatedAt int64) error
	// DeleteDraft 删除会话草稿。
	DeleteDraft(chatID int64) error
	// Outbox 返回全部未发消息；遗留的 sending 状态会转为 failed。
	Outbox() ([]OutboxMessage, error)
	// SaveOutbox 写入未发消息，LocalID 为 0 时插入并返回新 ID。
	SaveOutbox(OutboxMessage) (int64, error)
	// DeleteOutbox 删除一条未发消息。
	DeleteOutbox(localID int64) error
	Close() error
}

type sqliteStore struct {
	db *sql.DB
}

// schemaStatements 只包含用户数据（docs/026 §3）：设置、会话、草稿、未发消息。
// 消息历史、用户 / 群实体、缩略图与头像都属于可丢弃的 cache 库，不进主库。
var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS chats (
		id INTEGER PRIMARY KEY,
		type TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		last_message_id INTEGER NOT NULL DEFAULT 0,
		unread_count INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		muted INTEGER NOT NULL DEFAULT 0,
		sort_key INTEGER NOT NULL DEFAULT 0,
		read_inbox_max_id INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_chats_sort_key ON chats(sort_key DESC, id DESC)`,
	`CREATE TABLE IF NOT EXISTS state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	)`,
	// drafts：每个会话一条输入草稿（docs/026 §3「草稿」）。
	`CREATE TABLE IF NOT EXISTS drafts (
		chat_id     INTEGER PRIMARY KEY,
		text        TEXT    NOT NULL DEFAULT '',
		updated_at  INTEGER NOT NULL DEFAULT 0
	)`,
	// outbox：未发出的消息（发送中 / 发送失败），进程退出也不丢失（docs/026 §3）。
	`CREATE TABLE IF NOT EXISTS outbox (
		local_id    INTEGER PRIMARY KEY AUTOINCREMENT,
		chat_id     INTEGER NOT NULL,
		text        TEXT    NOT NULL DEFAULT '',
		status      TEXT    NOT NULL DEFAULT 'sending',
		created_at  INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_outbox_chat ON outbox(chat_id, local_id)`,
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
	// 旧版 messages / users 表都属于缓存性质，按 docs/026 §11 升级时直接删除：
	// 消息历史改由 cache 库保存，用户实体也改存 cache 库。
	for _, table := range []string{"messages", "users"} {
		if _, err := db.Exec(`DROP TABLE IF EXISTS ` + table); err != nil {
			if closeErr := db.Close(); closeErr != nil {
				slog.Default().Warn("关闭失败连接时出错", "action", actionOpen, "err", closeErr, "db_path", dbPath)
			}
			return nil, logError(actionOpen, "删除旧缓存表失败", err, "db_path", dbPath, "table", table)
		}
	}
	for i, stmt := range schemaStatements {
		if _, err := db.Exec(stmt); err != nil {
			if closeErr := db.Close(); closeErr != nil {
				slog.Default().Warn("关闭失败连接时出错", "action", actionOpen, "err", closeErr, "db_path", dbPath)
			}
			return nil, logError(actionOpen, "初始化表结构失败", err, "db_path", dbPath, "stmt_index", i)
		}
	}
	if err := ensureChatColumns(db); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			slog.Default().Warn("关闭失败连接时出错", "action", actionOpen, "err", closeErr, "db_path", dbPath)
		}
		return nil, logError(actionOpen, "迁移会话表失败", err, "db_path", dbPath)
	}
	slog.Default().Info("数据库已打开并完成建表建索引", "action", actionOpen, "db_path", dbPath,
		"statements", len(schemaStatements), "duration_ms", time.Since(start).Milliseconds())
	return &sqliteStore{db: db}, nil
}

// ensureChatColumns 兼容旧库：早期 chats 表没有 read_inbox_max_id 列。
func ensureChatColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(chats)`)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue sql.NullString
			pk           int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !existing["read_inbox_max_id"] {
		if _, err := db.Exec(`ALTER TABLE chats ADD COLUMN read_inbox_max_id INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		slog.Default().Info("会话表已补充列", "action", actionOpen, "column", "read_inbox_max_id")
	}
	return nil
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
		case keyCacheLimit:
			// 旧库没有该项时保持 0，由 domain.Settings.CacheLimit 回落到默认上限。
			limit, parseErr := strconv.ParseInt(value, 10, 64)
			if parseErr != nil {
				// 坏值不阻断启动：记录后按默认上限处理（AC-C8）。
				slog.Default().Warn("缓存上限格式错误，使用默认值", "action", actionSettings, "key", key, "err", parseErr)
				continue
			}
			settings.CacheLimitBytes = limit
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
		{keyCacheLimit, strconv.FormatInt(settings.CacheLimit(), 10)},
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

func (s *sqliteStore) Chats() (chats []ChatRecord, err error) {
	start := time.Now()
	slog.Default().Debug("读取会话列表", "action", actionChats)
	defer func() {
		slog.Default().Info("会话列表读取完成", "action", actionChats, "count", len(chats),
			"duration_ms", time.Since(start).Milliseconds(), "err", err)
	}()
	rows, err := s.db.Query(`SELECT id, type, title, last_message_id, unread_count, pinned, muted, sort_key, read_inbox_max_id
		FROM chats ORDER BY sort_key DESC, id DESC`)
	if err != nil {
		return nil, logError(actionChats, "读取会话失败", err)
	}
	defer rows.Close()
	chats = make([]ChatRecord, 0)
	for rows.Next() {
		var chat ChatRecord
		var pinned, muted int
		if err := rows.Scan(&chat.ID, &chat.Type, &chat.Title, &chat.LastMessageID,
			&chat.UnreadCount, &pinned, &muted, &chat.SortKey, &chat.ReadInboxMaxID); err != nil {
			return nil, logError(actionChats, "扫描会话失败", err)
		}
		chat.Pinned = pinned != 0
		chat.Muted = muted != 0
		chats = append(chats, chat)
	}
	if err := rows.Err(); err != nil {
		return nil, logError(actionChats, "遍历会话失败", err)
	}
	return chats, nil
}

func (s *sqliteStore) SaveChats(input []ChatRecord) (err error) {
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
		(id, type, title, last_message_id, unread_count, pinned, muted, sort_key, read_inbox_max_id)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			type = excluded.type,
			title = excluded.title,
			last_message_id = excluded.last_message_id,
			unread_count = excluded.unread_count,
			pinned = excluded.pinned,
			muted = excluded.muted,
			sort_key = excluded.sort_key,
			read_inbox_max_id = excluded.read_inbox_max_id`)
	if err != nil {
		return logError(actionSaveChats, "准备保存会话语句失败", err)
	}
	defer stmt.Close()
	for _, chat := range input {
		if _, err := stmt.Exec(chat.ID, chat.Type, chat.Title, chat.LastMessageID,
			chat.UnreadCount, boolInt(chat.Pinned), boolInt(chat.Muted), chat.SortKey,
			chat.ReadInboxMaxID); err != nil {
			return logError(actionSaveChats, "写入会话失败", err, "chat_id", chat.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return logError(actionSaveChats, "提交会话事务失败", err)
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
