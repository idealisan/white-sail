// Package cache 提供可丢弃的本地缓存：消息 / 实体的 TL 原始字节、文件与头像。
//
// 约定（docs/026 + docs/035 v2 §4.3）：
//   - 缓存可随时整目录删除，读失败即视为未命中，由上层回退网络；
//   - 消息 / 实体以 TL 二进制原样保存（raw 列是唯一权威副本），不复制业务字段；
//   - 本包不依赖 gotd/td：端口只搬运 domain.RawMessage / RawUser / RawChat
//     （元数据 + TL 原始字节），TL 编解码责任全部在 internal/telegram 适配器；
//   - 冗余索引列（date / sender_id / kind 等）由调用方（适配器）提供，
//     cache 信任调用方，只负责存取与排序。
package cache

import (
	"context"

	"github.com/idealisan/white-sail/internal/domain"
)

// Store 是缓存库统一入口。任何方法失败都应被上层视为「未命中」。
type Store interface {
	// 消息（字节形态：元数据 + TL 原始字节）
	LoadMessage(ctx context.Context, chatID int64, id int) (domain.RawMessage, bool, error)
	// SaveMessages 拒绝 Raw 为空的条目（缓存只收全保真消息）。
	SaveMessages(ctx context.Context, msgs ...domain.RawMessage) error
	DeleteMessage(ctx context.Context, chatID int64, id int) error
	// History 返回某会话最近 limit 条消息，按 (Date, ID) 升序。
	History(ctx context.Context, chatID int64, limit int) ([]domain.RawMessage, error)
	LoadBefore(ctx context.Context, chatID int64, beforeID int, limit int) ([]domain.RawMessage, error)
	LoadAfter(ctx context.Context, chatID int64, afterID int, limit int) ([]domain.RawMessage, error)
	// LastMessage 返回 chats.last_message_id 指向的那条消息；未命中返回 nil。
	LastMessage(ctx context.Context, chatID int64, id int) (*domain.RawMessage, error)

	// 实体（字节形态，对应 gotd peers.Cache 语义）
	SaveUsers(ctx context.Context, users ...domain.RawUser) error
	FindUser(ctx context.Context, id int64) (domain.RawUser, bool, error)
	SaveChats(ctx context.Context, chats ...domain.RawChat) error
	FindChat(ctx context.Context, id int64) (domain.RawChat, bool, error)

	// 文件缓存
	LoadFile(ctx context.Context, id string) ([]byte, bool, error)
	SaveFile(ctx context.Context, f FileEntry, data []byte) error

	// 容量
	Size(ctx context.Context) (int64, error)
	Evict(ctx context.Context, limit int64) (int64, error)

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
