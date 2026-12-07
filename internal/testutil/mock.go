// Package testutil 提供统一的测试 mock：telegram.Client / store.Store / cache.Store
// 的内存实现，以及构造合成充血领域对象的 helper。
//
// 约定：所有测试（app / ui / tui）都应从这里取 mock，让数据经过真实的
// app 投影链路，而不是直接拼 view.MessageRow 等局部数据。所有数据均为合成数据，
// 不接触真实用户消息、联系人或媒体内容；本包不导入 gotd/td。
package testutil

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// ---------- 合成数据 helper ----------

// freshMessage 复制消息并通过适配器重算 Raw，保证测试里「字段 → TL」一致。
func freshMessage(m *domain.Message) *domain.Message {
	if m == nil {
		return nil
	}
	cp := *m
	if raw, err := telegram.EncodeMessageFromDomain(&cp); err == nil {
		cp.Raw = raw
	}
	return &cp
}

func freshUser(u *domain.User) *domain.User {
	if u == nil {
		return nil
	}
	cp := *u
	if raw, err := telegram.EncodeUserFromDomain(&cp); err == nil {
		cp.Raw = raw
	}
	return &cp
}

func freshMessages(msgs []*domain.Message) []*domain.Message {
	out := make([]*domain.Message, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, freshMessage(m))
	}
	return out
}

// Msg 构造一条合成充血消息。
func Msg(id int, chatID int64, text string, unix int64) *domain.Message {
	return freshMessage(&domain.Message{
		ID: id, ChatID: chatID, SenderID: 1, Text: text, Date: unix,
		Kind: domain.KindText, Status: domain.StatusSent,
	})
}

// User 构造一个合成充血用户（可设置 self 标记）。
func User(id int64, first, last string, self bool) *domain.User {
	return freshUser(&domain.User{ID: id, FirstName: first, LastName: last, Self: self})
}

// Dialog 构造一个合成 domain.Dialog（已读位置与未读数）。
func Dialog(topMessage, readInboxMaxID, unread int) domain.Dialog {
	return domain.Dialog{
		LastMessageID:  int64(topMessage),
		ReadInboxMaxID: int64(readInboxMaxID),
		UnreadCount:    unread,
	}
}

// PrivateDialog 构造私聊 domain.Dialog（User + Last）。
func PrivateDialog(d domain.Dialog, u *domain.User, last *domain.Message) domain.Dialog {
	d.Type = domain.ChatPrivate
	d.User = u
	if u != nil {
		d.ID = u.ID
		d.Title = u.DisplayName()
	}
	d.Last = last
	if last != nil {
		d.SortKey = last.Date
		d.RawLast = last.Raw
	}
	return d
}

// ChannelDialog 构造群 / 频道 domain.Dialog（ID + 标题 + Last）。
func ChannelDialog(d domain.Dialog, id int64, title string, last *domain.Message) domain.Dialog {
	d.Type = domain.ChatGroup
	d.ID = id
	d.Title = title
	d.Last = last
	if last != nil {
		d.SortKey = last.Date
		d.RawLast = last.Raw
	}
	return d
}

// ---------- telegram.Client mock ----------

// Client 是 telegram.Client 的可配置内存实现，所有返回值均为合成数据。
type Client struct {
	mu sync.Mutex

	DialogsResult []domain.Dialog
	DialogsErr    error
	SelfResult    *domain.User
	AvatarResult  []byte
	UsersResult   map[int64]*domain.User
	AuthResult    domain.AuthFlow // nil 时用默认 AuthFlow
	Starts        int             // 记录 Start 调用次数

	HistoryFn       func(chatID int64, limit int) ([]*domain.Message, error)
	HistoryBeforeFn func(chatID int64, before int64, limit int) ([]*domain.Message, error)
	HistoryAfterFn  func(chatID int64, afterID int64, limit int) ([]*domain.Message, error)
	HistoryAroundFn func(chatID int64, offsetID int64, limit int) ([]*domain.Message, error)
	SendTextFn      func(chatID int64, text string) (*domain.Message, error)

	callback   func(int64, *domain.Message)
	StartBlock chan struct{}
}

