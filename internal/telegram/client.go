// Package telegram 封装 gotd/td，向应用层提供 Telegram 客户端接口。
// telegram / domain / app 层使用 tg 原始类型，ui / view 层不泄漏 gotd/td 类型。
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
	td "github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
)

// ErrPasswordRequired 表示账号启用了两步验证，需要继续调用 AuthFlow.Password（AC-01）。
// 它是 gotd/td 的 auth.ErrPasswordAuthNeeded 的语义化别名，调用方无需依赖 gotd/td。
var ErrPasswordRequired = auth.ErrPasswordAuthNeeded

// AuthFlow 是手机号 → 验证码 → 两步验证的登录流程（AC-01）。
type AuthFlow interface {
	SendCode(ctx context.Context, phone string) (SentCodeInfo, error)
	SignIn(ctx context.Context, phone, codeHash, code string) error
	Password(ctx context.Context, password string) error
}

// DialogEntry 是会话列表中的一条：原始 Dialog、对应实体和最后一条消息。
// 私聊时 User 有值、Chat 为 nil；群 / 频道时 Chat 有值、User 为 nil。
type DialogEntry struct {
	Dialog *tg.Dialog
	User   *tg.User
	Chat   tg.ChatClass
	Last   *tg.Message
}

// Client 是对应用暴露的 Telegram 客户端；返回 tg 原始类型，由 app / domain 解释。
type Client interface {
	Auth() AuthFlow
	Start(ctx context.Context) error
	Dialogs(ctx context.Context) ([]DialogEntry, error)
	// Self 返回当前登录账号的公开资料（昵称、用户名、手机号）。
	Self(ctx context.Context) (*tg.User, error)
	// Avatar 下载指定会话 / 用户的头像原始字节；没有头像时返回空切片。
	// chatID 可以是私聊用户 ID、群组 ID 或频道 ID。
	Avatar(ctx context.Context, chatID int64) ([]byte, error)
	// Users 批量读取用户资料（昵称 / 用户名 / 头像），用于群聊成员展示。
	Users(ctx context.Context, ids []int64) ([]*tg.User, error)
	// Peers 分页拉取群成员或频道订阅者；query 非空时按成员搜索。
	Peers(ctx context.Context, chatID int64, offset, limit int, query string) (PeersPage, error)
	History(ctx context.Context, chatID int64, limit int) ([]*tg.Message, error)
	HistoryBefore(ctx context.Context, chatID int64, before int64, limit int) ([]*tg.Message, error)
	HistoryAfter(ctx context.Context, chatID int64, afterID int64, limit int) ([]*tg.Message, error)
	// HistoryAround 以 offsetID 为中心上下各取约 limit/2 条（offsetID 通常是第一条未读），
	// 参照 Telegram Desktop 打开会话定位到未读的实现。
	HistoryAround(ctx context.Context, chatID int64, offsetID int64, limit int) ([]*tg.Message, error)
	SendText(ctx context.Context, chatID int64, text string) (*tg.Message, error)
	OnUpdate(func(chatID int64, m *tg.Message))

	// 账号级设置（AC: 设置项真实接入网络层）。
	SetPrivacy(ctx context.Context, key PrivacyKey, level PrivacyLevel) error
	GetPrivacy(ctx context.Context, key PrivacyKey) (PrivacyLevel, error)
	ListSessions(ctx context.Context) ([]SessionInfo, error)
	ResetSession(ctx context.Context, hash int64) error
	ResetOtherSessions(ctx context.Context) (int, error)
	PasswordState(ctx context.Context) (PasswordState, error)
	SetCloudPassword(ctx context.Context, newPassword, oldPassword, hint string) error
	DisableCloudPassword(ctx context.Context, oldPassword string) error
	ContentSettings(ctx context.Context) (ContentSettings, error)
	SetSensitiveContent(ctx context.Context, enabled bool) error
	GlobalNotifications(ctx context.Context) (GlobalNotifications, error)
	SetGlobalNotifications(ctx context.Context, n GlobalNotifications) error
	ConfirmedPhone(ctx context.Context) (string, error)

	Close() error
}

// Options 由外部传入凭据与数据目录；本包不内置任何 Telegram 凭据（AC-11）。
type Options struct {
	// AppID 来自 domain.Settings.APIID。
	AppID int
	// AppHash 来自 domain.Settings.APIHash。
	AppHash string
	// DataDir 用于存放 gotd/td 的文件 session。
	DataDir string
	// Proxy 代理配置（AC-19~AC-22）。零值表示按环境变量或直连处理。
	Proxy ProxyOptions
}

