package app

// cache_settings.go 是「存储与缓存」分节的 app 侧逻辑（docs/026 §7、§8）：
//   - 启动时统计一次占用；打开设置分节时刷新；
//   - 上限写入主库 state 表（cache_limit_bytes），修改后立即检查是否需要淘汰；
//   - 「清理缓存」清空 cache.db 与 files/，保留主库。

import (
	"log/slog"
	"time"

	"github.com/idealisan/white-sail/internal/view"
)

// OnCacheLimitChanged 保存缓存上限并按新上限做一次淘汰。
func (a *App) OnCacheLimitChanged(limitBytes int64) {
	settings := a.settings
	settings.CacheLimitBytes = limitBytes
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail("app.cache_limit", err, "保存缓存上限失败")
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()
	limit := settings.CacheLimit()
	a.setState(func(s *view.State) { s.CacheLimitBytes = limit })
	slog.Info("缓存上限已更新", "action", "app.cache_limit", "limit_bytes", limit)
	a.enforceCacheLimit()
	a.refreshCacheSize()
}

// OnClearCache 清空可丢弃的缓存内容（docs/026 §10）。
func (a *App) OnClearCache() {
	start := time.Now()
	if err := a.cache.Clear(a.ctx); err != nil {
		slog.Warn("清空缓存失败", "action", "app.clear_cache", "err", err)
	}
	// 内存里的头像路径也失效了，清掉让下次重新下载。
	a.mu.Lock()
	a.avatars = make(map[int64]string)
	a.mu.Unlock()
	// 缩略图的失败 / 无档位标记一并清掉，渲染目录按缓存库重建。
	a.thumbs.Reset()
	a.dropRenderFiles()
	a.bumpCacheEpoch()
	slog.Info("缓存已清理", "action", "app.clear_cache",
		"duration_ms", time.Since(start).Milliseconds())
	// 当前会话重新从网络拉取，避免界面停留在已删除的消息上。
	a.mu.RLock()
	chatID := a.state.SelectedChatID
	a.mu.RUnlock()
	if chatID != 0 {
		a.refreshMessages(chatID)
	}
	a.refreshCacheSize()
}

// bumpCacheEpoch 通知界面缓存内容已变化，作废解码缓存（docs/026 §7、§10）。
// 清理与淘汰都会让部分缩略图 / 头像文件被重写或删除。
func (a *App) bumpCacheEpoch() {
	a.setState(func(s *view.State) { s.CacheEpoch++ })
}

// refreshCacheSize 统计缓存占用并推给视图。
// 只占用没变化时不推送，避免启动时的后台维护造成一次多余的重绘。
func (a *App) refreshCacheSize() {
	total, err := a.cache.Size(a.ctx)
	if err != nil {
		slog.Warn("统计缓存占用失败", "action", "app.cache_size", "err", err)
		return
	}
	a.mu.RLock()
	limit := a.settings.CacheLimit()
	a.mu.RUnlock()
	a.mu.RLock()
	same := a.state.CacheBytes == total && a.state.CacheLimitBytes == limit
	a.mu.RUnlock()
	if same {
		return
	}
	a.setState(func(s *view.State) {
		s.CacheBytes = total
		s.CacheLimitBytes = limit
	})
}

// enforceCacheLimit 超过上限时按 last_access 淘汰到 90%（docs/026 §7.3）。
func (a *App) enforceCacheLimit() {
	a.mu.RLock()
	limit := a.settings.CacheLimit()
	a.mu.RUnlock()
	over, err := a.cache.OverLimit(a.ctx, limit)
	if err != nil {
		slog.Warn("检查缓存上限失败", "action", "app.cache_evict", "err", err)
		return
	}
	if !over {
		return
	}
	start := time.Now()
	after, err := a.cache.Evict(a.ctx, limit)
	if err != nil {
		slog.Warn("缓存淘汰失败", "action", "app.cache_evict", "err", err)
		return
	}
	slog.Info("缓存超限已淘汰", "action", "app.cache_evict", "limit_bytes", limit,
		"total_bytes", after, "duration_ms", time.Since(start).Milliseconds())
	// 被淘汰的缩略图在渲染目录里可能还有旧副本，作废解码缓存并在下一轮
	// 刷新时重新下载（docs/026 §7.3）。失败 / 无档位标记也一并清掉，
	// 否则本次运行内不会再尝试。
	a.thumbs.Reset()
	a.bumpCacheEpoch()
	if chatID := a.selectedChatID(); chatID != 0 {
		a.refreshMessages(chatID)
	}
	// 淘汰只做了 DELETE，库文件本身不缩小；不回收空闲页的话体积永远降不
	// 到上限以下，之后每次写入都会再淘汰一批（2026-12-05）。
	go a.reclaimCache()
}

// reclaimCache 在淘汰后空闲时机回收缓存库空闲页，让占用真正下降。
func (a *App) reclaimCache() {
	if err := a.cache.Reclaim(a.ctx); err != nil {
		slog.Warn("回收缓存空闲页失败", "action", "app.cache_evict", "err", err)
		return
	}
	a.refreshCacheSize()
}

// selectedChatID 返回当前选中的会话，0 表示没有打开会话。
func (a *App) selectedChatID() int64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state.SelectedChatID
}

// startCacheMaintenance 在启动时按上限做一次维护并刷新占用（异步，不阻塞首屏）。
// 优先用 cache.StartupMaintenance：它先用 meta.total_bytes 判断是否需要清理，
// 避免每次启动都完整遍历 cache/files/（docs/026 §7.2）。
func (a *App) startCacheMaintenance() {
	go func() {
		a.mu.RLock()
		limit := a.settings.CacheLimit()
		a.mu.RUnlock()
		if _, err := a.cache.StartupMaintenance(a.ctx, limit); err != nil {
			slog.Warn("启动缓存维护失败", "action", "app.cache_evict", "err", err)
		}
		a.refreshCacheSize()
	}()
}
