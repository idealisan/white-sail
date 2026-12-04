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

func (s *sqliteStore) LoadFile(ctx context.Context, id string) ([]byte, bool, error) {
	start := time.Now()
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
			if _, delErr := s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, id); delErr != nil {
				slog.Default().Warn("删除失效文件索引失败", "action", actionLoadFile, "file_id", id, "err", delErr)
			}
			return nil, false, nil
		}
	default:
		slog.Default().Warn("未知文件存储类型，删除索引", "action", actionLoadFile,
			"file_id", id, "storage", storage)
		if _, delErr := s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, id); delErr != nil {
			slog.Default().Warn("删除失效文件索引失败", "action", actionLoadFile, "file_id", id, "err", delErr)
		}
		return nil, false, nil
	}
	// 更新访问时间（失败不影响命中结果）。
	if _, err := s.db.ExecContext(ctx, `UPDATE file SET last_access = ? WHERE id = ?`,
		time.Now().Unix(), id); err != nil {
		slog.Default().Warn("更新文件访问时间失败", "action", actionLoadFile, "file_id", id, "err", err)
	}
	slog.Default().Debug("文件读取完成", "action", actionLoadFile, "file_id", id,
		"storage", storage, "size", len(data), "duration_ms", time.Since(start).Milliseconds())
	return data, true, nil
}

// saveFile 按 entry.SizeBytes 决定存储位置；大小未知（0）按 fs 处理。
func (s *sqliteStore) SaveFile(ctx context.Context, f FileEntry, data []byte) error {
	start := time.Now()
	storage := "db"
	path := ""
	if f.SizeBytes == 0 || f.SizeBytes >= fileThresholdBytes {
		storage = "fs"
		dir := filepath.Join(s.dir, "files", sanitizeSource(f.Source))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return logError(actionSaveFile, "创建文件缓存目录失败", err, "file_id", f.ID)
		}
		path = filepath.Join(dir, fmt.Sprintf("%d-%s", f.TelegramID, sanitizeSource(f.SizeKind)))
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
		return logError(actionSaveFile, "写入文件索引失败", err, "file_id", f.ID, "size", len(data))
	}
	if storage == "fs" {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			// 文件写入失败时同步删除索引，避免留下指向不存在文件的记录。
			_, _ = s.db.ExecContext(ctx, `DELETE FROM file WHERE id = ?`, f.ID)
			return logError(actionSaveFile, "写入缓存文件失败", err, "file_id", f.ID, "size", len(data))
		}
	}
	slog.Default().Info("文件保存完成", "action", actionSaveFile, "file_id", f.ID,
		"storage", storage, "size", len(data), "duration_ms", time.Since(start).Milliseconds())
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
	slog.Default().Debug("缓存体积统计完成", "action", actionSize,
		"db_bytes", dbBytes, "fs_bytes", fsBytes, "total", total,
		"duration_ms", time.Since(start).Milliseconds())
	return total, nil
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
