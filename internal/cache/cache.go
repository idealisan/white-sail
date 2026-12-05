// Package cache 提供可丢弃的本地缓存：消息 TL 二进制、实体、缩略图与头像。
//
// 约定（docs/026）：
//   - 缓存可随时整目录删除，读失败即视为未命中，由上层回退网络；
//   - 消息以 tg.Message 的 TL 二进制原样保存，不复制字段；
//   - 本包依赖 gotd/td/tg，是 ui/view 与 gotd 之间的隔离层之一。
package cache

import (
	"context"

	"github.com/gotd/td/tg"
)

// Store 是缓存库统一入口。任何方法失败都应被上层视为「未命中」。
type Store interface {
	// 消息
	LoadMessage(ctx context.Context, chatID int64, id int) (*tg.Message, bool, error)
	SaveMessages(ctx context.Context, msgs ...*tg.Message) error
	DeleteMessage(ctx context.Context, chatID int64, id int) error
	// History 返回某会话最近 limit 条消息，按 (Date, ID) 升序。
	History(ctx context.Context, chatID int64, limit int) ([]*tg.Message, error)
	LoadBefore(ctx context.Context, chatID int64, beforeID int, limit int) ([]*tg.Message, error)
	LoadAfter(ctx context.Context, chatID int64, afterID int, limit int) ([]*tg.Message, error)
	// LastMessage 返回 chats.last_message_id 指向的那条消息；未命中返回 nil。
	LastMessage(ctx context.Context, chatID int64, id int) (*tg.Message, error)

	// 实体（对应 gotd peers.Cache 语义）：chat 表存 chat / channel 两种会话，
	// 另有 *_full 表存 getFullChannel / getFullUser 的结果（docs/026 §4.2）。
	SaveUsers(ctx context.Context, users ...*tg.User) error
	FindUser(ctx context.Context, id int64) (*tg.User, bool, error)
	SaveUserFull(ctx context.Context, id int64, full *tg.UserFull) error
	FindUserFull(ctx context.Context, id int64) (*tg.UserFull, bool, error)
	SaveChats(ctx context.Context, chats ...tg.ChatClass) error
	FindChat(ctx context.Context, id int64) (tg.ChatClass, bool, error)
	SaveChatFull(ctx context.Context, id int64, full *tg.ChatFull) error
	FindChatFull(ctx context.Context, id int64) (*tg.ChatFull, bool, error)
	SaveChannels(ctx context.Context, channels ...*tg.Channel) error
	FindChannel(ctx context.Context, id int64) (*tg.Channel, bool, error)
	SaveChannelFull(ctx context.Context, id int64, full *tg.ChannelFull) error
	FindChannelFull(ctx context.Context, id int64) (*tg.ChannelFull, bool, error)

	// 文件缓存
	LoadFile(ctx context.Context, id string) ([]byte, bool, error)
	SaveFile(ctx context.Context, f FileEntry, data []byte) error

	// 容量
	Size(ctx context.Context) (int64, error)
	Evict(ctx context.Context, limit int64) (int64, error)
	// OverLimit 判断当前体积是否超过 limit（docs/026 §7.1）。
	OverLimit(ctx context.Context, limit int64) (bool, error)
	// Clear 删除缓存库中的全部消息、文件与实体，并删除 files/ 下的缓存文件；
	// 保留 cache.db 本身（设置页「清理缓存」，docs/026 §8.2、§10）。
	Clear(ctx context.Context) error
	// StartupMaintenance 启动时按上限做一次淘汰；返回维护后的近似体积。
	StartupMaintenance(ctx context.Context, limit int64) (int64, error)
	// Reclaim 回收 DELETE / 淘汰后的空闲页（VACUUM），让库文件体积真正下降。
	Reclaim(ctx context.Context) error

	Close() error
}

// FileEntry 是文件缓存索引项。ID 直接用 Telegram 的文件 ID + 档位拼成。
type FileEntry struct {
	ID         string // 如 "photo:12345:m" / "document:5555:s"
	PeerID     int64  // 归属会话 / 用户，预留按会话清理
	Source     string // photo | document | avatar
	TelegramID int64
	SizeKind   string
	SizeBytes  int64
}

// New 打开缓存库；dir 为 cache 目录（自动创建）。
func New(dir string) (Store, error) {
	return open(dir)
}
