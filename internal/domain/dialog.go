package domain

import "time"

// 本文件：会话（Dialog）与成员分页（PeersPage）的充血类型（docs/035 v2 D1）。
// 由 telegram 适配器在边界构造，app 持有并消费。

// 会话类型取值。
const (
	ChatPrivate = "private"
	ChatGroup   = "group"
	ChatChannel = "channel"
)

// Dialog 是会话列表中的一条会话（充血入口）：元数据 + 最后一条消息 + 行为。
type Dialog struct {
	ID             int64
	Type           string // private / group / channel
	Title          string
	UnreadCount    int
	Pinned         bool
	MuteUntil      int64 // 静音截止 Unix 秒，0 表示不静音
	ReadInboxMaxID int64 // 服务端已读位置
	LastMessageID  int64 // 最新消息 ID（top_message）
	SortKey        int64 // 列表排序键（一般是最后消息时间）
	User           *User // 私聊对端用户
	Last           *Message
	RawLast        []byte // Last 的 TL 原始字节（缓存预热用，可为空）
}

// IsMutedAt 判断会话在 now 时刻是否静音（mute_until 未过期）。
func (d *Dialog) IsMutedAt(now time.Time) bool {
	return d != nil && d.MuteUntil > now.Unix()
}

// LastSummary 返回列表预览文案（最后一条消息的 Summary）。
func (d *Dialog) LastSummary() string {
	if d == nil || d.Last == nil {
		return ""
	}
	return d.Last.Summary()
}

// IsPrivate 判断是否私聊会话。
func (d *Dialog) IsPrivate() bool { return d != nil && d.Type == ChatPrivate }

// PeersPage 是一次群成员 / 频道订阅者拉取的分页结果。
type PeersPage struct {
	Users  []*User
	Offset int
	Total  int
	Done   bool
}