func (c *Client) Auth() domain.AuthFlow {
	if c.AuthResult != nil {
		return c.AuthResult
	}
	return &AuthFlow{}
}
func (c *Client) Start(ctx context.Context) error {
	c.mu.Lock()
	c.Starts++
	c.mu.Unlock()
	if c.StartBlock != nil {
		select {
		case <-c.StartBlock:
		case <-ctx.Done():
		}
	}
	return nil
}
func (c *Client) Dialogs(context.Context) ([]domain.Dialog, error) {
	out := make([]domain.Dialog, len(c.DialogsResult))
	copy(out, c.DialogsResult)
	for i := range out {
		out[i].User = freshUser(out[i].User)
		out[i].Last = freshMessage(out[i].Last)
		if out[i].Last != nil {
			out[i].RawLast = out[i].Last.Raw
		}
	}
	return out, c.DialogsErr
}
func (c *Client) Self(context.Context) (*domain.User, error) {
	if c.SelfResult != nil {
		return freshUser(c.SelfResult), nil
	}
	return User(1, "合成", "本人", true), nil
}
func (c *Client) Avatar(context.Context, int64) ([]byte, error) { return c.AvatarResult, nil }
func (c *Client) Users(_ context.Context, ids []int64) ([]*domain.User, error) {
	out := make([]*domain.User, 0, len(ids))
	for _, id := range ids {
		if u := c.UsersResult[id]; u != nil {
			out = append(out, freshUser(u))
		}
	}
	return out, nil
}
func (c *Client) Peers(context.Context, int64, int, int, string) (domain.PeersPage, error) {
	return domain.PeersPage{Done: true}, nil
}
func (c *Client) History(_ context.Context, chatID int64, limit int) ([]*domain.Message, error) {
	if c.HistoryFn != nil {
		msgs, err := c.HistoryFn(chatID, limit)
		return freshMessages(msgs), err
	}
	return nil, nil
}
func (c *Client) HistoryBefore(_ context.Context, chatID int64, before int64, limit int) ([]*domain.Message, error) {
	if c.HistoryBeforeFn != nil {
		msgs, err := c.HistoryBeforeFn(chatID, before, limit)
		return freshMessages(msgs), err
	}
	return nil, nil
}
func (c *Client) HistoryAfter(_ context.Context, chatID int64, afterID int64, limit int) ([]*domain.Message, error) {
	if c.HistoryAfterFn != nil {
		msgs, err := c.HistoryAfterFn(chatID, afterID, limit)
		return freshMessages(msgs), err
	}
	return nil, nil
}
func (c *Client) HistoryAround(_ context.Context, chatID int64, offsetID int64, limit int) ([]*domain.Message, error) {
	if c.HistoryAroundFn != nil {
		msgs, err := c.HistoryAroundFn(chatID, offsetID, limit)
		return freshMessages(msgs), err
	}
	return nil, nil
}
func (c *Client) SendText(_ context.Context, chatID int64, text string) (*domain.Message, error) {
	if c.SendTextFn != nil {
		m, err := c.SendTextFn(chatID, text)
		return freshMessage(m), err
	}
	return Msg(99, chatID, text, 1700000000), nil
}
func (c *Client) OnUpdate(cb func(int64, *domain.Message)) {
	c.mu.Lock()
	c.callback = cb
	c.mu.Unlock()
}

// Emit 模拟服务端推送一条实时消息（合成数据）。
func (c *Client) Emit(chatID int64, m *domain.Message) {
	c.mu.Lock()
	cb := c.callback
	c.mu.Unlock()
	if cb != nil {
		cb(chatID, freshMessage(m))
	}
}
func (c *Client) Close() error { return nil }

// AuthFlow 是 domain.AuthFlow 的可配置 mock。
type AuthFlow struct {
	Delivery    string
	SignInErr   error
	PasswordErr error
}

func (a *AuthFlow) SendCode(context.Context, string) (domain.SentCodeInfo, error) {
	delivery := a.Delivery
	if delivery == "" {
		delivery = "app"
	}
	return domain.SentCodeInfo{Hash: "code-hash", Delivery: delivery, Timeout: 60}, nil
}
func (a *AuthFlow) SignIn(context.Context, string, string, string) error { return a.SignInErr }
func (a *AuthFlow) Password(context.Context, string) error               { return a.PasswordErr }

// ---------- store.Store mock ----------

// Store 是 store.Store 的内存实现。
type Store struct {
	mu            sync.Mutex
	SettingsValue domain.Settings
	ChatRecords   []store.ChatRecord
}

