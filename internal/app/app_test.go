package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// 以下假实现只用于测试，不依赖真实网络、GUI 框架，也不在仓库外写临时文件。

type fakeRenderer struct {
	mu     sync.Mutex
	states []view.State
	closed bool
}

func (r *fakeRenderer) SetState(s view.State) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, s)
}

func (r *fakeRenderer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
}

func (r *fakeRenderer) snapshot() ([]view.State, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]view.State(nil), r.states...), r.closed
}

type fakeStore struct {
	mu       sync.Mutex
	settings domain.Settings
	chats    []domain.Chat
	messages map[int64][]domain.Message
	closed   bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{messages: make(map[int64][]domain.Message)}
}

func (s *fakeStore) Settings() (domain.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, nil
}

func (s *fakeStore) SaveSettings(v domain.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = v
	return nil
}

func (s *fakeStore) Chats() ([]domain.Chat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Chat(nil), s.chats...), nil
}

func (s *fakeStore) SaveChats(in []domain.Chat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range in {
		found := false
		for i := range s.chats {
			if s.chats[i].ID == c.ID {
				s.chats[i] = c
				found = true
				break
			}
		}
		if !found {
			s.chats = append(s.chats, c)
		}
	}
	return nil
}

func (s *fakeStore) Messages(chatID int64, before int64, limit int) ([]domain.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Message, 0)
	for _, m := range s.messages[chatID] {
		if before > 0 && m.Date >= before {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID < out[j].ID
		}
		return out[i].Date < out[j].Date
	})
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (s *fakeStore) MessagesBefore(chatID int64, beforeID int64, limit int) ([]domain.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Message, 0)
	for _, m := range s.messages[chatID] {
		if m.ID < beforeID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID < out[j].ID
		}
		return out[i].Date < out[j].Date
	})
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (s *fakeStore) MessagesAfter(chatID int64, afterID int64, limit int) ([]domain.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Message, 0)
	for _, m := range s.messages[chatID] {
		if m.ID > afterID {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID < out[j].ID
		}
		return out[i].Date < out[j].Date
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *fakeStore) SaveMessages(in []domain.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range in {
		items := s.messages[m.ChatID]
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
		s.messages[m.ChatID] = items
	}
	return nil
}

func (s *fakeStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}

type fakeAuth struct {
	signInErr   error
	passwordErr error
	delivery    telegram.CodeDelivery
}

func (f *fakeAuth) SendCode(context.Context, string) (telegram.SentCodeInfo, error) {
	return telegram.SentCodeInfo{
		Hash:     "code-hash",
		Delivery: f.delivery,
		Timeout:  60,
	}, nil
}
func (f *fakeAuth) SignIn(context.Context, string, string, string) error {
	return f.signInErr
}
func (f *fakeAuth) Password(context.Context, string) error { return f.passwordErr }

type fakeClient struct {
	mu            sync.Mutex
	auth          *fakeAuth
	dialogs       []domain.Chat
	history       func(int64, int) ([]domain.Message, error)
	historyBefore func(int64, int64, int) ([]domain.Message, error)
	historyAfter  func(int64, int64, int) ([]domain.Message, error)
	self          domain.User
	send          func(int64, string) (domain.Message, error)
	callback      func(domain.Message)
	captured      telegram.Options
	starts        int
	closed        bool
}

func (f *fakeClient) options() telegram.Options {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.captured
}

func (f *fakeClient) Auth() telegram.AuthFlow {
	if f.auth == nil {
		f.auth = &fakeAuth{}
	}
	return f.auth
}

func (f *fakeClient) Start(context.Context) error {
	f.mu.Lock()
	f.starts++
	f.mu.Unlock()
	return nil
}

func (f *fakeClient) Dialogs(context.Context) ([]domain.Chat, error) {
	return f.dialogs, nil
}

func (f *fakeClient) History(_ context.Context, chatID int64, limit int) ([]domain.Message, error) {
	if f.history != nil {
		return f.history(chatID, limit)
	}
	return nil, nil
}

