package app

// cache_entities.go 把会话列表里的 Telegram 实体写进缓存库（docs/026 §3 / §4.2）：
// 用户 → user 表，群组 / 频道 → chat 表；这些实体可随时丢弃，重建只影响昵称
// 与头像的即时性，不影响主库里的用户数据。

import (
	"log/slog"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/telegram"
)

// cacheDialogEntities 把会话入口里的用户 / 群 / 频道写进缓存库。
func (a *App) cacheDialogEntities(entries []telegram.DialogEntry) {
	if a.cache == nil || len(entries) == 0 {
		return
	}
	users := make([]*tg.User, 0, len(entries))
	chats := make([]tg.ChatClass, 0, len(entries))
	for _, e := range entries {
		if e.User != nil {
			users = append(users, e.User)
		}
		if e.Chat != nil {
			chats = append(chats, e.Chat)
		}
	}
	if len(users) > 0 {
		if err := a.cache.SaveUsers(a.ctx, users...); err != nil {
			slog.Debug("save dialog users failed", "action", "app.cache_entities",
				"count", len(users), "err", err)
		}
	}
	if len(chats) > 0 {
		if err := a.cache.SaveChats(a.ctx, chats...); err != nil {
			slog.Debug("save dialog chats failed", "action", "app.cache_entities",
				"count", len(chats), "err", err)
		}
	}
}
