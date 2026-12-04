package app

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/mediadownload"
	"github.com/idealisan/white-sail/internal/mediaengine"
	"github.com/idealisan/white-sail/internal/mediaplayer"
	"github.com/idealisan/white-sail/internal/view"
)

// 媒体能力：下载（Telegram 服务端缩略图/原文件）、解码（媒体引擎动态库）、播放（oto）。
// 任一能力不可用时优雅降级：只显示占位、不播放，app 不崩。
type mediaRuntime struct {
	mu         sync.Mutex
	downloader *mediadownload.Downloader
	player     *mediaplayer.Player
	engine     *mediaengine.Engine
	initOnce   sync.Once
}

// media 返回当前会话的媒体运行时（惰性初始化播放器/引擎）。
func (a *App) media() *mediaRuntime {
	a.mediaOnce.Do(func() {
		a.mediaRt = &mediaRuntime{}
	})
	return a.mediaRt
}

// ensureMediaDownloader 在 Telegram 客户端就绪后初始化下载器（需要 tg.Invoker）。
func (a *App) ensureMediaDownloader(c interface{ MediaAPI() tg.Invoker }) {
	rt := a.media()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.downloader != nil {
		return
	}
	api := c.MediaAPI()
	if api == nil {
		return // mock / 未连接：不启用媒体下载
	}
	dir := filepath.Join(a.dataDir, "cache")
	rt.downloader = mediadownload.New(api, a.cache, dir)
}

// initPlayback 惰性初始化解码引擎与播放器；失败只记录一次，后续不再重试。
func (a *App) initPlayback() (*mediaengine.Engine, *mediaplayer.Player) {
	rt := a.media()
	rt.initOnce.Do(func() {
		if e, err := mediaengine.Open(); err != nil {
			slog.Debug("media engine unavailable", "action", "app.media", "err", err)
		} else {
			rt.engine = e
		}
		if p, err := mediaplayer.New(); err != nil {
			slog.Debug("audio player unavailable", "action", "app.media", "err", err)
		} else {
			rt.player = p
		}
	})
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.engine, rt.player
}

// OnPlayMedia 播放一条语音/视频消息的音频（view.EventHandler）。
func (a *App) OnPlayMedia(chatID, messageID int64) {
	// 找到原始 tg.Message（从当前历史窗口）。
	a.mu.RLock()
	var msg *tg.Message
	for _, m := range a.history[chatID] {
		if m != nil && int64(m.ID) == messageID {
			msg = m
			break
		}
	}
	a.mu.RUnlock()
	if msg == nil {
		slog.Debug("play media: message not found", "action", "app.media", "chat_id", chatID, "message_id", messageID)
		return
	}
	engine, player := a.initPlayback()
	if engine == nil || player == nil {
		slog.Debug("play media: engine or player unavailable", "action", "app.media")
		return
	}
	// 先确保音频已下载到本地。
	rt := a.media()
	rt.mu.Lock()
	downloader := rt.downloader
	rt.mu.Unlock()
	if downloader == nil {
		return
	}
	path := ""
	if cached, ok := a.cachedFilePath(msg); ok {
		path = cached
	} else {
		var err error
		path, err = downloader.File(a.ctx, msg, "audio")
		if err != nil {
			slog.Warn("download audio failed", "action", "app.media", "err", err)
			return
		}
	}
	// 解码 + 播放（PlayFile 会按 Decoder 接口调用 engine.DecodeAudio）。
	if err := player.PlayFile(engine, path); err != nil {
		slog.Warn("play audio failed", "action", "app.media", "err", err)
	}
}

// OnDownloadMedia 下载一条媒体消息的原始文件到本地缓存（view.EventHandler）。
func (a *App) OnDownloadMedia(chatID, messageID int64) {
	a.mu.RLock()
	var msg *tg.Message
	for _, m := range a.history[chatID] {
		if m != nil && int64(m.ID) == messageID {
			msg = m
			break
		}
	}
	a.mu.RUnlock()
	if msg == nil {
		return
	}
	rt := a.media()
	rt.mu.Lock()
	downloader := rt.downloader
	rt.mu.Unlock()
	if downloader == nil {
		return
	}
	if _, ok := a.cachedFilePath(msg); ok {
		return // 已缓存
	}
	path, err := downloader.File(a.ctx, msg, "file")
	if err != nil {
		slog.Warn("download file failed", "action", "app.media", "err", err)
		a.setError("文件下载失败")
		return
	}
	slog.Info("media file downloaded", "action", "app.media", "chat_id", chatID, "message_id", messageID, "bytes", len(path))
	a.setState(func(s *view.State) { s.Error = "" })
}