func (s *Store) Settings() (domain.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.SettingsValue, nil
}
func (s *Store) SaveSettings(v domain.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SettingsValue = v
	return nil
}
func (s *Store) ChatsAll() ([]store.ChatRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.ChatRecord(nil), s.ChatRecords...), nil
}
func (s *Store) Chats() ([]domain.ChatMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.ChatMeta, 0, len(s.ChatRecords))
	for _, c := range s.ChatRecords {
		out = append(out, domain.ChatMeta{
			ID:             c.ID,
			Type:           c.Type,
			Title:          c.Title,
			UnreadCount:    c.UnreadCount,
			Pinned:         c.Pinned,
			Muted:          c.Muted,
			SortKey:        c.SortKey,
			LastMessageID:  c.LastMessageID,
			ReadInboxMaxID: c.ReadInboxMaxID,
		})
	}
	return out, nil
}
func (s *Store) SaveChats(in []domain.ChatMeta) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range in {
		found := false
		for i := range s.ChatRecords {
			if s.ChatRecords[i].ID == c.ID {
				s.ChatRecords[i] = store.ChatRecord{
					ID:             c.ID,
					Type:           c.Type,
					Title:          c.Title,
					UnreadCount:    c.UnreadCount,
					Pinned:         c.Pinned,
					Muted:          c.Muted,
					SortKey:        c.SortKey,
					LastMessageID:  c.LastMessageID,
					ReadInboxMaxID: c.ReadInboxMaxID,
				}
				found = true
				break
			}
		}
		if !found {
			s.ChatRecords = append(s.ChatRecords, store.ChatRecord{
				ID:             c.ID,
				Type:           c.Type,
				Title:          c.Title,
				UnreadCount:    c.UnreadCount,
				Pinned:         c.Pinned,
				Muted:          c.Muted,
				SortKey:        c.SortKey,
				LastMessageID:  c.LastMessageID,
				ReadInboxMaxID: c.ReadInboxMaxID,
			})
		}
	}
	return nil
}
func (s *Store) Close() error { return nil }

// ---------- cache.Store mock ----------

// Cache 是 cache.Store 的内存实现，消息按 (Date,ID) 升序维护。
// 与生产实现一致：只接受 Raw 非空的全保真条目。
type Cache struct {
	mu       sync.Mutex
	Messages map[int64][]domain.RawMessage
	Users    map[int64]domain.RawUser
	Chats    map[int64]domain.RawChat
	Files    map[string][]byte
}

func NewCache() *Cache {
	return &Cache{
		Messages: make(map[int64][]domain.RawMessage),
		Users:    make(map[int64]domain.RawUser),
		Chats:    make(map[int64]domain.RawChat),
		Files:    make(map[string][]byte),
	}
}

func rawLess(a, b domain.RawMessage) bool {
	if a.Date != b.Date {
		return a.Date < b.Date
	}
	return a.ID < b.ID
}

