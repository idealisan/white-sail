package ui

import (
	"log/slog"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
	"github.com/idealisan/white-sail/internal/view"
)

// 编译期确认 mygo 实现满足中立视图契约，TUI 实现也实现同一接口。
var _ view.Renderer = (*App)(nil)

// messageLoadEarlierDIPs 是消息列表顶部触发加载更早消息的距离。
const messageLoadEarlierDIPs = 120

// drafts 是视图本地的临时输入状态，不属于应用状态。把它们放在 App 而不是
// State 里，可以让上层替换 State 快照时不丢失用户正在输入的内容。
type drafts struct {
	apiID, apiHash string
	phone, code    string
	password       string
	search         string
	filter         int // ui.Segmented 需要 *int，回调时再转 ChatFilter
	message        string
	showPhone      bool // 设置页手机号是否临时显示完整值

	// 代理输入草稿：密码只在这里，绝不写入 State 或日志。
	proxyEnabled                               bool
	proxyType                                  string // socks5 | http（radio 单选）
	proxyAddr, proxyPort, proxyUser, proxyPass string
	proxyEditingKey                            string    // 避免每次 SetState 覆盖正在输入的内容
	proxyDeleteArmedAt                         time.Time // 删除按钮二次确认窗口起点（015 8.4）

	// 013 自适应布局的视图本地状态（只在渲染主线程访问）。
	mode         layoutMode // 当前布局模式（带 8 DIP 迟滞）
	lastPanel    bool       // 上一帧第四列是否打开，用于触发宽度过渡
	panelAnim    bool       // 第三列宽度过渡进行中
	stackContent bool       // 窄屏下第三列作为覆盖页显示（保留选中对象）
	stackShown   bool       // 覆盖页滑入动画已播过起始跳转
	stackClosing bool       // 覆盖页滑出动画进行中
	closeFired   bool       // 滑出完成后的收尾只触发一次
	closingKind  string     // 正在关闭的覆盖页："detail" 或 "content"
}

// App 持有一个 State 快照与事件处理器，并把 view 暴露给 mygo 窗口。
type App struct {
	state   State
	handler EventHandler
	d       drafts
	win     *mygo.Window

	chatList    ui.ListState
	contactList ui.ListState
	messageList ui.ListState

	// messageScroll 跟踪消息列表滚动位置，用于到顶自动加载更早消息。
	messageScroll ui.ScrollState
	// loadEarlierArmed / loadNewerArmed 防止同一滚动位置每帧重复触发加载。
	loadEarlierArmed bool
	loadNewerArmed   bool
	// scrolledOnce 表示消息列表已经完成过一次布局（MaxY > 0），
	// 用于区分「首帧还没布局」和「内容真的不满一屏」。
	scrolledOnce bool
	// loadedChatID 记录当前消息列表对应的会话，切换会话时复位触发表记。
	loadedChatID int64
	// prevMsgCount / prevChatID 用于检测「加载更早消息导致列表变长」，
	// 变长后主动滚到顶部，让用户看到刚加载的历史。
	prevMsgCount int
	prevChatID   int64
	// readAnchorID 是当前会话的 Telegram 服务端已读消息 ID（read_inbox_max_id），
	// 打开会话时停在这条，而不是最新一条。0 表示跟随最新。
	readAnchorID int64
	// needRestore 为真时，下一帧把列表滚到 readAnchorID。
	needRestore bool

	// 头像解码缓存：键为本地文件路径，失败后不再每帧重试。
	avatarSources map[string]ui.ImageSource
	avatarFailed  map[string]bool
	// 媒体缩略图解码缓存（028 §6）：键为本地缩略图路径；组件每帧渲染，
	// 缓存避免重复读盘 / 解码。失败后不再重试，待新路径出现再解码。
	mediaSources map[string]ui.ImageSource
	mediaFailed  map[string]bool
}

// New 创建 UI 控制器。handler 通常为上层 app 的实现，也可传 Callbacks。
func New(state State, handler EventHandler) *App {
	if handler == nil {
		handler = Callbacks{}
	}
	a := &App{state: state, handler: handler,
		avatarSources: make(map[string]ui.ImageSource),
		avatarFailed:  make(map[string]bool),
		mediaSources:  make(map[string]ui.ImageSource),
		mediaFailed:   make(map[string]bool)}
	a.syncProxyDraft(state)
	slog.Info("ui app created", "screen", state.Screen, "theme", state.Theme)
	return a
}

// mediaSource 读取并缓存本地媒体缩略图（028 §6）；与 avatarSource 同样的
// 「一次解码、失败不再重试」策略。返回 nil 时组件回退占位卡片。
func (a *App) mediaSource(path string) ui.ImageSource {
	if path == "" || a.mediaFailed[path] {
		return nil
	}
	if src, ok := a.mediaSources[path]; ok {
		return src
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.mediaFailed[path] = true
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		a.mediaFailed[path] = true
		return nil
	}
	a.mediaSources[path] = src
	return src
}

