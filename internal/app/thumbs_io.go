package app

// thumbs_io.go 是缩略图与 UI 之间的一小层胶水：
//   - thumbnail.Spec → 本地缓存文件的可用路径（从 cache 读出后写到
//     data/cache/render/，渲染层只认文件路径）；
//   - tg.Message.Media → 缩略图路径。

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/thumbnail"
)

// thumbRenderPath 返回某缩略图在渲染目录里的文件路径（相对数据目录）。
func (a *App) thumbRenderPath(spec thumbnail.Spec) string {
	name := strings.NewReplacer(":", "-", "/", "-").Replace(spec.CacheKey()) + thumbExt(spec)
	return filepath.Join(a.dataDir, "cache", cacheRenderDir, name)
}

// thumbExt 按 Telegram 惯例给缩略图挑扩展名：档位图是 JPEG，贴纸原图是 WebP。
func thumbExt(spec thumbnail.Spec) string {
	if spec.Rank == "" {
		return ".webp"
	}
	return ".jpg"
}

// thumbPathFor 返回媒体消息缩略图的本地路径；没有缓存时返回空串。
func (a *App) thumbPathFor(media tg.MessageMediaClass) string {
	if a.thumbs == nil || media == nil {
		return ""
	}
	m := &tg.Message{Media: media}
	spec, ok := thumbnail.FromMessage(m)
	if !ok {
		return ""
	}
	return a.thumbPath(spec)
}

// thumbPath 检查缩略图是否已在缓存库，命中时把内容写到渲染目录并返回路径。
// 文件已存在且非空时直接复用；这正是「缓存命中」在 UI 侧的表现。
func (a *App) thumbPath(spec thumbnail.Spec) string {
	path := a.thumbRenderPath(spec)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return path
	}
	data, ok, err := a.cache.LoadFile(a.ctx, spec.CacheKey())
	if err != nil || !ok || len(data) == 0 {
		return ""
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		slog.Debug("创建缩略图渲染目录失败", "action", "app.thumbs", "err", err)
		return ""
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		slog.Debug("写缩略图渲染文件失败", "action", "app.thumbs", "err", err)
		return ""
	}
	return path
}
