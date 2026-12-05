// Package app 把 config / store / telegram / view 串成应用控制器。
//
// app.App 实现 view.EventHandler：视图只抛用户意图，app 负责读写仓储、
// 调用 Telegram 客户端，并把领域状态转换成 view.State 快照推给 view.Renderer。
// 本包不依赖任何 GUI / TUI 框架（AC-14）。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

const (
	defaultVersion = "v0.2.0"
	pageSize       = 20
)

// ClientFactory 让测试可以注入假的 Telegram 客户端，不依赖真实网络。
type ClientFactory func(telegram.Options) (telegram.Client, error)

// Deps 是创建 App 所需的外部依赖。
type Deps struct {
	Store     store.Store
	Cache     cache.Store
	DataDir   string
	NewClient ClientFactory
	Version   string
}

// pendingMsg 是本地乐观消息：tg.Message 原始结构 + 本地发送状态。
// sending / failed 是 Telegram 没有的本地概念，不写进 tg.Message。
type pendingMsg struct {
	msg    *tg.Message
	status view.MessageStatus
	// localID 是主库 outbox 的行 ID（0 表示没有落库）：失败后可跨重启恢复与重试。
	localID int64
}

// App 持有可变状态与所有客户端引用；对视图暴露事件处理器，
// 并通过中立的 view.Renderer 推送状态，不持有任何具体视图实现。
type App struct {
	mu       sync.RWMutex
	state    view.State
	renderer view.Renderer

	st        store.Store
	cache     cache.Store
	dataDir   string
	newClient ClientFactory
	settings  domain.Settings

	ctx    context.Context
	cancel context.CancelFunc

	clientMu sync.Mutex
	client   telegram.Client

	phone    string // 仅内存，绝不写日志
	codeHash string // 仅内存，绝不写日志

	allChats     []store.ChatRecord
	lastMessages map[int64]*tg.Message
	history      map[int64][]*tg.Message
	hasMore      map[int64]bool
	hasMoreNewer map[int64]bool
	avatars      map[int64]string   // 会话 / 用户 ID -> 本地头像文件路径
	thumbs       *thumbController   // 消息缩略图调度（docs/026 §6）
	users        map[int64]*tg.User // 用户缓存，用于群聊发送者名称解析
	pending      map[int64][]pendingMsg
	// pinnedAtRead 标记当前锁在服务端已读位置的会话：实时新消息只写缓存、
	// 不改变消息区（避免被新消息拉走）；用户主动往下翻或自己发消息时解除。
	pinnedAtRead map[int64]bool
	// viewAtEnd 记录界面是否正锚定在该会话最新一条（贴底且下方无更多）。
	// 参照 tdesktop 的 loadedAtBottom：只有为 true 时实时新消息才追加进窗口。
	viewAtEnd map[int64]bool
	search    string
	filter    view.ChatFilter

	localID   atomic.Int64
	closeOnce sync.Once
	closed    bool
}