func (f *fakeClient) HistoryBefore(_ context.Context, chatID int64, before int64, limit int) ([]domain.Message, error) {
	if f.historyBefore != nil {
		return f.historyBefore(chatID, before, limit)
	}
	return nil, nil
}

func (f *fakeClient) HistoryAfter(_ context.Context, chatID int64, afterID int64, limit int) ([]domain.Message, error) {
	if f.historyAfter != nil {
		return f.historyAfter(chatID, afterID, limit)
	}
	return nil, nil
}

func (f *fakeClient) Self(context.Context) (domain.User, error) {
	return f.self, nil
}

func (f *fakeClient) Avatar(context.Context, int64) ([]byte, error) {
	return nil, nil
}

func (f *fakeClient) Users(context.Context, []int64) ([]domain.User, error) {
	return nil, nil
}

func (f *fakeClient) Peers(context.Context, int64, int, int, string) (telegram.PeersPage, error) {
	return telegram.PeersPage{Done: true}, nil
}

func (f *fakeClient) SendText(_ context.Context, chatID int64, text string) (domain.Message, error) {
	if f.send != nil {
		return f.send(chatID, text)
	}
	return domain.Message{ID: 99, ChatID: chatID, Text: text, Date: time.Now().Unix(), Outgoing: true, Status: domain.MessageSent}, nil
}

func (f *fakeClient) OnUpdate(cb func(domain.Message)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.callback = cb
}

func (f *fakeClient) emit(msg domain.Message) {
	f.mu.Lock()
	cb := f.callback
	f.mu.Unlock()
	if cb != nil {
		cb(msg)
	}
}

func (f *fakeClient) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func clientFactory(c *fakeClient) ClientFactory {
	return func(opts telegram.Options) (telegram.Client, error) {
		c.mu.Lock()
		c.captured = opts
		c.mu.Unlock()
		return c, nil
	}
}

func newTestApp(t *testing.T, st store.Store, c *fakeClient) *App {
	t.Helper()
	a, err := New(Deps{
		Store:     st,
		DataDir:   filepath.Join("..", "..", "TMP"),
		NewClient: clientFactory(c),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	a.BindRenderer(&fakeRenderer{})
	return a
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

func hasMessage(rows []view.MessageRow, id int64, status view.MessageStatus) bool {
	for _, row := range rows {
		if row.ID == id && row.Status == status {
			return true
		}
	}
	return false
}

func TestInitialScreenFromSettings(t *testing.T) {
	empty := newTestApp(t, newFakeStore(), &fakeClient{})
	if got := empty.State().Screen; got != view.ScreenCredentials {
		t.Fatalf("无凭据首屏 = %s, want %s", got, view.ScreenCredentials)
	}

	st := newFakeStore()
	st.settings = domain.Settings{APIID: 42, APIHash: "0123456789abcdef", Theme: "dark", NotificationsEnabled: false}
	a := newTestApp(t, st, &fakeClient{})
	s := a.State()
	if s.Screen != view.ScreenLogin {
		t.Fatalf("有凭据首屏 = %s, want %s", s.Screen, view.ScreenLogin)
	}
	if s.Theme != view.ThemeDark || s.NotificationsEnabled {
		t.Fatalf("主题/通知映射错误: theme=%s notifications=%v", s.Theme, s.NotificationsEnabled)
	}
	if s.APIID != "42" || s.APIHash != "0123…cdef" {
		t.Fatalf("凭据回显必须脱敏: api_id=%q api_hash=%q", s.APIID, s.APIHash)
	}
}

func TestSubmitCredentialsPersistsAndMasksHash(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})
	a.OnSubmitCredentials("123", "abcdef1234567890")

	got, err := st.Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if got.APIID != 123 || got.APIHash != "abcdef1234567890" {
		t.Fatalf("凭据未正确落库: %+v", got)
	}
	s := a.State()
	if s.Screen != view.ScreenLogin || s.APIHash != "abcd…7890" {
		t.Fatalf("提交后状态错误: screen=%s api_hash=%q", s.Screen, s.APIHash)
	}
	if strings.Contains(fmt.Sprint(s), "abcdef1234567890") {
		t.Fatal("明文 api_hash 泄漏到 view.State")
	}
}

func TestSendTextOptimisticThenSent(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	st.chats = []domain.Chat{{ID: 1, Title: "Alice", Type: domain.ChatPrivate}}
	called := make(chan struct{})
	release := make(chan struct{})
	c := &fakeClient{}
	c.send = func(chatID int64, text string) (domain.Message, error) {
		close(called)
		<-release
		return domain.Message{ID: 99, ChatID: chatID, Text: text, Date: time.Now().Unix(),
			Outgoing: true, Status: domain.MessageSent}, nil
	}
	a := newTestApp(t, st, c)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 1 })
	a.loadChats()

	a.OnSendText(1, "hello")
	if got := a.State().Messages; len(got) != 1 || got[0].Status != view.MessageSending {
		t.Fatalf("乐观消息未立即显示: %+v", got)
	}
	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("未调用 SendText")
	}
	close(release)
	waitFor(t, func() bool { return hasMessage(a.State().Messages, 99, view.MessageSent) })
	if hasMessage(a.State().Messages, -1, view.MessageSending) {
		t.Fatal("乐观消息未在成功后移除")
	}
	if a.State().Error != "" {
		t.Fatalf("发送不应报错: %s", a.State().Error)
	}
}

