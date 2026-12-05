package app

// thumbs.go 消息缩略图的调度（docs/026 §6、docs/035 P2）：
//   - 只给当前会话里可见的媒体消息按需下载，不预取全部历史；
//   - 下载与落盘交给 thumbnail.Loader + cache 的 file 表（16 KB 分流、
//     原子写、容量淘汰都在 cache 层）；
//   - 同一缩略图在 Loader 内部单飞去重，这里再用信号量限制并发，
//     避免滚动时瞬间打出一批请求；
//   - 下载完成或判定不可用后记下状态，并刷新一次当前会话消息，让渲染层
//     按本地路径显示图片。
//
// 日志只记会话 ID / 文件类型 / 档位 / 字节数等元数据，不记录媒体内容。

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/thumbnail"
)

const (
	// thumbWorkers 是缩略图下载的并发上限（与头像的 3 一致）。
	thumbWorkers = 3
	// thumbPerPass 是单次刷新最多启动的下载数：覆盖首屏与少量预取，滚动翻页再补。
	thumbPerPass = 60
)

// thumbState 是某条缩略图的本地状态。
type thumbState struct {
	// reason 非空表示本次运行内不再重试：expired 需要消息重新拉取后才会重来，
	// none 表示媒体本身没有可用档位，error 为网络等暂时性错误。
	reason string
}

// thumbController 管理缩略图下载调度。
type thumbController struct {
	loader  *thumbnail.Loader
	client  func() (telegram.Client, error)
	onReady func(chatID int64) // 有下载结果后回调（app 用来刷新当前会话）
	sem     chan struct{}
	// afterWrite 在每次成功写入缓存后调用（容量检查）。
	afterWrite func()

	mu      sync.Mutex
	states  map[string]thumbState
	pending map[string]bool
}

// newThumbController 创建控制器；store 是 cache.Store。
func newThumbController(store thumbnail.Store, client func() (telegram.Client, error),
	onReady func(int64), afterWrite func()) *thumbController {
	c := &thumbController{
		client:     client,
		onReady:    onReady,
		afterWrite: afterWrite,
		sem:        make(chan struct{}, thumbWorkers),
		states:     map[string]thumbState{},
		pending:    map[string]bool{},
	}
	c.loader = thumbnail.NewLoader(store, func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error) {
		cl, err := c.client()
		if err != nil {
			return nil, err
		}
		if err := cl.Start(ctx); err != nil {
			return nil, err
		}
		return cl.Thumbnail(ctx, loc)
	})
	return c
}

// Schedule 为一条消息安排缩略图下载（幂等）。没有可用档位时静默跳过。
func (c *thumbController) Schedule(ctx context.Context, chatID int64, msg *tg.Message) {
	if c == nil || msg == nil {
		return
	}
	spec, ok := thumbnail.FromMessage(msg)
	if !ok {
		return
	}
	key := spec.CacheKey()
	c.mu.Lock()
	if c.pending[key] {
		c.mu.Unlock()
		return
	}
	if st, seen := c.states[key]; seen && st.reason != "" {
		c.mu.Unlock()
		return
	}
	c.pending[key] = true
	c.mu.Unlock()

	go func() {
		select {
		case c.sem <- struct{}{}:
			defer func() { <-c.sem }()
		case <-ctx.Done():
			c.mu.Lock()
			delete(c.pending, key)
			c.mu.Unlock()
			return
		}
		_, err := c.loader.Load(ctx, spec)
		c.mu.Lock()
		delete(c.pending, key)
		switch {
		case err == nil:
			delete(c.states, key)
		case errors.Is(err, thumbnail.ErrNoThumb):
			c.states[key] = thumbState{reason: "none"}
		case errors.Is(err, thumbnail.ErrExpired):
			// 文件引用失效：本次运行内不再重试，等消息重新拉取后再试。
			c.states[key] = thumbState{reason: "expired"}
		default:
			// 网络等错误：本次运行内不重试，避免滚动时反复打请求。
			c.states[key] = thumbState{reason: "error"}
			slog.Debug("缩略图下载失败", "action", "app.thumbs", "chat_id", chatID,
				"source", spec.Source, "rank", spec.Rank, "err", err)
		}
		c.mu.Unlock()
		if err == nil && c.afterWrite != nil {
			c.afterWrite()
		}
		if c.onReady != nil {
			c.onReady(chatID)
		}
	}()
}

// ScheduleAll 为一批消息安排缩略图（每轮最多 thumbPerPass 条）。
func (c *thumbController) ScheduleAll(ctx context.Context, chatID int64, msgs []*tg.Message) {
	if c == nil {
		return
	}
	started := 0
	for _, m := range msgs {
		if started >= thumbPerPass {
			return
		}
		if _, ok := thumbnail.FromMessage(m); !ok {
			continue
		}
		c.Schedule(ctx, chatID, m)
		started++
	}
}

// resetRetryable 清掉「暂时性失败」标记，让下一轮能重新尝试（重新拉取历史后调用）。
func (c *thumbController) resetRetryable() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, st := range c.states {
		if st.reason == "error" || st.reason == "expired" {
			delete(c.states, k)
		}
	}
}

// Reset 清空全部已记住的状态，让下一次调度重新检查缓存并下载
// （缓存清理 / 淘汰后调用；docs/026 §7、§10）。下载中的请求不打断，
// 它们完成后仍会正常落盘并刷新界面。
func (c *thumbController) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.states = map[string]thumbState{}
	c.mu.Unlock()
}

// pendingKeys 返回当前排队中的缩略图键（测试用）。
func (c *thumbController) pendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pending)
}
