package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// 本文件：Chat 聚合根（docs/035 v2 D1 §4.1）。单会话的全部状态与行为，
// 不变量在方法内部强制；不依赖 gotd/td，不依赖 view，可独立单测。

// Chat 是单会话的聚合根：元数据 + 历史窗口 + 乐观队列 + 已读锁定 + 头像。
// history 必须保持按 (Date, ID) 升序；pending 是尚未被服务端确认的本地消息。
type Chat struct {
	ID             int64
	Type           string // private / group / channel
	Title          string
	UnreadCount    int
	Pinned         bool
	Muted          bool
	ReadInboxMaxID int64 // 服务端已读位置
	LastMessageID  int64 // 最新消息 ID（top_message）
	SortKey        int64 // 列表排序键（一般是最后消息时间）

	history      []*Message // 当前窗口，升序不变量
	pending      []pendingMsg
	pinnedAtRead bool // 锁在已读位置：新消息只写缓存不进窗口
	hasMore      bool
	hasMoreNewer bool
	avatarPath   string
	last         *Message // 列表预览用
}

// pendingMsg 是本地乐观消息：充血 Message + 本地发送状态。
// sending / failed 是 Telegram 没有的本地概念，不写进 domain.Message。
type pendingMsg struct {
	msg    *Message
	status MessageStatus
}

// NewChat 构造一个 Chat 聚合根。
func NewChat(id int64, typ, title string) *Chat {
	return &Chat{
		ID:      id,
		Type:    typ,
		Title:   title,
		history: make([]*Message, 0),
		pending: make([]pendingMsg, 0),
	}
}

// AppendHistory 把消息并入历史窗口：去重（按 ID）、保持 (Date, ID) 升序。
// 历史窗口与列表预览相互独立：打开会话、翻页只改变窗口，不覆盖列表预览。
func (c *Chat) AppendHistory(msgs []*Message) {
	if c == nil {
		return
	}
	all := append(append([]*Message(nil), c.history...), msgs...)
	dedup := make([]*Message, 0, len(all))
	seen := make(map[int]bool)
	sort.SliceStable(all, func(i, j int) bool { return BeforeMsg(all[i], all[j]) })
	for _, m := range all {
		if m == nil {
			continue
		}
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		dedup = append(dedup, m)
	}
	c.history = dedup
}

// SetPreview 设置会话列表预览消息；nil 表示清空预览。
// 预览来自会话列表的最后一条消息或实时更新，与历史窗口加载解耦。
func (c *Chat) SetPreview(m *Message) {
	if c == nil {
		return
	}
	c.last = m
}

// ApplyUpdate 处理实时消息。返回窗口是否变更（供调用方决定是否重渲染）。
// pinnedAtRead 为真时：新消息只更新列表摘要、不追加到当前窗口（避免被新消息拉走）。
func (c *Chat) ApplyUpdate(m *Message) bool {
	if c == nil || m == nil || m.ID <= 0 {
		return false
	}
	id := m.ChatID
	if id == 0 {
		id = c.ID
	}
	if id != c.ID {
		return false
	}
	// 始终更新列表预览用的 last / SortKey / LastMessageID。
	c.last = m
	c.LastMessageID = int64(m.ID)
	if m.Date > 0 {
		c.SortKey = m.Date
	}
	if c.pinnedAtRead {
		// 锁在已读位置：新消息不追加到当前窗口，并解除锁定。
		c.pinnedAtRead = false
		return false
	}
	c.AppendHistory([]*Message{m})
	return true
}

// QueuePending 追加一条乐观发送消息，返回该消息指针。
func (c *Chat) QueuePending(localID int64, text string, now time.Time) *Message {
	if c == nil {
		return nil
	}
	m := &Message{
		ID:     int(localID),
		ChatID: c.ID,
		Text:   text,
		Date:   now.Unix(),
		Out:    true,
		Kind:   KindText,
		Status: StatusSending,
	}
	c.pending = append(c.pending, pendingMsg{msg: m, status: StatusSending})
	return m
}

// ConfirmSent 将本地乐观消息替换为服务端返回的真实消息。
func (c *Chat) ConfirmSent(localID int64, server *Message) {
	if c == nil || server == nil {
		return
	}
	out := c.pending[:0]
	for _, p := range c.pending {
		if int64(p.msg.ID) == localID {
			continue // 移除乐观消息
		}
		out = append(out, p)
	}
	c.pending = out
	c.AppendHistory([]*Message{server})
}

// MarkFailed 将指定本地乐观消息标记为失败。
func (c *Chat) MarkFailed(localID int64) {
	if c == nil {
		return
	}
	for i := range c.pending {
		if int64(c.pending[i].msg.ID) == localID {
			c.pending[i].status = StatusFailed
		}
	}
}

// RemovePending 移除指定本地乐观消息。
func (c *Chat) RemovePending(localID int64) {
	if c == nil {
		return
	}
	out := c.pending[:0]
	for _, p := range c.pending {
		if int64(p.msg.ID) != localID {
			out = append(out, p)
		}
	}
	c.pending = out
}

// PinAtRead 锁定会话在服务端已读位置：新消息只写缓存不进窗口。
func (c *Chat) PinAtRead(readID int64) {
	if c == nil {
		return
	}
	c.ReadInboxMaxID = readID
	c.pinnedAtRead = true
}

// UnpinAtRead 解除已读锁定。
func (c *Chat) UnpinAtRead() {
	if c == nil {
		return
	}
	c.pinnedAtRead = false
}