// New 读取设置并决定首屏（此时还没有网络活动，也不创建任何视图）。
// 视图由入口创建后通过 BindRenderer 注入，避免 app 依赖具体 GUI / TUI。
func New(deps Deps) (*App, error) {
	start := time.Now()
	if deps.Store == nil {
		return nil, errors.New("app: store 不能为空")
	}
	if deps.Cache == nil {
		return nil, errors.New("app: cache 不能为空")
	}
	if strings.TrimSpace(deps.DataDir) == "" {
		return nil, errors.New("app: 数据目录不能为空")
	}
	settings, err := deps.Store.Settings()
	if err != nil {
		slog.Error("app initialize read settings failed", "action", "app.New", "err", err)
		return nil, fmt.Errorf("app: 读取设置: %w", err)
	}
	factory := deps.NewClient
	if factory == nil {
		factory = telegram.New
	}
	version := deps.Version
	if version == "" {
		version = defaultVersion
	}
	ctx, cancel := context.WithCancel(context.Background())

	a := &App{
		st:           deps.Store,
		cache:        deps.Cache,
		dataDir:      deps.DataDir,
		newClient:    factory,
		settings:     settings,
		ctx:          ctx,
		cancel:       cancel,
		lastMessages: make(map[int64]*tg.Message),
		history:      make(map[int64][]*tg.Message),
		hasMore:      make(map[int64]bool),
		hasMoreNewer: make(map[int64]bool),
		avatars:      make(map[int64]string),
		users:        make(map[int64]*tg.User),
		pending:      make(map[int64][]pendingMsg),
		pinnedAtRead: make(map[int64]bool),
		viewAtEnd:    make(map[int64]bool),
	}
	sessionPath := filepath.Join(deps.DataDir, "telegram.session")
	_, sessionErr := os.Stat(sessionPath)
	hasSession := sessionErr == nil
	a.thumbs = newThumbController(deps.Cache, a.ensureClient, func(chatID int64) {
		a.refreshMessages(chatID)
	}, a.checkCacheAfterWrite)
	a.state = initialState(settings, version, hasSession)
	a.startCacheMaintenance()
	a.restoreOutbox()
	slog.Info("app initialized", "action", "app.New", "screen", a.state.Screen,
		"duration_ms", time.Since(start).Milliseconds())
	proxyAttrs := append([]any{"action", "app.New", "resolver", proxyResolverLabel(settings)},
		proxyLogAttrs(settings)...)
	slog.Info("proxy settings loaded", proxyAttrs...)
	return a, nil
}

func initialState(settings domain.Settings, version string, hasSession bool) view.State {
	s := view.State{
		Screen:               view.ScreenCredentials,
		Theme:                view.ThemeLight,
		Connection:           view.ConnectionOffline,
		LoginStep:            view.LoginPhone,
		CodeDelivery:         view.CodeDeliveryUnknown,
		SettingsSection:      view.SettingsAccount,
		NotificationsEnabled: settings.NotificationsEnabled,
		Version:              version,
		CacheLimitBytes:      settings.CacheLimit(),
		APIID:                strconv.FormatInt(settings.APIID, 10),
		APIHash:              maskSecret(settings.APIHash),
		ProxyEnabled:         settings.ProxyEnabled,
		Proxies:              proxyRows(settings),
	}
	if settings.Theme == string(view.ThemeDark) {
		s.Theme = view.ThemeDark
	}
	if settings.APIID > 0 && settings.APIHash != "" {
		if hasSession {
			// 有本地 session 时首帧就是主界面，避免闪现手机号页。
			s.Screen = view.ScreenMain
			s.Connection = view.ConnectionConnecting
			s.Busy = true
		} else {
			s.Screen = view.ScreenLogin
		}
	}
	return s
}

// BindRenderer 注入视图实现（GUI 或 TUI），并把当前状态推给它。
func (a *App) BindRenderer(r view.Renderer) {
	if r == nil {
		slog.Warn("nil renderer ignored", "action", "app.BindRenderer")
		return
	}
	a.mu.Lock()
	a.renderer = r
	snapshot := a.state
	a.mu.Unlock()
	r.SetState(snapshot)
	slog.Info("app renderer bound", "action", "app.BindRenderer", "screen", snapshot.Screen)
}

// State 返回当前状态快照的拷贝。
func (a *App) State() view.State {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state
}

// setState 在锁内改状态，锁外推给视图，避免回调重入造成死锁。
func (a *App) setState(fn func(*view.State)) {
	if fn == nil {
		return
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	fn(&a.state)
	snapshot := a.state
	renderer := a.renderer
	a.mu.Unlock()
	if renderer != nil {
		renderer.SetState(snapshot)
	}
}

// runAsync 把可能阻塞的 I/O 放到后台，并在结束时复位 Busy。
func (a *App) runAsync(action string, fn func()) {
	a.setState(func(s *view.State) { s.Busy = true })
	go func() {
		start := time.Now()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("app async panic", "action", action, "panic_type", fmt.Sprintf("%T", r))
				a.setState(func(s *view.State) {
					s.Busy = false
					s.Error = "操作异常，请重试"
				})
				return
			}
			a.setState(func(s *view.State) { s.Busy = false })
			slog.Info("app async finished", "action", action,
				"duration_ms", time.Since(start).Milliseconds())
		}()
		fn()
	}()
}