func (c *Cache) LoadMessage(_ context.Context, chatID int64, id int) (domain.RawMessage, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.Messages[chatID] {
		if m.ID == id {
			return m, true, nil
		}
	}
	return domain.RawMessage{}, false, nil
}
func (c *Cache) SaveMessages(_ context.Context, msgs ...domain.RawMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range msgs {
		if len(m.Raw) == 0 {
			return fmt.Errorf("testutil: 拒绝空 Raw 消息 %d", m.ID)
		}
		chatID := m.ChatID
		items := c.Messages[chatID]
		found := false
		for i := range items {
			if items[i].ID == m.ID {
				items[i] = m
				found = true
				break
			}
		}
		if !found {
			items = append(items, m)
		}
		sort.Slice(items, func(i, j int) bool { return rawLess(items[i], items[j]) })
		c.Messages[chatID] = items
	}
	return nil
}
func (c *Cache) DeleteMessage(_ context.Context, chatID int64, id int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.Messages[chatID][:0]
	for _, m := range c.Messages[chatID] {
		if m.ID != id {
			out = append(out, m)
		}
	}
	c.Messages[chatID] = out
	return nil
}
func (c *Cache) History(_ context.Context, chatID int64, limit int) ([]domain.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := append([]domain.RawMessage(nil), c.Messages[chatID]...)
	if limit > 0 && len(items) > limit {
		items = items[len(items)-limit:]
	}
	return items, nil
}
func (c *Cache) LoadBefore(_ context.Context, chatID int64, beforeID int, limit int) ([]domain.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]domain.RawMessage, 0)
	for _, m := range c.Messages[chatID] {
		if m.ID < beforeID {
			out = append(out, m)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}
func (c *Cache) LoadAfter(_ context.Context, chatID int64, afterID int, limit int) ([]domain.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]domain.RawMessage, 0)
	for _, m := range c.Messages[chatID] {
		if m.ID > afterID {
			out = append(out, m)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (c *Cache) LastMessage(_ context.Context, chatID int64, id int) (*domain.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.Messages[chatID] {
		if m.ID == id {
			cp := m
			return &cp, nil
		}
	}
	return nil, nil
}
func (c *Cache) SaveUsers(_ context.Context, users ...domain.RawUser) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, u := range users {
		if u.ID != 0 {
			c.Users[u.ID] = u
		}
	}
	return nil
}
func (c *Cache) FindUser(_ context.Context, id int64) (domain.RawUser, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	u, ok := c.Users[id]
	return u, ok, nil
}
func (c *Cache) SaveChats(_ context.Context, chats ...domain.RawChat) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ch := range chats {
		if ch.ID != 0 {
			c.Chats[ch.ID] = ch
		}
	}
	return nil
}
func (c *Cache) FindChat(_ context.Context, id int64) (domain.RawChat, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.Chats[id]
	return ch, ok, nil
}
func (c *Cache) LoadFile(context.Context, string) ([]byte, bool, error) { return nil, false, nil }
func (c *Cache) SaveFile(_ context.Context, f cache.FileEntry, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Files[f.ID] = append([]byte(nil), data...)
	return nil
}
func (c *Cache) Size(context.Context) (int64, error)         { return 0, nil }
func (c *Cache) Evict(context.Context, int64) (int64, error) { return 0, nil }
func (c *Cache) Close() error                                { return nil }

// 编译期断言：所有 mock 完整实现对应接口。
var (
	_ domain.Messenger = (*Client)(nil)
	_ domain.AuthFlow  = (*AuthFlow)(nil)
	_ store.Store      = (*Store)(nil)
	_ cache.Store      = (*Cache)(nil)
)

// ---------- Renderer spy ----------

// Renderer 记录 app 推给视图的所有状态快照（view.Renderer 的 spy 实现）。
type Renderer struct {
	mu     sync.Mutex
	states []view.State
	closed bool
}

func (r *Renderer) SetState(s view.State) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, s)
}
func (r *Renderer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
}
func (r *Renderer) Snapshot() ([]view.State, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]view.State(nil), r.states...), r.closed
}
func (r *Renderer) Last() (view.State, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return view.State{}, false
	}
	return r.states[len(r.states)-1], true
}

// ---------- 通用助手 ----------

// Eventually 轮询直到 cond 成立（3 秒超时，5ms 间隔），用于等待异步 runAsync 完成。
func Eventually(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("等待条件超时")
}

// PNG 生成一张合成纯色 PNG（用于头像等图片 mock）。
func PNG(r, g, b uint8) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// ---------- 消息 option helper ----------

// MsgOption 定制 Msg 生成的消息。
type MsgOption func(*domain.Message)

func Outgoing(m *domain.Message) { m.Out = true }
func From(id int64) MsgOption    { return func(m *domain.Message) { m.SenderID = id } }

// Media 设置富媒体种类与展示元数据。
func Media(kind domain.MessageKind, media *domain.MessageMedia) MsgOption {
	return func(m *domain.Message) {
		m.Kind = kind
		m.Media = media
	}
}

func PhotoMsg(w, h int) MsgOption {
	return Media(domain.KindPhoto, &domain.MessageMedia{Width: w, Height: h})
}

// NewMsg 用 option 构造合成消息（Msg 的增强版）。
func NewMsg(id int, chatID int64, text string, unix int64, opts ...MsgOption) *domain.Message {
	m := Msg(id, chatID, text, unix)
	for _, o := range opts {
		o(m)
	}
	return freshMessage(m)
}

// HasMessage 判断状态里的消息行是否含指定 ID 与状态。
func HasMessage(rows []view.MessageRow, id int64, status view.MessageStatus) bool {
	for _, r := range rows {
		if r.ID == id && r.Status == status {
			return true
		}
	}
	return false
}

var _ view.Renderer = (*Renderer)(nil)
