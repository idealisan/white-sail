package cache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	defaultBusyTimeoutMS = 5000
	defaultPageSize      = 20
	schemaVersion        = 1
)

// 日志 action 字段，便于按操作定位缓存问题。
const (
	actionOpen            = "cache.Open"
	actionClose           = "cache.Close"
	actionLoadMessage     = "cache.LoadMessage"
	actionSaveMessages    = "cache.SaveMessages"
	actionDeleteMsg       = "cache.DeleteMessage"
	actionHistory         = "cache.History"
	actionLoadBefore      = "cache.LoadBefore"
	actionLoadAfter       = "cache.LoadAfter"
	actionLastMessage     = "cache.LastMessage"
	actionSaveUsers       = "cache.SaveUsers"
	actionFindUser        = "cache.FindUser"
	actionSaveChats       = "cache.SaveChats"
	actionFindChat        = "cache.FindChat"
	actionSaveChannel     = "cache.SaveChannels"
	actionFindChannel     = "cache.FindChannel"
	actionSaveUserFull    = "cache.SaveUserFull"
	actionFindUserFull    = "cache.FindUserFull"
	actionSaveChatFull    = "cache.SaveChatFull"
	actionFindChatFull    = "cache.FindChatFull"
	actionSaveChannelFull = "cache.SaveChannelFull"
	actionFindChannelFull = "cache.FindChannelFull"
	actionLoadFile        = "cache.LoadFile"
	actionSaveFile        = "cache.SaveFile"
	actionSize            = "cache.Size"
	actionEvict           = "cache.Evict"
	actionClear           = "cache.Clear"
	actionReclaim         = "cache.Reclaim"
)

type sqliteStore struct {
	db  *sql.DB
	dir string
	// fileMu 串行化 SaveFile / LoadFile 的落盘与索引更新：同一文件并发下载时
	// 只有一个写者，读侧不会在改名过程中看到半截文件（docs/026 §6.2 一致性）。
	// 并发下载去重由调用方（app 的下载调度）保证，这里只保护存储本身。
	fileMu sync.Mutex
}

var _ Store = (*sqliteStore)(nil)

