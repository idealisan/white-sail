package app

import (
	"log/slog"

	"github.com/gotd/td/tg"
)

// 历史窗口的最小保留量：低于此不卸载，避免把首屏整页拆散。
// 具体上下保留行数由界面按「视口屏数」动态传入（参照 tdesktop）。
const historyMinWindow = 40

// TrimHistory 以「整条消息」为单位卸载视口之外较远的消息：只保留
// [first-keepAbove, last+keepBelow] 这一段，其余整条消息（连同其数据）从
// 内存里的 history 删除。被删的消息仍在本地缓存库，需要时由 OnLoadEarlier /
// OnLoadNewer 从缓存或服务端重新拉回。
// first/last 是消息行号，列表与 history 同为时间升序（最早在前）。
// keepAbove / keepBelow 由界面按视口屏数动态计算；keepBelow=0 表示保留下方
// 全部（正在往最新方向翻时，刚加载的更晚消息不能被立刻卸载）。
//
// 回收后主动把新窗口推给界面：否则界面仍按旧列表渲染，下次回收又会用同一
// 视口重复计算。界面侧每帧只请求一次。
func (a *App) TrimHistory(chatID int64, first, last, keepAbove, keepBelow int) {
	a.mu.Lock()
	msgs := a.history[chatID]
	if len(msgs) <= historyMinWindow {
		a.mu.Unlock()
		return
	}
	lo, hi := 0, len(msgs)
	if first >= 0 && keepAbove >= 0 {
		lo = max(0, first-keepAbove)
	}
	if last >= 0 && keepBelow > 0 {
		hi = min(len(msgs), last+keepBelow)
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
		"kept", len(kept), "dropped", dropped, "keep_above", keepAbove, "keep_below", keepBelow)
}
