// Package testutil 提供统一的测试 mock：telegram.Client / store.Store / cache.Store
// 的内存实现，以及构造合成 tg.* 数据的 helper。
//
// 约定：所有测试（app / ui / tui）都应从这里取 mock，让数据经过真实的
// app 投影链路，而不是直接拼 view.MessageRow 等局部数据。所有数据均为合成数据，
// 不接触真实用户消息、联系人或媒体内容。
package testutil

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// ---------- 合成数据 helper ----------

// Msg 构造一条合成消息。
func Msg(id int, chatID int64, text string, unix int64) *tg.Message {
	return &tg.Message{
		ID: id, Message: text, Date: int(unix),
		PeerID: &tg.PeerChat{ChatID: chatID},
		FromID: &tg.PeerUser{UserID: 1},
	}
}

// User 构造一个合成用户（可设置 self 标记）。
func User(id int64, first, last string, self bool) *tg.User {
	u := &tg.User{ID: id, FirstName: first, LastName: last}
	if self {
		u.SetSelf(true)
	}
	return u
}

// Dialog 构造一个合成 Dialog（设置已读位置与最后一条 ID）。
func Dialog(topMessage, readInboxMaxID, unread int) *tg.Dialog {
	return &tg.Dialog{TopMessage: topMessage, ReadInboxMaxID: readInboxMaxID, UnreadCount: unread}
}

// PrivateDialog 构造私聊 DialogEntry（User + Last）。
func PrivateDialog(d *tg.Dialog, u *tg.User, last *tg.Message) telegram.DialogEntry {
	return telegram.DialogEntry{Dialog: d, User: u, Last: last}
}

// ChannelDialog 构造频道/群 DialogEntry（Chat + Last）。
func ChannelDialog(d *tg.Dialog, ch *tg.Channel, last *tg.Message) telegram.DialogEntry {
	return telegram.DialogEntry{Dialog: d, Chat: ch, Last: last}
}

// ---------- telegram.Client mock ----------

// Client 是 telegram.Client 的可配置内存实现，所有返回值均为合成数据。
type Client struct {
	mu sync.Mutex

	DialogsResult   []telegram.DialogEntry
	DialogsErr      error
	SelfResult      *tg.User
	AvatarResult    []byte
	ThumbnailResult []byte
	ThumbnailErr    error
	UsersResult     map[int64]*tg.User
	AuthResult      telegram.AuthFlow // nil 时用默认 AuthFlow
	Starts          int               // 记录 Start 调用次数
	Options         telegram.Options  // NewClient 时记录的选项

	HistoryFn       func(chatID int64, limit int) ([]*tg.Message, error)
	HistoryBeforeFn func(chatID int64, before int64, limit int) ([]*tg.Message, error)
	HistoryAfterFn  func(chatID int64, afterID int64, limit int) ([]*tg.Message, error)
	HistoryAroundFn func(chatID int64, offsetID int64, limit int) ([]*tg.Message, error)
	SendTextFn      func(chatID int64, text string) (*tg.Message, error)

	callback   func(int64, *tg.Message)
	StartBlock chan struct{}
}

