package domain

// 本文件定义缓存端口（cache.Store）的字节形态（docs/035 v2 §4.3）：
// RawMessage / RawUser / RawChat = 索引元数据 + TL 原始字节。
// TL 编解码责任全部在 internal/telegram 适配器；domain 与 cache 均不依赖 gotd，
// cache 只搬运字节，raw 列仍是 docs/026 规定的唯一权威副本。

// RawMessage 是一条消息的缓存形态：冗余索引列 + TL 原始字节。
// Kind 取值与 MessageKind 一致，由适配器在写入前算好。
type RawMessage struct {
	ChatID   int64
	ID       int
	Date     int64
	SenderID int64
	Outgoing bool
	Kind     string
	Raw      []byte // tg.Message 的 TL 二进制，全保真权威副本
}

// RawMessage 把充血消息投影为缓存形态；Raw 为空（本地乐观消息）时仍可构造，
// 由 cache.SaveMessages 拒绝写入（缓存只收全保真消息）。
func (m *Message) RawMessage() RawMessage {
	if m == nil {
		return RawMessage{}
	}
	return RawMessage{
		ChatID:   m.ChatID,
		ID:       m.ID,
		Date:     m.Date,
		SenderID: m.SenderID,
		Outgoing: m.Out,
		Kind:     string(m.Kind),
		Raw:      m.Raw,
	}
}

// RawUser 是用户实体的缓存形态：ID / 用户名索引列 + TL 原始字节。
type RawUser struct {
	ID       int64
	Username string
	Raw      []byte // tg.User 的 TL 二进制
}

// RawUser 把充血用户投影为缓存形态。
func (u *User) RawUser() RawUser {
	if u == nil {
		return RawUser{}
	}
	return RawUser{ID: u.ID, Username: u.Username, Raw: u.Raw}
}

// RawChat 是会话实体的缓存形态：ID / 标题索引列 + TL 原始字节。
type RawChat struct {
	ID    int64
	Title string
	Raw   []byte // tg.ChatClass 的 TL 二进制（含构造器 ID）
}
