package domain

import (
	"context"
	"time"
)

// 本文件：领域端口接口（docs/035 v2 D2 §4.2）。
// domain 持有端口，store / cache / telegram 作为基础设施适配器实现它们；
// app 只依赖 domain，不再直接 import store/cache/telegram 包。

// ChatMeta 是会话列表的轻量元数据（domain 自有，由 store 仓储搬运）。
type ChatMeta struct {
	ID             int64
	Type           string
	Title          string
	UnreadCount    int
	Pinned         bool
	Muted          bool
	SortKey        int64
	LastMessageID  int64
	ReadInboxMaxID int64
}

// ChatRepository 是会话与设置的仓储端口（由 store 实现）。
type ChatRepository interface {
	Settings() (Settings, error)
	SaveSettings(Settings) error
	Chats() ([]ChatMeta, error)
	SaveChats([]ChatMeta) error
	Close() error
}

// MessageCache 是消息缓存端口（由 cache 实现，字节版）。
// cache 只搬运 RawMessage（元数据 + TL 原始字节），不解析 tg；
// TL 编解码由 telegram 适配器在边界完成（docs/035 §4.3）。
type MessageCache interface {
	History(ctx context.Context, chatID int64, limit int) ([]RawMessage, error)
	SaveMessages(ctx context.Context, msgs ...RawMessage) error
	LoadBefore(ctx context.Context, chatID int64, beforeID int, limit int) ([]RawMessage, error)
	LoadAfter(ctx context.Context, chatID int64, afterID int, limit int) ([]RawMessage, error)
	LastMessage(ctx context.Context, chatID int64, id int) (*RawMessage, error)
	DeleteMessage(ctx context.Context, chatID int64, id int) error
	SaveUsers(ctx context.Context, users ...RawUser) error
	FindUser(ctx context.Context, id int64) (RawUser, bool, error)
	SaveChats(ctx context.Context, chats ...RawChat) error
	FindChat(ctx context.Context, id int64) (RawChat, bool, error)
	Close() error
}

// SentCodeInfo 是发送验证码后的返回信息（domain 自有，不依赖 gotd）。
type SentCodeInfo struct {
	Hash         string
	Delivery     string // app / sms / call 等
	NextDelivery string // 下一渠道（如 sms）
	Timeout      int    // 服务端建议的等待秒数
}

// AuthFlow 是手机号 → 验证码 → 两步验证的登录流程端口（由 telegram 适配器实现）。
type AuthFlow interface {
	SendCode(ctx context.Context, phone string) (SentCodeInfo, error)
	SignIn(ctx context.Context, phone, codeHash, code string) error
	Password(ctx context.Context, password string) error
}

// Messenger 是 Telegram 客户端端口（由 telegram 适配器实现）。
type Messenger interface {
	Auth() AuthFlow
	Start(ctx context.Context) error
	Dialogs(ctx context.Context) ([]Dialog, error)
	History(ctx context.Context, chatID int64, limit int) ([]*Message, error)
	HistoryBefore(ctx context.Context, chatID int64, before int64, limit int) ([]*Message, error)
	HistoryAfter(ctx context.Context, chatID int64, afterID int64, limit int) ([]*Message, error)
	HistoryAround(ctx context.Context, chatID int64, offsetID int64, limit int) ([]*Message, error)
	SendText(ctx context.Context, chatID int64, text string) (*Message, error)
	Self(ctx context.Context) (*User, error)
	Avatar(ctx context.Context, chatID int64) ([]byte, error)
	Users(ctx context.Context, ids []int64) ([]*User, error)
	Peers(ctx context.Context, chatID int64, offset, limit int, query string) (PeersPage, error)
	OnUpdate(func(chatID int64, m *Message))
	Close() error
}

// Now 返回当前时间（供端口实现与测试使用，可被替换）。
var Now = time.Now