func (c *Client) Auth() telegram.AuthFlow {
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
func (c *Client) Dialogs(context.Context) ([]telegram.DialogEntry, error) {
	return c.DialogsResult, c.DialogsErr
}
func (c *Client) Self(context.Context) (*tg.User, error) {
	if c.SelfResult != nil {
		return c.SelfResult, nil
	}
	return User(1, "合成", "本人", true), nil
}
func (c *Client) Avatar(context.Context, int64) ([]byte, error) { return c.AvatarResult, nil }
func (c *Client) Thumbnail(context.Context, tg.InputFileLocationClass) ([]byte, error) {
	return c.ThumbnailResult, c.ThumbnailErr
}

func (c *Client) PhotoID(context.Context, int64) int64 {
	if len(c.AvatarResult) > 0 {
		return 1
	}
	return 0
}
func (c *Client) Users(_ context.Context, ids []int64) ([]*tg.User, error) {
	out := make([]*tg.User, 0, len(ids))
	for _, id := range ids {
		if u := c.UsersResult[id]; u != nil {
			out = append(out, u)
		}
	}
	return out, nil
}
func (c *Client) Peers(context.Context, int64, int, int, string) (telegram.PeersPage, error) {
	return telegram.PeersPage{Done: true}, nil
}
func (c *Client) History(_ context.Context, chatID int64, limit int) ([]*tg.Message, error) {
	if c.HistoryFn != nil {
		return c.HistoryFn(chatID, limit)
	}
	return nil, nil
}
func (c *Client) HistoryBefore(_ context.Context, chatID int64, before int64, limit int) ([]*tg.Message, error) {
	if c.HistoryBeforeFn != nil {
		return c.HistoryBeforeFn(chatID, before, limit)
	}
	return nil, nil
}
func (c *Client) HistoryAfter(_ context.Context, chatID int64, afterID int64, limit int) ([]*tg.Message, error) {
	if c.HistoryAfterFn != nil {
		return c.HistoryAfterFn(chatID, afterID, limit)
	}
	return nil, nil
}
func (c *Client) HistoryAround(_ context.Context, chatID int64, offsetID int64, limit int) ([]*tg.Message, error) {
	if c.HistoryAroundFn != nil {
		return c.HistoryAroundFn(chatID, offsetID, limit)
	}
	return nil, nil
}
func (c *Client) SendText(_ context.Context, chatID int64, text string) (*tg.Message, error) {
	if c.SendTextFn != nil {
		return c.SendTextFn(chatID, text)
	}
	return Msg(99, chatID, text, 1700000000), nil
}
func (c *Client) OnUpdate(cb func(int64, *tg.Message)) {
	c.mu.Lock()
	c.callback = cb
	c.mu.Unlock()
}

// Emit 模拟服务端推送一条实时消息（合成数据）。
func (c *Client) Emit(chatID int64, m *tg.Message) {
	c.mu.Lock()
	cb := c.callback
	c.mu.Unlock()
	if cb != nil {
		cb(chatID, m)
	}
}
func (c *Client) Close() error { return nil }

// AuthFlow 是 telegram.AuthFlow 的可配置 mock。
type AuthFlow struct {
	Delivery    telegram.CodeDelivery
	SignInErr   error
	PasswordErr error
}

func (a *AuthFlow) SendCode(context.Context, string) (telegram.SentCodeInfo, error) {
	delivery := a.Delivery
	if delivery == "" {
		delivery = telegram.CodeDeliveryApp
	}
	return telegram.SentCodeInfo{Hash: "code-hash", Delivery: delivery, Timeout: 60}, nil
}
func (a *AuthFlow) SignIn(context.Context, string, string, string) error { return a.SignInErr }
func (a *AuthFlow) Password(context.Context, string) error               { return a.PasswordErr }

// ---------- store.Store mock ----------

// Store 是 store.Store 的内存实现。
type Store struct {
	mu            sync.Mutex
	SettingsValue domain.Settings
	ChatRecords   []store.ChatRecord
	// DraftMap / OutboxList 模拟主库的草稿与未发消息（docs/026 §3）。
	DraftMap   map[int64]string
	OutboxList []store.OutboxMessage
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
func (s *Store) Chats() ([]store.ChatRecord, error) { return s.ChatsAll() }
func (s *Store) SaveChats(in []store.ChatRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range in {
		found := false
		for i := range s.ChatRecords {
			if s.ChatRecords[i].ID == c.ID {
				s.ChatRecords[i] = c
				found = true
				break
			}
		}
		if !found {
			s.ChatRecords = append(s.ChatRecords, c)
		}
	}
	return nil
}
func (s *Store) Drafts() ([]store.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.Draft, 0, len(s.DraftMap))
	for id, text := range s.DraftMap {
		out = append(out, store.Draft{ChatID: id, Text: text})
	}
	return out, nil
}
func (s *Store) SaveDraft(chatID int64, text string, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.DraftMap == nil {
		s.DraftMap = make(map[int64]string)
	}
	if text == "" {
		delete(s.DraftMap, chatID)
		return nil
	}
	s.DraftMap[chatID] = text
	return nil
}
func (s *Store) DeleteDraft(chatID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.DraftMap, chatID)
	return nil
}
func (s *Store) Outbox() ([]store.OutboxMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.OutboxMessage, len(s.OutboxList))
	for i, m := range s.OutboxList {
		if m.Status == "" || m.Status == store.OutboxSending {
			m.Status = store.OutboxFailed
		}
		out[i] = m
	}
	s.OutboxList = out
	return out, nil
}
func (s *Store) SaveOutbox(m store.OutboxMessage) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.OutboxList {
		if m.LocalID != 0 && s.OutboxList[i].LocalID == m.LocalID {
			s.OutboxList[i] = m
			return m.LocalID, nil
		}
	}
	m.LocalID = int64(len(s.OutboxList) + 1)
	s.OutboxList = append(s.OutboxList, m)
	return m.LocalID, nil
}
func (s *Store) DeleteOutbox(localID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.OutboxList[:0]
	for _, m := range s.OutboxList {
		if m.LocalID != localID {
			out = append(out, m)
		}
	}
	s.OutboxList = out
	return nil
}
func (s *Store) Close() error { return nil }