// mediaFor 把上层投影到 MessageRow 的媒体字段交给组件（028 §5/§6）。
// 路径/波形来自 view.MessageMedia（app 投影产物），播放/下载通过 handler 抛给上层，
// UI 不接触 gotd 类型。
func (a *App) mediaFor(msg MessageRow) components.MediaExtras {
	ex := components.MediaExtras{}
	if msg.Media != nil {
		ex.ThumbPath = msg.Media.ThumbPath
		ex.FilePath = msg.Media.FilePath
		ex.Waveform = msg.Media.Waveform
	}
	chatID, msgID := msg.ChatID, msg.ID
	ex.OnPlay = func() { a.handler.OnPlayMedia(chatID, msgID) }
	ex.OnDownload = func() { a.handler.OnDownloadMedia(chatID, msgID) }
	return ex
}

// View 返回 mygo 窗口 Content。view 只读取 state 与本地草稿，
// 不访问 Telegram 或数据库。
func (a *App) View() *ui.Content {
	slog.Info("ui content created", "screen", a.state.Screen)
	return ui.View(a.view)
}

// BindWindow 绑定持有此 View 的窗口，使 SetState/Update 能触发重绘。
func (a *App) BindWindow(w *mygo.Window) {
	a.win = w
	slog.Info("ui window bound", "screen", a.state.Screen, "hasWindow", w != nil)
}

// State 返回当前状态快照的拷贝。
func (a *App) State() State { return a.state }

// syncProxyDraft 在面板刚打开或切换编辑条目时填入草稿，不覆盖正在输入的内容。
func (a *App) syncProxyDraft(s State) {
	a.d.proxyEnabled = s.ProxyEnabled
	if s.ProxyEditing == nil {
		a.d.proxyEditingKey = ""
		return
	}
	editingKey := s.ProxyEditing.ID
	if s.ProxyEditing.IsNew {
		editingKey = "new"
	}
	if editingKey == a.d.proxyEditingKey {
		return
	}
	a.d.proxyEditingKey = editingKey
	a.d.proxyType = s.ProxyEditing.Type
	if a.d.proxyType != "http" {
		a.d.proxyType = "socks5"
	}
	a.d.proxyAddr = s.ProxyEditing.Addr
	a.d.proxyPort = s.ProxyEditing.Port
	a.d.proxyUser = s.ProxyEditing.User
	a.d.proxyPass = ""
}

// proxyTypeOrDefault 返回草稿中的代理类型，空时回落 socks5。
func (d *drafts) proxyTypeOrDefault() string {
	if d.proxyType == "http" {
		return "http"
	}
	return "socks5"
}

// SetState 用新快照替换当前状态并请求重绘。可从任意 goroutine 调用。
func (a *App) SetState(s State) {
	apply := func() {
		a.logTransition(a.state, s)
		a.state = s
		a.syncProxyDraft(s)
	}
	if a.win != nil {
		a.win.Update(apply)
		return
	}
	apply()
}

// Update 在主线程修改状态并请求重绘。fn 不应做阻塞 I/O。
func (a *App) Update(fn func(*State)) {
	if fn == nil {
		return
	}
	apply := func() {
		old := a.state
		fn(&a.state)
		a.logTransition(old, a.state)
		a.syncProxyDraft(a.state)
	}
	if a.win != nil {
		a.win.Update(apply)
		return
	}
	apply()
}

// Close 在窗口关闭时由上层调用，仅用于记录生命周期。
func (a *App) Close() {
	slog.Info("ui window closed", "screen", a.state.Screen)
}

func (a *App) logTransition(old, now State) {
	if old.Screen != now.Screen || old.LoginStep != now.LoginStep {
		logState(string(old.Screen)+"/"+string(old.LoginStep),
			string(now.Screen)+"/"+string(now.LoginStep))
	}
	if old.Theme != now.Theme {
		logState(string(old.Theme), string(now.Theme), "field", "theme")
	}
	if old.Connection != now.Connection {
		logState(string(old.Connection), string(now.Connection), "field", "connection")
	}
	if old.SelectedChatID != now.SelectedChatID {
		logDebug("selected chat changed", "chat_id", now.SelectedChatID)
	}
	if old.SelectedContactID != now.SelectedContactID {
		logDebug("selected contact changed", "chat_id", now.SelectedContactID)
	}
	if old.SettingsSection != now.SettingsSection {
		logDebug("settings section changed", "section", now.SettingsSection)
	}
	if old.ChatInfoPanel != now.ChatInfoPanel {
		logDebug("chat info panel changed", "open", now.ChatInfoPanel)
	}
}

func (a *App) view(c *ui.Context) {
	// 跟随系统浅色 / 深色外观；不再由应用强制切换主题。
	t := c.Theme()
	if a.state.ProxyPanel {
		a.proxyPanel(c)
		return
	}
	ui.Column(c).Fill().Grow(1).Background(t.Background).Children(func() {
		switch a.state.Screen {
		case ScreenCredentials:
			a.credentials(c)
		case ScreenLogin:
			a.login(c)
		case ScreenSettings:
			a.main(c)
		case ScreenMain:
			a.main(c)
		default:
			a.main(c)
		}
	})
	slog.Debug("ui frame built", "screen", a.state.Screen, "step", a.state.LoginStep,
		"chats", len(a.state.Chats), "messages", len(a.state.Messages))
}
