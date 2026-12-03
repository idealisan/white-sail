// Package app 把 config / store / telegram / ui 串成应用控制器。
//
// app.App 实现 ui.EventHandler：UI 只抛用户意图，app 负责读写仓储、
// 调用 Telegram 客户端，并把领域状态转换成 ui.State 快照推给视图。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/ui"
)

const (
	defaultVersion = "v0.1.0"
	pageSize       = 20
)

// ClientFactory 让测试可以注入假的 Telegram 客户端，不依赖真实网络。
type ClientFactory func(telegram.Options) (telegram.Client, error)

// Deps 是创建 App 所需的外部依赖。
type Deps struct {
	Store     store.Store
	DataDir   string
	NewClient ClientFactory
	Version   string
}

// App 持有可变状态与所有客户端引用；对 ui 暴露事件处理器。
type App struct {
	mu    sync.RWMutex
	state ui.State
	view  *ui.App

	st        store.Store
	dataDir   string
	newClient ClientFactory
	settings  domain.Settings

	ctx    context.Context
	cancel context.CancelFunc

	clientMu sync.Mutex
	client   telegram.Client

	phone    string // 仅内存，绝不写日志
	codeHash string // 仅内存，绝不写日志

	allChats     []domain.Chat
	lastMessages map[int64]domain.Message
	history      map[int64][]domain.Message
	hasMore      map[int64]bool
	pending      map[int64][]domain.Message
	search       string
	filter       ui.ChatFilter

	localID   atomic.Int64
	closeOnce sync.Once
	closed    bool
}

// New 读取设置并决定首屏，然后创建 UI 控制器（此时还没有网络活动）。
func New(deps Deps) (*App, error) {
	start := time.Now()
	if deps.Store == nil {
		return nil, errors.New("app: store 不能为空")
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
		dataDir:      deps.DataDir,
		newClient:    factory,
		settings:     settings,
		ctx:          ctx,
		cancel:       cancel,
		lastMessages: make(map[int64]domain.Message),
		history:      make(map[int64][]domain.Message),
		hasMore:      make(map[int64]bool),
		pending:      make(map[int64][]domain.Message),
	}
	a.state = initialState(settings, version)
	a.view = ui.New(a.state, a)
	slog.Info("app initialized", "action", "app.New", "screen", a.state.Screen,
		"duration_ms", time.Since(start).Milliseconds())
	proxyAttrs := append([]any{"action", "app.New", "resolver", proxyResolverLabel(settings)},
		proxyLogAttrs(settings)...)
	slog.Info("proxy settings loaded", proxyAttrs...)
	return a, nil
}

func initialState(settings domain.Settings, version string) ui.State {
	s := ui.State{
		Screen:               ui.ScreenCredentials,
		Theme:                ui.ThemeLight,
		Connection:           ui.ConnectionOffline,
		LoginStep:            ui.LoginPhone,
		NotificationsEnabled: settings.NotificationsEnabled,
		Version:              version,
		APIID:                strconv.FormatInt(settings.APIID, 10),
		APIHash:              maskSecret(settings.APIHash),
		ProxyType:            settings.ProxyType,
		ProxyAddr:            settings.ProxyAddr,
		// 代理用户名也是敏感信息，只把脱敏值放进 UI 快照；密码绝不进入 State。
		ProxyUser: maskSecret(settings.ProxyUser),
	}
	if settings.Theme == string(ui.ThemeDark) {
		s.Theme = ui.ThemeDark
	}
	if settings.APIID > 0 && settings.APIHash != "" {
		s.Screen = ui.ScreenLogin
	}
	return s
}

// View 返回交给 mygo 窗口的 Content。
func (a *App) View() *mui.Content { return a.view.View() }

// BindWindow 绑定窗口，使 SetState 能跨 goroutine 触发重绘。
func (a *App) BindWindow(w *mygo.Window) { a.view.BindWindow(w) }

// UI 返回 UI 控制器，便于测试直接读取状态。
func (a *App) UI() *ui.App { return a.view }

// State 返回当前状态快照的拷贝。
func (a *App) State() ui.State {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state
}

// setState 在锁内改状态，锁外推给视图，避免回调重入造成死锁。
func (a *App) setState(fn func(*ui.State)) {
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
	a.mu.Unlock()
	a.view.SetState(snapshot)
}

// runAsync 把可能阻塞的 I/O 放到后台，并在结束时复位 Busy。
func (a *App) runAsync(action string, fn func()) {
	a.setState(func(s *ui.State) { s.Busy = true })
	go func() {
		start := time.Now()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("app async panic", "action", action, "panic_type", fmt.Sprintf("%T", r))
				a.setState(func(s *ui.State) {
					s.Busy = false
					s.Error = "操作异常，请重试"
				})
				return
			}
			a.setState(func(s *ui.State) { s.Busy = false })
			slog.Info("app async finished", "action", action,
				"duration_ms", time.Since(start).Milliseconds())
		}()
		fn()
	}()
}

func (a *App) setError(msg string) {
	a.setState(func(s *ui.State) { s.Error = msg })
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
	opts := telegram.Options{
		AppID:   int(settings.APIID),
		AppHash: settings.APIHash,
		DataDir: a.dataDir,
		Proxy: telegram.ProxyOptions{
			Type: settings.ProxyType,
			Addr: settings.ProxyAddr,
			User: settings.ProxyUser,
			Pass: settings.ProxyPass,
		},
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
		a.view.Close()
		slog.Info("app closed", "action", "app.Close", "duration_ms", time.Since(start).Milliseconds())
	})
}