// ---------- cache.Store mock ----------

// Cache 是 cache.Store 的内存实现，消息按 (Date,ID) 升序维护。
type Cache struct {
	mu       sync.Mutex
	Messages map[int64][]*tg.Message
	Users    map[int64]*tg.User
	Files    map[string][]byte
}

func NewCache() *Cache {
	return &Cache{
		Messages: make(map[int64][]*tg.Message),
		Users:    make(map[int64]*tg.User),
		Files:    make(map[string][]byte),
	}
}
func (c *Cache) LoadMessage(_ context.Context, chatID int64, id int) (*tg.Message, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.Messages[chatID] {
		if m.ID == id {
			return m, true, nil
		}
	}
	return nil, false, nil
}
func (c *Cache) SaveMessages(_ context.Context, msgs ...*tg.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range msgs {
		if m == nil {
			continue
		}
		chatID := domain.ChatID(m)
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
		sort.Slice(items, func(i, j int) bool { return domain.Before(items[i], items[j]) })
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
func (c *Cache) History(_ context.Context, chatID int64, limit int) ([]*tg.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := append([]*tg.Message(nil), c.Messages[chatID]...)
	if limit > 0 && len(items) > limit {
		items = items[len(items)-limit:]
	}
	return items, nil
}
func (c *Cache) LoadBefore(_ context.Context, chatID int64, beforeID int, limit int) ([]*tg.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*tg.Message, 0)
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
func (c *Cache) LoadAfter(_ context.Context, chatID int64, afterID int, limit int) ([]*tg.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*tg.Message, 0)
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
func (c *Cache) LastMessage(_ context.Context, chatID int64, id int) (*tg.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.Messages[chatID] {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, nil
}
func (c *Cache) SaveUsers(_ context.Context, users ...*tg.User) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, u := range users {
		if u != nil {
			c.Users[u.ID] = u
		}
	}
	return nil
}
func (c *Cache) FindUser(_ context.Context, id int64) (*tg.User, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	u, ok := c.Users[id]
	return u, ok, nil
}
func (c *Cache) SaveChats(context.Context, ...tg.ChatClass) error            { return nil }
func (c *Cache) FindChat(context.Context, int64) (tg.ChatClass, bool, error) { return nil, false, nil }
func (c *Cache) LoadFile(context.Context, string) ([]byte, bool, error)      { return nil, false, nil }
func (c *Cache) SaveFile(_ context.Context, f cache.FileEntry, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Files[f.ID] = append([]byte(nil), data...)
	return nil
}
func (c *Cache) Size(context.Context) (int64, error)         { return 0, nil }
func (c *Cache) Evict(context.Context, int64) (int64, error) { return 0, nil }
func (c *Cache) OverLimit(context.Context, int64) (bool, error) {
	return false, nil
}
func (c *Cache) Clear(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Files = map[string][]byte{}
	c.Messages = map[int64][]*tg.Message{}
	return nil
}
func (c *Cache) StartupMaintenance(context.Context, int64) (int64, error) { return 0, nil }
func (c *Cache) Reclaim(context.Context) error                            { return nil }
func (c *Cache) SaveUserFull(context.Context, int64, *tg.UserFull) error  { return nil }
func (c *Cache) FindUserFull(context.Context, int64) (*tg.UserFull, bool, error) {
	return nil, false, nil
}
func (c *Cache) SaveChatFull(context.Context, int64, *tg.ChatFull) error { return nil }
func (c *Cache) FindChatFull(context.Context, int64) (*tg.ChatFull, bool, error) {
	return nil, false, nil
}
func (c *Cache) SaveChannels(context.Context, ...*tg.Channel) error { return nil }
func (c *Cache) FindChannel(context.Context, int64) (*tg.Channel, bool, error) {
	return nil, false, nil
}
func (c *Cache) SaveChannelFull(context.Context, int64, *tg.ChannelFull) error { return nil }
func (c *Cache) FindChannelFull(context.Context, int64) (*tg.ChannelFull, bool, error) {
	return nil, false, nil
}
func (c *Cache) Close() error { return nil }

// 编译期断言：所有 mock 完整实现对应接口。
var (
	_ telegram.Client   = (*Client)(nil)
	_ telegram.AuthFlow = (*AuthFlow)(nil)
	_ store.Store       = (*Store)(nil)
	_ cache.Store       = (*Cache)(nil)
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
type MsgOption func(*tg.Message)

func Outgoing(m *tg.Message)  { m.Out = true }
func From(id int64) MsgOption { return func(m *tg.Message) { m.FromID = &tg.PeerUser{UserID: id} } }
func Media(media tg.MessageMediaClass) MsgOption {
	return func(m *tg.Message) { m.Media = media }
}
func PhotoMsg(w, h int) MsgOption {
	return Media(&tg.MessageMediaPhoto{Photo: &tg.Photo{Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{W: w, H: h}}}})
}

// documentMsg 构造带文档媒体的合成消息。
func documentMsg(mime string, size int64, attrs ...tg.DocumentAttributeClass) MsgOption {
	return Media(&tg.MessageMediaDocument{Document: &tg.Document{
		ID: 1, MimeType: mime, Size: size, Attributes: attrs,
	}})
}

// StickerMsg 构造贴纸消息（Sticker + ImageSize 属性）。
func StickerMsg(w, h int) MsgOption {
	return documentMsg("image/webp", 4096,
		&tg.DocumentAttributeSticker{Alt: "🙂", Stickerset: &tg.InputStickerSetEmpty{}},
		&tg.DocumentAttributeImageSize{W: w, H: h},
	)
}

// GIFMsg 构造动图消息（Animated + ImageSize 属性）。
func GIFMsg(w, h, duration int) MsgOption {
	return documentMsg("image/gif", 81920,
		&tg.DocumentAttributeAnimated{},
		&tg.DocumentAttributeImageSize{W: w, H: h},
		&tg.DocumentAttributeFilename{FileName: "合成动图.gif"},
	)
}

// VideoMsg 构造视频消息（Video + Filename 属性）。
func VideoMsg(w, h, duration int) MsgOption {
	return documentMsg("video/mp4", 1<<20,
		&tg.DocumentAttributeVideo{W: w, H: h, Duration: float64(duration)},
		&tg.DocumentAttributeFilename{FileName: "合成视频.mp4"},
	)
}

// VideoNoteMsg 构造圆形视频消息（RoundMessage 的 Video 属性）。
func VideoNoteMsg(duration int) MsgOption {
	return documentMsg("video/mp4", 1<<20,
		&tg.DocumentAttributeVideo{RoundMessage: true, W: 240, H: 240, Duration: float64(duration)},
	)
}

// VoiceMsg 构造语音消息（Voice 的 Audio 属性）。
func VoiceMsg(duration int) MsgOption {
	return documentMsg("audio/ogg", 40960,
		&tg.DocumentAttributeAudio{Voice: true, Duration: duration},
		&tg.DocumentAttributeFilename{FileName: "合成语音.ogg"},
	)
}

// AudioMsg 构造音乐消息（带标题的 Audio 属性）。
func AudioMsg(title string, duration int) MsgOption {
	return documentMsg("audio/mpeg", 1<<20,
		&tg.DocumentAttributeAudio{Duration: duration, Title: title},
		&tg.DocumentAttributeFilename{FileName: "合成音乐.mp3"},
	)
}

// FileMsg 构造普通文件消息（Filename 属性）。
func FileMsg(name string, size int64) MsgOption {
	return documentMsg("application/octet-stream", size,
		&tg.DocumentAttributeFilename{FileName: name},
	)
}

// NewMsg 用 option 构造合成消息（Msg 的增强版）。
func NewMsg(id int, chatID int64, text string, unix int64, opts ...MsgOption) *tg.Message {
	m := Msg(id, chatID, text, unix)
	for _, o := range opts {
		o(m)
	}
	return m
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
