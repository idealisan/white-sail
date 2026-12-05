package cache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// fileThresholdBytes 是 docs/026 第 6 节规定的 16 KB 分流阈值。
	fileThresholdBytes = 16384
	// evictTargetRatio 清理后保留的上限比例（90%）。
	evictTargetRatio = 0.9
)

// LoadFile 返回文件内容；未命中或内容损坏时返回 ok=false。
func (s *sqliteStore) LoadFile(ctx context.Context, id string) ([]byte, bool, error) {
	start := time.Now()
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	var storage, path string
	var payload []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT storage, path, payload FROM file WHERE id = ?`, id).Scan(&storage, &path, &payload)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, logError(actionLoadFile, "读取文件索引失败", err, "file_id", id)
	}
	var data []byte
	switch storage {
	case "db":
		data = payload
	case "fs":
		data, err = os.ReadFile(path)
		if err != nil {
			slog.Default().Warn("读取缓存文件失败，删除索引", "action", actionLoadFile,
				"file_id", id, "path_len", len(path), "err", err)
			_, _ = s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, id)
			return nil, false, nil
		}
	default:
		slog.Default().Warn("未知文件存储类型，删除索引", "action", actionLoadFile,
			"file_id", id, "storage", storage)
		_, _ = s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, id)
		return nil, false, nil
	}
	if len(data) == 0 {
		// 空文件没有缓存价值，视为未命中并删除索引，避免渲染层读到 0 字节图片。
		_, _ = s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, id)
		return nil, false, nil
	}
	// 更新访问时间（失败不影响命中结果），淘汰按 last_access 排序（docs/026 §7.3）。
	if _, err := s.db.ExecContext(ctx, `UPDATE file SET last_access = ? WHERE id = ?`,
		time.Now().Unix(), id); err != nil {
		slog.Default().Warn("更新文件访问时间失败", "action", actionLoadFile, "file_id", id, "err", err)
	}
	slog.Default().Debug("文件读取完成", "action", actionLoadFile, "file_id", id,
		"storage", storage, "size", len(data), "duration_ms", time.Since(start).Milliseconds())
	return data, true, nil
}

// SaveFile 写入文件缓存。
//
// 分流规则（docs/026 §6.2）：按调用方声明的 SizeBytes 预判写库还是写盘，
// 写入后再用实际数据长度复核一次，跨过阈值就改存另一种位置，避免元数据说谎。
// 写盘走「临时文件 + 改名」的原子写，读到的一定是完整文件。
func (s *sqliteStore) SaveFile(ctx context.Context, f FileEntry, data []byte) error {
	start := time.Now()
	if f.ID == "" {
		return logError(actionSaveFile, "文件 ID 不能为空", errors.New("empty file id"))
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	actual := int64(len(data))
	storage := storageFor(f.SizeBytes, actual)
	path := ""
	if storage == "fs" {
		path = filepath.Join(s.dir, "files", sanitizeSource(f.Source),
			fmt.Sprintf("%d-%s", f.TelegramID, sanitizeSource(f.SizeKind)))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return logError(actionSaveFile, "创建文件缓存目录失败", err, "file_id", f.ID)
		}
		if err := writeFileAtomic(path, data); err != nil {
			return logError(actionSaveFile, "写入缓存文件失败", err, "file_id", f.ID, "size", actual)
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO file
		(id, peer_id, source, telegram_id, size_kind, size_bytes, storage, path, payload, created_at, last_access)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			peer_id = excluded.peer_id,
			source = excluded.source,
			telegram_id = excluded.telegram_id,
			size_kind = excluded.size_kind,
			size_bytes = excluded.size_bytes,
			storage = excluded.storage,
			path = excluded.path,
			payload = excluded.payload,
			last_access = excluded.last_access`,
		f.ID, f.PeerID, f.Source, f.TelegramID, f.SizeKind, f.SizeBytes, storage, path,
		dbPayload(storage, data), time.Now().Unix(), time.Now().Unix()); err != nil {
		if path != "" {
			// 索引写失败时删掉刚落盘的文件，避免留下无人引用的孤儿文件。
			_ = os.Remove(path)
		}
		return logError(actionSaveFile, "写入文件索引失败", err, "file_id", f.ID, "size", actual)
	}
	// 写入后用低成本估算刷新 meta.total_bytes（docs/026 §7.2），供启动时快速判断
	// 是否需要清理，避免每次启动都整目录统计。
	if err := s.updateTotalBytes(ctx); err != nil {
		slog.Default().Warn("更新缓存总体积失败", "action", actionSaveFile, "err", err)
	}
	slog.Default().Debug("文件保存完成", "action", actionSaveFile, "file_id", f.ID,
		"storage", storage, "size", actual, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// updateTotalBytes 用「库页大小 + 文件索引声明大小之和」估算，近似 Size 的结果
// 而不遍历目录；fs 文件缺失时按索引里的 size_bytes 计。
func (s *sqliteStore) updateTotalBytes(ctx context.Context) error {
	var dbBytes, fsBytes int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&dbBytes); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(CASE WHEN storage = 'fs' THEN size_bytes
			WHEN storage = 'db' THEN length(payload) ELSE 0 END), 0) FROM file`).Scan(&fsBytes); err != nil {
		return err
	}
	return s.setMeta("total_bytes", dbBytes+fsBytes)
}

// storageFor 决定存储位置：声明大小与实际大小任一达到阈值就落盘（取更保守的），
// 两者都为 0（未知）时也落盘，避免把可能很大的数据写进库。
func storageFor(declared, actual int64) string {
	if declared == 0 || declared >= fileThresholdBytes || actual >= fileThresholdBytes {
		return "fs"
	}
	return "db"
}

// writeFileAtomic 先写同目录临时文件再改名，保证读者不会看到写了一半的内容。
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".cache-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// dbPayload 仅在 storage='db' 时把数据存入 payload，否则返回 nil 避免数据库被大 blob 撑大。
func dbPayload(storage string, data []byte) any {
	if storage == "db" {
		return data
	}
	return nil
}

// sanitizeSource 把 source / size_kind 收敛成安全的文件名片段。
func sanitizeSource(s string) string {
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// Size 返回缓存库页大小与 files/ 目录文件体积之和。
func (s *sqliteStore) Size(ctx context.Context) (int64, error) {
	return s.size(ctx, false)
}

// size 统计缓存体积；verbose 为 false 时只记 Debug 日志（高频调用）。
func (s *sqliteStore) size(ctx context.Context, verbose bool) (int64, error) {
	start := time.Now()
	var dbBytes int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&dbBytes); err != nil {
		return 0, logError(actionSize, "统计数据库页大小失败", err)
	}
	var fsBytes int64
	err := filepath.WalkDir(filepath.Join(s.dir, "files"), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fsBytes += info.Size()
		return nil
	})
	if err != nil {
		return 0, logError(actionSize, "统计缓存文件体积失败", err)
	}
	total := dbBytes + fsBytes
	level := slog.LevelDebug
	if verbose {
		level = slog.LevelInfo
	}
	slog.Default().Log(ctx, level, "缓存体积统计完成", "action", actionSize,
		"db_bytes", dbBytes, "fs_bytes", fsBytes, "total", total,
		"duration_ms", time.Since(start).Milliseconds())
	return total, nil
}

// OverLimit 判断当前体积是否超过 limit；limit <= 0 视为不限制。
func (s *sqliteStore) OverLimit(ctx context.Context, limit int64) (bool, error) {
	if limit <= 0 {
		return false, nil
	}
	total, err := s.size(ctx, false)
	if err != nil {
		return false, err
	}
	return total > limit, nil
}

// Clear 清空全部可丢弃内容：message / file / user / chat 与 files/ 下的缓存文件。
// cache.db 本身保留（docs/026 §10「用户点清理缓存」）。
func (s *sqliteStore) Clear(ctx context.Context) error {
	start := time.Now()
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	for _, table := range []string{"message", "file", "user", "chat",
		"user_full", "chat_full", "channel_full"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return logError(actionClear, "清空缓存表失败", err, "table", table)
		}
	}
	if err := os.RemoveAll(filepath.Join(s.dir, "files")); err != nil {
		return logError(actionClear, "删除缓存文件目录失败", err)
	}
	if err := os.MkdirAll(filepath.Join(s.dir, "files"), 0o755); err != nil {
		return logError(actionClear, "重建缓存文件目录失败", err)
	}
	// 回收页空间，让 Size 反映真实占用。
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		slog.Default().Warn("清理后收缩数据库失败", "action", actionClear, "err", err)
	}
	_ = s.setMeta("total_bytes", 0)
	slog.Default().Info("缓存已清空", "action", actionClear,
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// Evict 按 last_access 升序淘汰最久未访问的消息与文件，直到体积低于 limit*0.9。
// 返回本次删除后估算的缓存体积。
func (s *sqliteStore) Evict(ctx context.Context, limit int64) (int64, error) {
	start := time.Now()
	total, err := s.Size(ctx)
	if err != nil {
		return 0, err
	}
	target := int64(float64(limit) * evictTargetRatio)
	if total <= target {
		return total, nil
	}
	if limit <= 0 {
		return 0, logError(actionEvict, "缓存上限必须为正数", errors.New("non-positive limit"), "limit", limit)
	}
	// 先淘汰文件（通常占用最大），再淘汰消息；交替扫描直到达标或无更多可删项。
	deletedFiles, freed, err := s.evictFiles(ctx, total-target)
	if err != nil {
		return total, err
	}
	deletedMsgs, freedMsgs, err := s.evictMessages(ctx, total-target-freed)
	if err != nil {
		return total, err
	}
	freed += freedMsgs
	total -= freed
	if _, err := s.db.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES('last_evict_bytes', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, time.Now().Unix()); err != nil {
		slog.Default().Warn("记录清理时间失败", "action", actionEvict, "err", err)
	}
	if err := s.setMeta("total_bytes", total); err != nil {
		slog.Default().Warn("记录清理后体积失败", "action", actionEvict, "err", err)
	}
	slog.Default().Info("缓存淘汰完成", "action", actionEvict, "limit", limit,
		"deleted_files", deletedFiles, "deleted_messages", deletedMsgs,
		"freed_bytes", freed, "total", total, "duration_ms", time.Since(start).Milliseconds())
	return total, nil
}

// Reclaim 回收缓存库的空闲页（DELETE / 淘汰后 page_count 不降，Size 仍按
// 文件大小统计，2026-12-05）。不在这里自动 VACUUM：库较大时会长时间锁库、
// 拖慢界面；由调用方在空闲时机触发。
func (s *sqliteStore) Reclaim(ctx context.Context) error {
	start := time.Now()
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return logError(actionReclaim, "收缩缓存库失败", err)
	}
	total, err := s.Size(ctx)
	if err != nil {
		return err
	}
	_ = s.setMeta("total_bytes", total)
	slog.Default().Info("缓存库已收缩", "action", actionReclaim, "total", total,
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// evictFiles 按 last_access 升序删除文件缓存，返回删除条数与释放的字节数。
func (s *sqliteStore) evictFiles(ctx context.Context, need int64) (int, int64, error) {
	if need <= 0 {
		return 0, 0, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, path, storage, COALESCE(size_bytes, 0), COALESCE(length(payload), 0) FROM file ORDER BY last_access ASC`)
	if err != nil {
		return 0, 0, logError(actionEvict, "读取待淘汰文件失败", err)
	}
	type item struct {
		id, path, storage string
		size              int64
	}
	var items []item
	for rows.Next() {
		var it item
		var declared, payloadLen int64
		if err := rows.Scan(&it.id, &it.path, &it.storage, &declared, &payloadLen); err != nil {
			rows.Close()
			return 0, 0, logError(actionEvict, "扫描待淘汰文件失败", err)
		}
		// 估算体积：fs 优先用声明大小，db 用实际 payload 长度。
		if it.storage == "fs" {
			it.size = declared
			if info, statErr := os.Stat(it.path); statErr == nil {
				it.size = info.Size()
			}
		} else {
			it.size = payloadLen
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, logError(actionEvict, "遍历待淘汰文件失败", err)
	}
	rows.Close()

	var freed int64
	count := 0
	for _, it := range items {
		if freed >= need {
			break
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, it.id); err != nil {
			return count, freed, logError(actionEvict, "删除文件索引失败", err, "file_id", it.id)
		}
		if it.storage == "fs" && it.path != "" {
			if err := os.Remove(it.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Default().Warn("删除缓存文件失败", "action", actionEvict, "file_id", it.id, "err", err)
			}
		}
		freed += it.size
		count++
	}
	return count, freed, nil
}

// evictMessages 按 last_access 升序删除消息缓存。
func (s *sqliteStore) evictMessages(ctx context.Context, need int64) (int, int64, error) {
	if need <= 0 {
		return 0, 0, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT chat_id, id, length(raw) FROM message ORDER BY last_access ASC`)
	if err != nil {
		return 0, 0, logError(actionEvict, "读取待淘汰消息失败", err)
	}
	type item struct {
		chatID int64
		id     int
		size   int64
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.chatID, &it.id, &it.size); err != nil {
			rows.Close()
			return 0, 0, logError(actionEvict, "扫描待淘汰消息失败", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, logError(actionEvict, "遍历待淘汰消息失败", err)
	}
	rows.Close()

	var freed int64
	count := 0
	for _, it := range items {
		if freed >= need {
			break
		}
		if err := s.DeleteMessage(ctx, it.chatID, it.id); err != nil {
			return count, freed, err
		}
		freed += it.size
		count++
	}
	return count, freed, nil
}
