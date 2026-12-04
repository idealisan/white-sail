// Package domain 定义 White Sail 的核心领域实体与枚举。
package domain

// ChatType 会话类型，对应设计文档中的 private | group | channel。
type ChatType string

const (
	ChatPrivate ChatType = "private"
	ChatGroup   ChatType = "group"
	ChatChannel ChatType = "channel"
)

// MessageStatus 消息状态，覆盖乐观发送流程。
type MessageStatus string

const (
	MessageSending MessageStatus = "sending"
	MessageSent    MessageStatus = "sent"
	MessageRead    MessageStatus = "read"
	MessageFailed  MessageStatus = "failed"
)

// User 联系人 / 消息发送者。
type User struct {
	ID          int64
	FirstName   string
	LastName    string
	Username    string
	DisplayName string
	// Phone 是当前登录账号的完整手机号，仅用于设置页本机展示与脱敏回显，
	// 禁止写入日志。
	Phone string
}

// Chat 会话元数据，SortKey 用于按最近活动排序。
type Chat struct {
	ID            int64
	Type          ChatType
	Title         string
	LastMessageID int64
	UnreadCount   int
	Pinned        bool
	Muted         bool
	SortKey       int64
}

// Message 消息缓存。Date 为 Unix 秒；Outgoing 表示是否为自己发出的消息。
// Kind / Media 是富媒体内容类型与元数据（018-B）：纯文本消息 Kind 为零值、
// Media 为 nil；媒体消息的说明文字（caption）仍放在 Text 里。
type Message struct {
	ID       int64
	ChatID   int64
	SenderID int64
	Text     string
	Date     int64
	Outgoing bool
	Status   MessageStatus
	Kind     MessageKind
	Media    *MessageMedia
}

// ProxyEntry 是一个用户自备的代理条目。Pass 属于敏感信息，禁止写入日志与视图状态。
type ProxyEntry struct {
	ID       string
	Type     string // socks5 | http
	Addr     string
	Port     string
	User     string
	Pass     string
	Selected bool
}

// Settings 用户设置，全部持久化到 SQLite 的 state 表，不生成配置文件。
// ProxyEnabled 是总开关，同一时间只使用 ProxyList 中被选中的那一条。
type Settings struct {
	Theme                string
	NotificationsEnabled bool
	APIID                int64
	APIHash              string
	ProxyEnabled         bool
	ProxyList            []ProxyEntry
}
