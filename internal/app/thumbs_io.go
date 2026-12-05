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
	name := thumbRenderPrefix + strings.NewReplacer(":", "-", "/", "-").Replace(spec.CacheKey()) + thumbExt(spec)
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
// 以缓存库为准：清理缓存后渲染目录里可能还留着旧文件，不能只看文件是否存在，
// 否则被清掉的缩略图会一直显示残影（docs/026 §10）。
func (a *App) thumbPath(spec thumbnail.Spec) string {
	path := a.thumbRenderPath(spec)
	data, ok, err := a.cache.LoadFile(a.ctx, spec.CacheKey())
	if err != nil || !ok || len(data) == 0 {
		return ""
	}
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		return path
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		slog.Debug("创建缩略图渲染目录失败", "action", "app.thumbs", "err", err)
		return ""
	}
	// 先写同目录临时文件再改名：界面可能正持有旧路径解码，不能原地截断。
	tmp, err := os.CreateTemp(filepath.Dir(path), thumbRenderPrefix+"*.tmp")
	if err != nil {
		slog.Debug("创建缩略图临时文件失败", "action", "app.thumbs", "err", err)
		return ""
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		slog.Debug("写缩略图渲染文件失败", "action", "app.thumbs", "err", err)
		return ""
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		slog.Debug("关闭缩略图临时文件失败", "action", "app.thumbs", "err", err)
		return ""
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		slog.Debug("替换缩略图渲染文件失败", "action", "app.thumbs", "err", err)
		return ""
	}
	return path
}

// dropRenderFiles 清空渲染目录里的缩略图文件（缓存清理后调用）。
// 该目录属于可丢弃缓存，删除失败只影响下一次显示的时机，不影响主流程。
func (a *App) dropRenderFiles() {
	dir := filepath.Join(a.dataDir, "cache", cacheRenderDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), thumbRenderPrefix) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

// thumbRenderPrefix 是缩略图渲染文件名的前缀，与头像文件区分开。
const thumbRenderPrefix = "photo-"