// IsPinnedAtRead 判断当前是否锁在已读位置。
func (c *Chat) IsPinnedAtRead() bool {
	return c != nil && c.pinnedAtRead
}

// ReadPosition 返回服务端已读位置；0 表示无记录。
func (c *Chat) ReadPosition() int64 {
	if c == nil {
		return 0
	}
	return c.ReadInboxMaxID
}

// Window 返回当前消息窗口：历史 + 乐观消息，按 (Date, ID) 升序。
func (c *Chat) Window() []*Message {
	if c == nil {
		return nil
	}
	all := append([]*Message(nil), c.history...)
	for _, p := range c.pending {
		all = append(all, p.msg)
	}
	sort.SliceStable(all, func(i, j int) bool { return BeforeMsg(all[i], all[j]) })
	return all
}

// Pending 返回该会话的全部乐观消息（含状态）。
func (c *Chat) Pending() []pendingMsg {
	if c == nil {
		return nil
	}
	out := make([]pendingMsg, len(c.pending))
	copy(out, c.pending)
	return out
}

// PendingEntry 是供视图投影的乐观消息条目（导出，避免跨包访问未导出字段）。
type PendingEntry struct {
	ID     int
	Status MessageStatus
}

// PendingEntries 返回乐观消息条目的副本，用于构建消息行状态映射。
func (c *Chat) PendingEntries() []PendingEntry {
	if c == nil {
		return nil
	}
	out := make([]PendingEntry, len(c.pending))
	for i, p := range c.pending {
		out[i] = PendingEntry{ID: p.msg.ID, Status: p.status}
	}
	return out
}

// PendingMessages 返回全部乐观消息的副本，用于按文本匹配移除。
func (c *Chat) PendingMessages() []*Message {
	if c == nil {
		return nil
	}
	out := make([]*Message, len(c.pending))
	for i, p := range c.pending {
		out[i] = p.msg
	}
	return out
}

// HasMore / HasMoreNewer 分页标记。
func (c *Chat) SetHasMore(v bool) {
	if c != nil {
		c.hasMore = v
	}
}
func (c *Chat) SetHasMoreNewer(v bool) {
	if c != nil {
		c.hasMoreNewer = v
	}
}
func (c *Chat) HasMore() bool      { return c != nil && c.hasMore }
func (c *Chat) HasMoreNewer() bool { return c != nil && c.hasMoreNewer }

// AvatarPath 返回已缓存的会话头像文件路径；没有时返回空串。
func (c *Chat) AvatarPath() string {
	if c == nil {
		return ""
	}
	return c.avatarPath
}

// SetAvatarPath 设置头像文件路径。
func (c *Chat) SetAvatarPath(path string) {
	if c == nil {
		return
	}
	c.avatarPath = path
}

// Matches 判断会话是否匹配搜索查询与过滤条件（下沉 applyChatFilter 的条件判断）。
func (c *Chat) Matches(query string, filter ChatFilter) bool {
	if c == nil {
		return false
	}
	if query != "" && !strings.Contains(strings.ToLower(c.Title), query) {
		return false
	}
	if filter == FilterUnread && c.UnreadCount <= 0 {
		return false
	}
	if filter == FilterGroups && c.Type != ChatGroup && c.Type != ChatChannel {
		return false
	}
	return true
}

// Preview 返回会话列表预览文案（最后一条消息的 Summary）。
func (c *Chat) Preview() string {
	if c == nil || c.last == nil {
		return ""
	}
	return c.last.Summary()
}

// Last 返回最后一条消息（供列表预览）。
func (c *Chat) Last() *Message {
	if c == nil {
		return nil
	}
	return c.last
}

// History 返回历史窗口（升序）。
func (c *Chat) History() []*Message {
	if c == nil {
		return nil
	}
	return append([]*Message(nil), c.history...)
}

// SetUnreadCount 设置未读数。
func (c *Chat) SetUnreadCount(n int) {
	if c == nil {
		return
	}
	c.UnreadCount = n
}

// SetPinned 设置置顶。
func (c *Chat) SetPinned(v bool) {
	if c == nil {
		return
	}
	c.Pinned = v
}

// SetMuted 设置静音。
func (c *Chat) SetMuted(v bool) {
	if c == nil {
		return
	}
	c.Muted = v
}

// SetSortKey 设置排序键。
func (c *Chat) SetSortKey(k int64) {
	if c == nil {
		return
	}
	c.SortKey = k
}

// SetTitle 设置会话标题。
func (c *Chat) SetTitle(title string) {
	if c == nil {
		return
	}
	c.Title = title
}

// String 调试用。
func (c *Chat) String() string {
	if c == nil {
		return "<nil Chat>"
	}
	return fmt.Sprintf("Chat{id=%d type=%q title=%q unread=%d pinned=%v muted=%v history=%d pending=%d}",
		c.ID, c.Type, c.Title, c.UnreadCount, c.Pinned, c.Muted, len(c.history), len(c.pending))
}

// ChatTitle 生成会话兜底标题：优先传入标题，为空时用 ID 生成。
func ChatTitle(title string, id int64) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	return fmt.Sprintf("会话 %d", id)
}

// ChatFilter 是会话列表的过滤标签（与 view 取值一致，domain 自持避免跨包）。
type ChatFilter int

const (
	FilterAll ChatFilter = iota
	FilterUnread
	FilterGroups
)