// New 创建客户端。会话文件写到 DataDir/telegram.session。
func New(opts Options) (Client, error) {
	if opts.AppID <= 0 {
		return nil, fmt.Errorf("telegram: api_id 必须由外部提供且大于 0（AC-11）")
	}
	if opts.AppHash == "" {
		return nil, fmt.Errorf("telegram: api_hash 必须由外部提供（AC-11）")
	}
	if opts.DataDir == "" {
		return nil, fmt.Errorf("telegram: 数据目录不能为空")
	}

	sessionPath := filepath.Join(opts.DataDir, "telegram.session")
	slog.Info("telegram session file", "path", sessionPath)

	dialer, err := buildProxyDialer(opts.Proxy)
	if err != nil {
		slog.Error("telegram proxy setup failed", "err", err)
		return nil, fmt.Errorf("配置代理: %w", err)
	}
	slog.Info("telegram resolver selected", "mode", dialer.mode,
		"proxy_addr", sanitizeAddr(dialer.addr), "reason", dialer.reason)

	updates := newUpdateHandler()
	raw := td.NewClient(opts.AppID, opts.AppHash, td.Options{
		Resolver: dcs.Plain(dcs.PlainOptions{Dial: dialer.Dial}),
		SessionStorage: &loggingSessionStorage{
			Storage: &session.FileStorage{Path: sessionPath},
			path:    sessionPath,
		},
		UpdateHandler: updates,
		OnConnectionState: func(state td.ConnectionState) {
			slog.Info("telegram connection state", "state", state.String())
		},
		OnConnDead: func(e td.ConnDeadEvent) {
			slog.Warn("telegram connection dead", "dc", e.DC, "kind", e.Kind, "err", e.Err)
		},
	})

	c := &client{
		raw:         raw,
		auth:        &authFlow{api: raw.Auth()},
		updates:     updates,
		sessionPath: sessionPath,
		peers:       make(map[int64]tg.InputPeerClass),
		photos:      make(map[int64]int64),
	}
	updates.bind(c)
	return c, nil
}

type client struct {
	raw         *td.Client
	auth        *authFlow
	updates     *updateHandler
	sessionPath string

	mu      sync.RWMutex
	peers   map[int64]tg.InputPeerClass
	photos  map[int64]int64 // 会话 / 用户 ID -> 头像 photo ID
	started bool
}

func (c *client) Auth() AuthFlow { return c.auth }

// Start 建立连接并立即返回；客户端在后台保持 reconnect，直到 Close 或生命周期结束。
func (c *client) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return nil
	}
	c.started = true
	c.mu.Unlock()

	started := time.Now()
	slog.Info("telegram client starting", "session_path", c.sessionPath)
	if err := c.raw.Start(ctx); err != nil {
		c.mu.Lock()
		c.started = false
		c.mu.Unlock()
		slog.Error("telegram client start failed", "err", err, "elapsed_ms", time.Since(started).Milliseconds())
		return fmt.Errorf("启动 Telegram 客户端: %w", err)
	}
	slog.Info("telegram client started", "elapsed_ms", time.Since(started).Milliseconds())
	go func() {
		<-c.raw.Done()
		slog.Info("telegram client stopped")
	}()
	return nil
}

func (c *client) OnUpdate(cb func(chatID int64, m *tg.Message)) { c.updates.SetCallback(cb) }

func (c *client) Close() error {
	slog.Info("telegram client closing")
	if err := c.raw.Close(); err != nil {
		slog.Error("telegram client close failed", "err", err)
		return fmt.Errorf("关闭 Telegram 客户端: %w", err)
	}
	slog.Info("telegram client closed")
	return nil
}

// loggingSessionStorage 包装 gotd/td 的文件 session，记录读写位置与字节数。
// 会话密钥本身不写入日志。
type loggingSessionStorage struct {
	session.Storage
	path string
}

func (s *loggingSessionStorage) LoadSession(ctx context.Context) ([]byte, error) {
	data, err := s.Storage.LoadSession(ctx)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			slog.Info("telegram session file not found, will create on login", "path", s.path)
		} else {
			slog.Error("telegram session load failed", "path", s.path, "err", err)
		}
		return nil, err
	}
	slog.Info("telegram session loaded", "path", s.path, "bytes", len(data))
	return data, nil
}

func (s *loggingSessionStorage) StoreSession(ctx context.Context, data []byte) error {
	if err := s.Storage.StoreSession(ctx, data); err != nil {
		slog.Error("telegram session store failed", "path", s.path, "err", err, "bytes", len(data))
		return err
	}
	slog.Info("telegram session stored", "path", s.path, "bytes", len(data))
	return nil
}

// maskPhone 只保留国家码与前 3 位、后 4 位中的后 4 位，避免日志泄漏完整号码。
func maskPhone(phone string) string {
	s := strings.TrimSpace(phone)
	if len(s) < 8 {
		return "***"
	}
	return s[:3] + " **** " + s[len(s)-4:]
}

// peer 返回已缓存的 InputPeer。会话列表与 Updates 流会填充该缓存。
// 私聊 / 频道的 access hash 必须来自服务端，不能凭 chatID 臆造。
func (c *client) peer(chatID int64) (tg.InputPeerClass, error) {
	c.mu.RLock()
	p, ok := c.peers[chatID]
	c.mu.RUnlock()
	if ok && p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("telegram: 会话 %d 的 peer 未知，请先调用 Dialogs", chatID)
}
