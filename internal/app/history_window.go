package app

import (
	"log/slog"

	"github.com/gotd/td/tg"
)

// 历史窗口的边界：内存里只保留视口附近这些消息，其余从缓存库按需取回。
// 与 internal/ui 侧触发回收的门槛保持一致。
const (
	// historyTrimAbove 是视口上方保留的行数。
	historyTrimAbove = 30
	// historyTrimBelow 是视口下方保留的行数。
	historyTrimBelow = 20
	// historyMinWindow 是窗口的最小保留量，再小就不回收。
	historyMinWindow = 40
)

// TrimHistory 按视口范围回收消息：只保留 [first-historyTrimAbove,
// last+historyTrimBelow] 这一段，其余从内存里的 history 删除。被删的消息仍在
// 缓存库里，往上 / 往下滚到边界时由 OnLoadEarlier / OnLoadNewer 重新取回。
// first/last 是消息行号，列表与 history 同为时间升序（最早在前）。
// keepBelow 为真时保留下方全部消息（正在往最新方向翻，下方刚加载的消息不能
// 被立刻回收，否则一路往下永远到不了最新）。
//
// 回收后主动把新窗口推给界面：否则界面仍按旧列表渲染，下次回收又会用同一
// 视口重复计算。界面侧每帧只请求一次。
func (a *App) TrimHistory(chatID int64, first, last int, keepBelow bool) {
	a.mu.Lock()
	msgs := a.history[chatID]
	if len(msgs) <= historyMinWindow {
		a.mu.Unlock()
		return
	}
	lo, hi := 0, len(msgs)
	if first >= 0 {
		lo = max(0, first-historyTrimAbove)
	}
	if last >= 0 && !keepBelow {
		hi = min(len(msgs), last+historyTrimBelow)
	}
	if lo == 0 && hi == len(msgs) {
		a.mu.Unlock()
		return
	}
	kept := make([]*tg.Message, hi-lo)
	copy(kept, msgs[lo:hi])
	// 上方 / 下方被删掉的消息说明窗口外还有历史，滚到边界时要能再加载回来。
	if lo > 0 {
		a.hasMore[chatID] = true
	}
	if hi < len(msgs) {
		a.hasMoreNewer[chatID] = true
	}
	a.history[chatID] = kept
	dropped := len(msgs) - len(kept)
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app message window trimmed", "action", "app.trim_history", "chat_id", chatID,
		"kept", len(kept), "dropped", dropped, "keep_below", keepBelow)
}