// cachedFilePath 返回该消息已缓存的本地文件路径（按消息里的文件 ID 查 cache）。
func (a *App) cachedFilePath(msg *tg.Message) (string, bool) {
	id := mediaCacheID(msg)
	if id == "" {
		return "", false
	}
	rt := a.media()
	rt.mu.Lock()
	downloader := rt.downloader
	rt.mu.Unlock()
	if downloader == nil {
		return "", false
	}
	return downloader.CachedPath(id)
}

// MediaExtrasFor 供 UI 读取某条媒体消息的展示信息（缩略图路径、波形、本地文件路径）。
// 返回的路径来自本地缓存，UI 只当作普通字符串，不接触 tg 类型。
func (a *App) MediaExtrasFor(chatID, messageID int64) (thumbPath, filePath string, waveform []byte) {
	a.mu.RLock()
	var msg *tg.Message
	for _, m := range a.history[chatID] {
		if m != nil && int64(m.ID) == messageID {
			msg = m
			break
		}
	}
	a.mu.RUnlock()
	if msg == nil || msg.Media == nil {
		return "", "", nil
	}
	// 波形来自领域投影（view.MessageMedia.Waveform），这里从原始 tg.Message 再取一次，
	// 避免 UI 依赖 gotd。
	if doc, ok := msg.Media.(*tg.MessageMediaDocument); ok {
		if d, ok := doc.Document.(*tg.Document); ok {
			for _, attr := range d.Attributes {
				if audio, ok := attr.(*tg.DocumentAttributeAudio); ok && len(audio.Waveform) > 0 {
					waveform = audio.Waveform
				}
			}
		}
	}
	rt := a.media()
	rt.mu.Lock()
	downloader := rt.downloader
	rt.mu.Unlock()
	if downloader != nil {
		if id := mediaCacheID(msg); id != "" {
			if p, ok := downloader.CachedPath(id); ok {
				// 缩略图与原文件分别以不同 ID 缓存；这里返回命中的那个。
				if thumbPath == "" {
					thumbPath = p
				}
			}
		}
	}
	return thumbPath, filePath, waveform
}

// mediaCacheID 生成消息的缓存 ID（与 mediadownload.mediaID 约定一致）。
func mediaCacheID(msg *tg.Message) string {
	if msg == nil || msg.Media == nil {
		return ""
	}
	switch m := msg.Media.(type) {
	case *tg.MessageMediaPhoto:
		if p, ok := m.Photo.(*tg.Photo); ok {
			return fmt.Sprintf("photo:%d:m", p.ID)
		}
	case *tg.MessageMediaDocument:
		if d, ok := m.Document.(*tg.Document); ok {
			return fmt.Sprintf("document:%d:", d.ID)
		}
	}
	return ""
}

// fillMediaPaths 用缓存里已下载的缩略图路径投影到 view 行（只填充已有缓存，
// 不触发下载；下载由用户点击时 OnDownloadMedia 完成）。
func (a *App) fillMediaPaths(msgs []*tg.Message, rows []view.MessageRow) {
	rt := a.media()
	rt.mu.Lock()
	downloader := rt.downloader
	rt.mu.Unlock()
	if downloader == nil || len(rows) == 0 {
		return
	}
	// 按消息 ID 建索引，避免 O(n²)。
	byID := make(map[int64]*tg.Message, len(msgs))
	for _, m := range msgs {
		if m != nil {
			byID[int64(m.ID)] = m
		}
	}
	for i := range rows {
		r := &rows[i]
		if r.Media == nil || r.Media.ThumbPath != "" {
			continue
		}
		m := byID[r.ID]
		if m == nil {
			continue
		}
		if id := mediaCacheID(m); id != "" {
			if p, ok := downloader.CachedPath(id); ok {
				r.Media.ThumbPath = p
			}
		}
	}
}