func TestUpdatePersistsAndRefreshesCurrentChat(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	c := &fakeClient{}
	a := newTestApp(t, st, c)
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 7 })
	if _, err := a.ensureClient(); err != nil {
		t.Fatalf("ensureClient: %v", err)
	}

	c.emit(domain.Message{ID: 5, ChatID: 7, Text: "hi", Date: time.Now().Unix(), Status: domain.MessageSent})
	waitFor(t, func() bool { return hasMessage(a.State().Messages, 5, view.MessageSent) })
	msgs, err := st.Messages(7, 0, 20)
	if err != nil || len(msgs) != 1 || msgs[0].ID != 5 {
		t.Fatalf("更新未落库: msgs=%+v err=%v", msgs, err)
	}
}

func TestLoadEarlierPrependsCachedMessages(t *testing.T) {
	st := newFakeStore()
	base := time.Now().Unix() - 1000
	for i := 1; i <= 40; i++ {
		st.messages[3] = append(st.messages[3], domain.Message{
			ID: int64(i), ChatID: 3, Text: fmt.Sprintf("m%d", i),
			Date: base + int64(i), Status: domain.MessageSent,
		})
	}
	a := newTestApp(t, st, &fakeClient{})
	a.setState(func(s *view.State) { s.Screen, s.SelectedChatID = view.ScreenMain, 3 })
	a.loadHistory(3)

	s := a.State()
	if len(s.Messages) != pageSize || s.Messages[0].ID != 21 {
		t.Fatalf("初始分页错误: count=%d first=%d", len(s.Messages), s.Messages[0].ID)
	}
	a.OnLoadEarlier(3)
	s = a.State()
	if len(s.Messages) != 40 || s.Messages[0].ID != 1 || s.Messages[len(s.Messages)-1].ID != 40 {
		t.Fatalf("向前翻页错误: count=%d first=%d last=%d", len(s.Messages),
			s.Messages[0].ID, s.Messages[len(s.Messages)-1].ID)
	}
	if !s.HasMoreMessages {
		t.Fatal("40 条消息后仍应提示有更早消息")
	}
}