func (a *App) setError(msg string) {
	a.setState(func(s *view.State) { s.Error = msg })
}

func (a *App) fail(action string, err error, friendly string) {
	slog.Error("app operation failed", "action", action, "err", err)
	a.setError(friendly)
}

// ensureClient 惰性创建 Telegram 客户端：没有凭据时不会创建，也不会触碰 session 文件。
func (a *App) ensureClient() (telegram.Client, error) {
	start := time.Now()
	a.clientMu.Lock()
	defer a.clientMu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	a.mu.RLock()
	settings := a.settings
	a.mu.RUnlock()
	if settings.APIID <= 0 || settings.APIHash == "" {
		err := errors.New("尚未配置 Telegram 凭据")
		slog.Error("app ensure_client failed", "action", "app.ensureClient", "err", err)
		return nil, err
	}
	// 显式代理 > 环境变量 > 直连，由 telegram 包按 Proxy.Type 选择 resolver。
	proxy := telegram.ProxyOptions{Type: "none"}
	if entry, ok := selectedProxy(settings); ok {
		proxy = telegram.ProxyOptions{
			Type: entry.Type,
			Addr: net.JoinHostPort(entry.Addr, entry.Port),
			User: entry.User,
			Pass: entry.Pass,
		}
	}
	opts := telegram.Options{
		AppID:   int(settings.APIID),
		AppHash: settings.APIHash,
		DataDir: a.dataDir,
		Proxy:   proxy,
	}
	attrs := append([]any{"action", "app.ensureClient", "resolver", proxyResolverLabel(settings)},
		proxyLogAttrs(settings)...)
	slog.Info("proxy config forwarded to telegram client", attrs...)
	c, err := a.newClient(opts)
	if err != nil {
		slog.Error("app create client failed", "action", "app.ensureClient", "err", err,
			"duration_ms", time.Since(start).Milliseconds())
		return nil, err
	}
	c.OnUpdate(a.handleUpdate)
	a.client = c
	slog.Info("app client created", "action", "app.ensureClient",
		"duration_ms", time.Since(start).Milliseconds())
	return c, nil
}

func (a *App) closeClient() error {
	a.clientMu.Lock()
	c := a.client
	a.client = nil
	a.clientMu.Unlock()
	if c == nil {
		return nil
	}
	start := time.Now()
	if err := c.Close(); err != nil {
		slog.Error("app close client failed", "action", "app.closeClient", "err", err)
		return err
	}
	slog.Info("app client closed", "action", "app.closeClient",
		"duration_ms", time.Since(start).Milliseconds())
	return nil
}

// Close 幂等：窗口关闭与 Run 返回可能各调用一次。
func (a *App) Close() {
	a.closeOnce.Do(func() {
		start := time.Now()
		a.mu.Lock()
		a.closed = true
		a.mu.Unlock()
		a.cancel()
		if err := a.closeClient(); err != nil {
			slog.Warn("app close client reported error", "action", "app.Close", "err", err)
		}
		if err := a.st.Close(); err != nil {
			slog.Error("app close store failed", "action", "app.Close", "err", err)
		}
		if a.cache != nil {
			if err := a.cache.Close(); err != nil {
				slog.Error("app close cache failed", "action", "app.Close", "err", err)
			}
		}
		a.mu.RLock()
		renderer := a.renderer
		a.mu.RUnlock()
		if renderer != nil {
			renderer.Close()
		}
		slog.Info("app closed", "action", "app.Close", "duration_ms", time.Since(start).Milliseconds())
	})
}