// schemaStatements 与 docs/026 第 4 节保持一致：message / user / chat / file / meta。
// raw 是唯一权威副本，冗余列只用于排序与快速筛选。
var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS message (
		chat_id       INTEGER NOT NULL,
		id            INTEGER NOT NULL,
		date          INTEGER NOT NULL,
		sender_id     INTEGER NOT NULL DEFAULT 0,
		outgoing      INTEGER NOT NULL DEFAULT 0,
		kind          TEXT    NOT NULL DEFAULT '',
		raw           BLOB    NOT NULL,
		created_at    INTEGER NOT NULL,
		last_access   INTEGER NOT NULL,
		PRIMARY KEY (chat_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_message_chat_date ON message(chat_id, date DESC, id DESC)`,
	`CREATE TABLE IF NOT EXISTS user (
		id          INTEGER PRIMARY KEY,
		username    TEXT    NOT NULL DEFAULT '',
		raw         BLOB    NOT NULL,
		updated_at  INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS chat (
		id          INTEGER PRIMARY KEY,
		title       TEXT    NOT NULL DEFAULT '',
		raw         BLOB    NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS user_full (
		id  INTEGER PRIMARY KEY,
		raw BLOB    NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS chat_full (
		id  INTEGER PRIMARY KEY,
		raw BLOB    NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS channel_full (
		id  INTEGER PRIMARY KEY,
		raw BLOB    NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS file (
		id            TEXT    PRIMARY KEY,
		peer_id       INTEGER NOT NULL DEFAULT 0,
		source        TEXT    NOT NULL,
		telegram_id   INTEGER NOT NULL,
		size_kind     TEXT    NOT NULL DEFAULT '',
		size_bytes    INTEGER NOT NULL DEFAULT 0,
		storage       TEXT    NOT NULL,
		path          TEXT    NOT NULL DEFAULT '',
		payload       BLOB,
		created_at    INTEGER NOT NULL,
		last_access   INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_file_peer ON file(peer_id)`,
	`CREATE INDEX IF NOT EXISTS idx_file_last_access ON file(last_access)`,
	`CREATE INDEX IF NOT EXISTS idx_message_last_access ON message(last_access)`,
	`CREATE TABLE IF NOT EXISTS meta (
		key    TEXT PRIMARY KEY,
		value  TEXT NOT NULL
	)`,
}

// logError 记录带 action / err 字段的元数据日志，并返回带 cache 前缀的错误。
// 绝不记录消息正文或文件内容。
func logError(action, msg string, err error, args ...any) error {
	attrs := make([]any, 0, len(args)+4)
	attrs = append(attrs, "action", action, "err", err)
	attrs = append(attrs, args...)
	slog.Default().Error(msg, attrs...)
	return fmt.Errorf("cache: %s: %w", msg, err)
}

// logRollback 记录事务回滚异常；sql.ErrTxDone 表示已提交，属正常情况。
func logRollback(err error, action string) {
	if err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Default().Warn("事务回滚失败", "action", action, "err", err)
	}
}

// open 创建（必要时）缓存目录并打开 dir/cache.db，完成建表建索引。
func open(dir string) (Store, error) {
	start := time.Now()
	slog.Default().Debug("打开缓存库", "action", actionOpen, "dir", dir)
	if dir == "" {
		return nil, logError(actionOpen, "缓存目录不能为空", errors.New("empty dir"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, logError(actionOpen, "创建缓存目录失败", err, "dir", dir)
	}
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		return nil, logError(actionOpen, "创建缓存文件目录失败", err, "dir", dir)
	}

	dbPath := filepath.Join(dir, "cache.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, logError(actionOpen, "打开缓存数据库失败", err, "db_path", dbPath)
	}
	// SQLite 单写者；单连接避免同进程内的锁竞争，并保证 PRAGMA 作用于同一连接。
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		fmt.Sprintf(`PRAGMA busy_timeout = %d`, defaultBusyTimeoutMS),
		`PRAGMA auto_vacuum = INCREMENTAL`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, logError(actionOpen, "设置数据库 PRAGMA 失败", err, "db_path", dbPath)
		}
	}
	for i, stmt := range schemaStatements {
		if _, err := db.Exec(stmt); err != nil {
			_ = db.Close()
			return nil, logError(actionOpen, "初始化缓存表结构失败", err,
				"db_path", dbPath, "stmt_index", i)
		}
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO meta(key, value) VALUES('schema_version', ?)`,
		fmt.Sprint(schemaVersion)); err != nil {
		_ = db.Close()
		return nil, logError(actionOpen, "写入 schema_version 失败", err, "db_path", dbPath)
	}
	slog.Default().Info("缓存库已打开并完成建表建索引", "action", actionOpen, "db_path", dbPath,
		"statements", len(schemaStatements), "duration_ms", time.Since(start).Milliseconds())
	return &sqliteStore{db: db, dir: dir}, nil
}

// StartupMaintenance 在启动时按 docs/026 §7 做一次缓存维护：
//   - 用 meta.total_bytes 与上次记录的体积判断是否需要立即淘汰（避免整目录遍历）；
//   - 超过上限时按 last_access 淘汰到 90%。
//
// 返回维护后的近似体积；出错不影响启动，由调用方记录。
func (s *sqliteStore) StartupMaintenance(ctx context.Context, limit int64) (int64, error) {
	if limit <= 0 {
		return 0, nil
	}
	estimated, ok := s.metaInt("total_bytes")
	if !ok {
		// 没有记录时做一次完整统计写回 meta，下次启动就不再遍历。
		total, err := s.Size(ctx)
		if err != nil {
			return 0, err
		}
		if err := s.setMeta("total_bytes", total); err != nil {
			slog.Default().Warn("记录缓存体积失败", "action", actionOpen, "err", err)
		}
		estimated = total
	}
	// 记录值偏小：先用真实体积复核再决定是否淘汰（2026-12-05 复查）。
	// 之前只信 meta 估算值，估算偏小时会把已经超限的库当正常；之后每次写入
	// 触发的 enforceCacheLimit 再按值复查，DELETE 后 page_count 不降、体积
	// 统计不降，于是每写一次又淘汰一批（头像 / 缩略图看起来像「缓存都没了」）。
	actual, err := s.Size(ctx)
	if err != nil {
		return estimated, err
	}
	if actual != estimated {
		if err := s.setMeta("total_bytes", actual); err != nil {
			slog.Default().Warn("记录缓存体积失败", "action", actionOpen, "err", err)
		}
	}
	if actual <= limit {
		if actual != estimated {
			slog.Default().Info("启动缓存体积已复核并更新", "action", actionSize,
				"recorded_bytes", estimated, "actual_bytes", actual, "limit_bytes", limit)
		}
		return actual, nil
	}
	slog.Default().Info("启动时缓存超限，开始淘汰", "action", actionEvict,
		"estimated_bytes", estimated, "actual_bytes", actual, "limit_bytes", limit)
	return s.Evict(ctx, limit)
}

func (s *sqliteStore) Close() error {
	start := time.Now()
	if err := s.db.Close(); err != nil {
		return logError(actionClose, "关闭缓存数据库失败", err, "duration_ms", time.Since(start).Milliseconds())
	}
	slog.Default().Info("缓存库已关闭", "action", actionClose,
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// metaInt 读取 meta 表中的整数值；缺失或格式错误返回 ok=false。
func (s *sqliteStore) metaInt(key string) (value int64, ok bool) {
	var raw string
	if err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&raw); err != nil {
		return 0, false
	}
	var parsed int64
	if _, err := fmt.Sscanf(raw, "%d", &parsed); err != nil {
		return 0, false
	}
	return parsed, true
}

// setMeta 写入 meta 表的整数值。
func (s *sqliteStore) setMeta(key string, value int64) error {
	_, err := s.db.Exec(`INSERT INTO meta(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, fmt.Sprint(value))
	return err
}