func TestRealStoreSettingsInitialization(t *testing.T) {
	dir := filepath.Join("..", "..", "TMP")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	tmp, err := os.MkdirTemp(dir, "app-test-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	st, err := store.Open(filepath.Join(tmp, "white-sail.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	a, err := New(Deps{Store: st, DataDir: tmp, NewClient: clientFactory(&fakeClient{})})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := a.State().Screen; got != view.ScreenCredentials {
		t.Fatalf("全新数据库首屏 = %s, want %s", got, view.ScreenCredentials)
	}
	a.OnSubmitCredentials("777", "0123456789abcdef")
	settings, err := st.Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if settings.APIID != 777 || settings.APIHash != "0123456789abcdef" {
		t.Fatalf("设置未持久化: %+v", settings)
	}
	if got := a.State().Screen; got != view.ScreenLogin {
		t.Fatalf("保存凭据后首屏 = %s, want %s", got, view.ScreenLogin)
	}
}

func TestProxySettingsFromStoreToStateAndOptions(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{
		APIID: 1, APIHash: "0123456789abcdef",
		ProxyEnabled: true,
		ProxyList: []domain.ProxyEntry{{
			ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808",
			User: "proxyuser", Pass: "secretpass", Selected: true,
		}},
	}
	c := &fakeClient{}
	a := newTestApp(t, st, c)

	s := a.State()
	if !s.ProxyEnabled || len(s.Proxies) != 1 {
		t.Fatalf("初始 State 代理字段错误: %+v", s.Proxies)
	}
	if s.Proxies[0].Addr != "127.0.0.1" || s.Proxies[0].Port != "10808" || !s.Proxies[0].Selected {
		t.Fatalf("代理摘要错误: %+v", s.Proxies[0])
	}
	if strings.Contains(fmt.Sprint(s), "secretpass") {
		t.Fatal("代理密码泄漏到 view.State")
	}

	if _, err := a.ensureClient(); err != nil {
		t.Fatalf("ensureClient: %v", err)
	}
	proxy := c.options().Proxy
	if proxy.Type != "socks5" || proxy.Addr != "127.0.0.1:10808" ||
		proxy.User != "proxyuser" || proxy.Pass != "secretpass" {
		t.Fatalf("选中的代理未传给 telegram.Options: %+v", proxy)
	}
}

func TestProxySavePersistsAndMasks(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	a := newTestApp(t, st, &fakeClient{})

	a.OnProxyEnabled(true)
	a.OnSaveProxy("", "http", "127.0.0.1", "7890", "alice", "s3cr3t")
	got, err := st.Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if !got.ProxyEnabled || len(got.ProxyList) != 1 {
		t.Fatalf("代理未持久化: %+v", got)
	}
	entry := got.ProxyList[0]
	if entry.Type != "http" || entry.Addr != "127.0.0.1" || entry.Port != "7890" ||
		entry.User != "alice" || entry.Pass != "s3cr3t" || !entry.Selected {
		t.Fatalf("代理条目错误: %+v", entry)
	}
	s := a.State()
	if len(s.Proxies) != 1 || s.Proxies[0].Addr != "127.0.0.1" || s.Proxies[0].Port != "7890" {
		t.Fatalf("代理 State 未刷新: %+v", s.Proxies)
	}
	if strings.Contains(fmt.Sprint(s), "s3cr3t") {
		t.Fatal("代理密码泄漏到 view.State")
	}

	a.OnProxyEnabled(false)
	got, _ = st.Settings()
	if got.ProxyEnabled || len(got.ProxyList) != 1 {
		t.Fatalf("关闭总开关不应删除列表: %+v", got)
	}
}

// 015 AC-52：OnTestProxy 先把状态置为 testing，经代理测到目标后回填 ok/fail；
// 密码只用于拨号，不进入 State 结果字段；非法输入直接回填 fail。
func TestOnTestProxyFlow(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	a := newTestApp(t, st, &fakeClient{})

	// 指向本地普通 TCP 监听：直连可达但 TLS 握手失败，应归为 fail/handshake。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()
	oldTarget := proxyTestTarget
	proxyTestTarget = ln.Addr().String()
	defer func() { proxyTestTarget = oldTarget }()

	a.OnTestProxy("socks5", "127.0.0.1", "1", "u", "s3cr3t")
	// goroutine 异步回填，轮询等待最终状态。
	deadline := time.Now().Add(5 * time.Second)
	for {
		res := a.State().ProxyTest
		if res != nil && res.Status != view.ProxyTestRunning {
			if res.Status != view.ProxyTestFail || res.Reason == "" {
				t.Fatalf("ProxyTest 结果错误: %+v", res)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("ProxyTest 未在时限内回填: %+v", a.State().ProxyTest)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if strings.Contains(fmt.Sprint(a.State()), "s3cr3t") {
		t.Fatal("代理密码泄漏到 view.State")
	}

	// 非法输入（未知类型）同步回填 fail。
	a.OnTestProxy("bogus", "", "", "", "")
	if res := a.State().ProxyTest; res == nil || res.Status != view.ProxyTestFail {
		t.Fatalf("非法输入应回填 fail: %+v", res)
	}
}

func TestProxySaveRejectsInvalidPort(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})
	a.OnSaveProxy("", "socks5", "127.0.0.1", "", "user", "pass")
	got, err := st.Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if len(got.ProxyList) != 0 {
		t.Fatalf("无效代理不应落库: %+v", got)
	}
	if !strings.Contains(a.State().Error, "端口") {
		t.Fatalf("应提示端口错误: %q", a.State().Error)
	}
}

func TestProxySelectAndDelete(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{
		ProxyEnabled: true,
		ProxyList: []domain.ProxyEntry{
			{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", Selected: true},
			{ID: "p2", Type: "http", Addr: "proxy.example.com", Port: "8080"},
		},
	}
	a := newTestApp(t, st, &fakeClient{})
	a.OnProxySelected("p2")
	got, _ := st.Settings()
	if !got.ProxyList[1].Selected || got.ProxyList[0].Selected {
		t.Fatalf("单选切换失败: %+v", got.ProxyList)
	}
	a.OnDeleteProxy("p2")
	got, _ = st.Settings()
	if len(got.ProxyList) != 1 || !got.ProxyList[0].Selected {
		t.Fatalf("删除后应自动选中剩余条目: %+v", got.ProxyList)
	}
}

func TestLoadEarlierFetchesFromServerWhenLocalCacheShort(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	current := make([]domain.Message, pageSize)
	for i := range current {
		current[i] = domain.Message{ID: int64(i + 1), ChatID: 7, Date: int64(1000 + i), Text: "local"}
	}
	st.messages[7] = append([]domain.Message(nil), current...)

	older := make([]domain.Message, pageSize)
	for i := range older {
		older[i] = domain.Message{ID: int64(100 + i), ChatID: 7, Date: int64(900 + i), Text: "remote"}
	}
	client := &fakeClient{
		historyBefore: func(chatID int64, before int64, limit int) ([]domain.Message, error) {
			if chatID != 7 || before != 1000 || limit != pageSize {
				t.Fatalf("分页参数错误: chat=%d before=%d limit=%d", chatID, before, limit)
			}
			return older, nil
		},
	}
	app := newTestApp(t, st, client)
	app.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 7 })
	app.loadHistory(7)
	app.OnLoadEarlier(7)

	waitFor(t, func() bool { return len(app.State().Messages) >= pageSize*2 })
	if !app.State().HasMoreMessages {
		t.Fatal("服务端返回满一页后应继续保留 HasMoreMessages")
	}
}

func TestRestoreSessionSkipsLoginWhenSessionFileExists(t *testing.T) {
	dataDir := filepath.Join("..", "..", "TMP", "restore-tests", fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "telegram.session"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	client := &fakeClient{}
	app, err := New(Deps{
		Store:     st,
		DataDir:   dataDir,
		NewClient: clientFactory(client),
	})
	if err != nil {
		t.Fatal(err)
	}
	app.BindRenderer(&fakeRenderer{})
	app.RestoreSession()
	waitFor(t, func() bool { return app.State().Screen == view.ScreenMain })
	if app.State().LoginStep != view.LoginPhone {
		t.Fatalf("恢复登录态后不应停在登录步骤: %s", app.State().LoginStep)
	}
}

func TestRequestCodeStartsClientBeforeSendCode(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	client := &fakeClient{}
	app := newTestApp(t, st, client)

	app.OnRequestCode("+8613800001234")
	waitFor(t, func() bool { return app.State().LoginStep == view.LoginCode })

	client.mu.Lock()
	starts := client.starts
	client.mu.Unlock()
	if starts == 0 {
		t.Fatal("发送验证码前必须先启动 Telegram 客户端")
	}
}

func TestRequestCodeShowsAppDeliveryHint(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	client := &fakeClient{auth: &fakeAuth{delivery: telegram.CodeDeliveryApp}}
	app := newTestApp(t, st, client)

	app.OnRequestCode("+8613800001234")
	waitFor(t, func() bool { return app.State().LoginStep == view.LoginCode })

	state := app.State()
	if state.CodeDelivery != view.CodeDeliveryApp {
		t.Fatalf("渠道 = %s, want %s", state.CodeDelivery, view.CodeDeliveryApp)
	}
	if !strings.Contains(state.CodeHint, "已登录的 Telegram 客户端") {
		t.Fatalf("app 渠道文案不正确: %q", state.CodeHint)
	}
	if strings.Contains(state.CodeHint, "短信") {
		t.Fatalf("app 渠道不应出现短信字样: %q", state.CodeHint)
	}
}

func TestCodeHintCoversAllDeliveries(t *testing.T) {
	cases := map[view.CodeDelivery]string{
		view.CodeDeliveryApp:        "已登录的 Telegram 客户端",
		view.CodeDeliverySMS:        "短信",
		view.CodeDeliveryCall:       "电话语音",
		view.CodeDeliveryFlashCall:  "来电",
		view.CodeDeliveryMissedCall: "未接来电",
		view.CodeDeliveryEmail:      "登录邮箱",
		view.CodeDeliveryFragment:   "Fragment",
		view.CodeDeliveryFirebase:   "短信",
		view.CodeDeliverySMSWord:    "单词",
		view.CodeDeliverySMSPhrase:  "短语",
		view.CodeDeliveryUnknown:    "Telegram 客户端或短信",
	}
	for delivery, want := range cases {
		got := codeHint(delivery, "+86 **** 0000")
		if !strings.Contains(got, want) {
			t.Fatalf("渠道 %s 文案缺少 %q: %q", delivery, want, got)
		}
	}
}

func TestRendererReceivesStateAndClose(t *testing.T) {
	r := &fakeRenderer{}
	a, err := New(Deps{
		Store:     newFakeStore(),
		DataDir:   filepath.Join("..", "..", "TMP"),
		NewClient: clientFactory(&fakeClient{}),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	a.BindRenderer(r)
	states, closed := r.snapshot()
	if len(states) != 1 || states[0].Screen != view.ScreenCredentials {
		t.Fatalf("BindRenderer 应推送初始状态: states=%+v", states)
	}
	if closed {
		t.Fatal("Close 前 renderer 不应被关闭")
	}

	a.setState(func(s *view.State) { s.Error = "renderer-check" })
	states, _ = r.snapshot()
	if len(states) < 2 || states[len(states)-1].Error != "renderer-check" {
		t.Fatalf("状态变更未推送给 renderer: states=%+v", states)
	}

	a.Close()
	_, closed = r.snapshot()
	if !closed {
		t.Fatal("app.Close 应关闭 renderer")
	}
}

// TestLoadNewerFetchesFromServerWhenLocalCacheShort 覆盖向后分页（REQ-01）：
// 本地没有更新消息时按最新消息 ID 向 Telegram 拉取，并保留 HasMoreNewer。
func TestLoadNewerFetchesFromServerWhenLocalCacheShort(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}
	for i := 1; i <= 10; i++ {
		st.messages[7] = append(st.messages[7], domain.Message{
			ID: int64(i), ChatID: 7, Date: int64(1000 + i), Text: "local",
		})
	}

	newer := make([]domain.Message, pageSize)
	for i := range newer {
		newer[i] = domain.Message{ID: int64(100 + i), ChatID: 7, Date: int64(2000 + i), Text: "remote"}
	}
	client := &fakeClient{
		historyAfter: func(chatID int64, afterID int64, limit int) ([]domain.Message, error) {
			if chatID != 7 || afterID != 10 || limit != pageSize {
				t.Fatalf("分页参数错误: chat=%d after=%d limit=%d", chatID, afterID, limit)
			}
			return newer, nil
		},
	}
	app := newTestApp(t, st, client)
	app.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 7 })
	app.loadHistory(7)
	app.OnLoadNewer(7)

	waitFor(t, func() bool { return len(app.State().Messages) >= 10+pageSize })
	if !app.State().HasMoreNewer {
		t.Fatal("服务端返回满一页后应保留 HasMoreNewer")
	}
}
