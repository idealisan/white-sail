// Package tui 用 Bubble Tea 实现 White Sail 的终端视图。
//
// 本包只依赖中立的 view 契约：用户操作通过 view.EventHandler 回抛给 app，
// 状态快照由 view.Renderer.SetState 从任意 goroutine 投递到 Bubble Tea
// 事件循环，绝不直接访问 Telegram、SQLite 或 mygo（AC-14、AC-16）。
package tui

import (
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/idealisan/white-sail/internal/view"
)

// 编译期确认 TUI 实现满足中立视图契约。
var _ view.Renderer = (*Model)(nil)
var _ tea.Model = (*Model)(nil)

const (
	defaultWidth  = 100
	defaultHeight = 30
	stateBufSize  = 128
)

var proxyTypes = []string{"socks5", "http"}

// stateMsg 是从外部 goroutine 投递到事件循环的状态更新。
type stateMsg struct{ state view.State }

type focusArea int

const (
	focusNav focusArea = iota
	focusChats
	focusMessages
	focusSettings
)

// Model 是 Bubble Tea 的根模型。除 SetState/Close/BindProgram 外，
// 所有字段只在 Bubble Tea 事件循环里读写；跨 goroutine 的入口仅触碰
// mu 保护的字段与 channel，避免数据竞争。
type Model struct {
	handler view.EventHandler

	// 跨 goroutine 部分：program 由入口在创建 Program 后注入。
	mu      sync.Mutex
	program *tea.Program
	latest  view.State
	stateCh chan view.State
	done    chan struct{}
	start   sync.Once
	quit    sync.Once
	closed  atomic.Bool

	// 事件循环部分。
	state  view.State
	width  int
	height int

	navIndex     int
	focus        focusArea
	chatCursor   int
	draftChatID  int64 // 输入框当前回填的是哪个会话的草稿
	filter       view.ChatFilter
	credField    int
	searchActive bool
	localError   string

	apiID    textinput.Model
	apiHash  textinput.Model
	phone    textinput.Model
	code     textinput.Model
	password textinput.Model
	search   textinput.Model
	message  textinput.Model

	proxyAddr textinput.Model
	proxyPort textinput.Model
	proxyUser textinput.Model
	proxyPass textinput.Model
	proxyType int

	proxyEdit    bool
	proxyCursor  int
	proxyEditID  string
	proxyLastKey string // 避免状态刷新覆盖正在编辑的条目
	proxyErr     string // 编辑表单的原位校验错误（015）

	// state.APIHash 是脱敏值，只作为占位提示，绝不当作草稿值回填。
	hashHint string

	messages viewport.Model
}

// New 用初始状态快照与上层事件处理器创建模型。
func New(state view.State, handler view.EventHandler) *Model {
	if handler == nil {
		handler = view.Callbacks{}
	}
	m := &Model{
		handler:   handler,
		latest:    state,
		state:     state,
		stateCh:   make(chan view.State, stateBufSize),
		done:      make(chan struct{}),
		width:     defaultWidth,
		height:    defaultHeight,
		apiID:     newInput("api_id: ", "请输入 api_id"),
		apiHash:   newInput("api_hash: ", "请输入 api_hash"),
		phone:     newInput("手机号: ", "+86 138 0000 0000"),
		code:      newInput("验证码: ", "请输入验证码"),
		password:  newInput("密码: ", "两步验证密码"),
		search:    newInput("搜索: ", "输入关键词过滤会话"),
		message:   newInput("消息: ", "输入文本，回车发送"),
		proxyAddr: newInput("地址: ", "127.0.0.1"),
		proxyPort: newInput("端口: ", "10808"),
		proxyUser: newInput("用户: ", "代理用户名（可选）"),
		proxyPass: newInput("密码: ", "代理密码（可选）"),
		hashHint:  state.APIHash,
		messages:  viewport.New(defaultWidth, defaultHeight),
	}
	m.apiHash.EchoMode = textinput.EchoPassword
	m.password.EchoMode = textinput.EchoPassword
	m.proxyPass.EchoMode = textinput.EchoPassword
	m.apiID.SetValue(state.APIID)
	m.proxyType = 0
	m.syncViewport()
	m.rebuildMessages()

	slog.Info("tui model created", "action", "tui.New", "screen", state.Screen,
		"login_step", state.LoginStep)
	return m
}

func newInput(prompt, placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = prompt
	in.Placeholder = placeholder
	in.CharLimit = 256
	in.Width = 32
	return in
}

// BindProgram 在 tea.NewProgram 之后注入 Program，并启动状态转发协程。
// 必须在 Run 之前调用；这样 SetState 在 Run 之前也能安全缓存状态。
func (m *Model) BindProgram(p *tea.Program) {
	m.mu.Lock()
	m.program = p
	m.mu.Unlock()
	m.start.Do(func() {
		go func() {
			for {
				select {
				case s := <-m.stateCh:
					// Send 在程序未启动时阻塞，所以必须在独立协程中调用；
					// 程序退出后 Send 为 no-op（bubbletea 语义）。
					if p != nil {
						p.Send(stateMsg{state: s})
					}
				case <-m.done:
					return
				}
			}
		}()
	})
}

// SetState 实现 view.Renderer：任意 goroutine 可调用，把快照投递到事件循环。
func (m *Model) SetState(s view.State) {
	m.mu.Lock()
	m.latest = s
	m.mu.Unlock()
	select {
	case m.stateCh <- s:
	default:
		// 状态快照允许合并：缓冲区满时丢弃最旧的一个，保留最新快照。
		select {
		case <-m.stateCh:
		default:
		}
		select {
		case m.stateCh <- s:
		default:
		}
	}
	slog.Debug("tui state queued", "action", "tui.SetState", "screen", s.Screen,
		"step", s.LoginStep, "chats", len(s.Chats), "messages", len(s.Messages))
}

// Close 实现 view.Renderer：请求 Bubble Tea 程序退出，幂等。
func (m *Model) Close() {
	m.quit.Do(func() {
		m.closed.Store(true)
		close(m.done)
		m.mu.Lock()
		p := m.program
		m.mu.Unlock()
		if p != nil {
			p.Quit()
		}
		slog.Info("tui renderer closed", "action", "tui.Close")
	})
}

// Init 在事件循环启动时把焦点放到当前界面的第一个输入框。
func (m *Model) Init() tea.Cmd {
	m.blurAll()
	return m.focusActive()
}

func (m *Model) blurAll() {
	for _, in := range m.allInputs() {
		in.Blur()
	}
}

func (m *Model) allInputs() []*textinput.Model {
	return []*textinput.Model{
		&m.apiID, &m.apiHash, &m.phone, &m.code, &m.password,
		&m.search, &m.message, &m.proxyAddr, &m.proxyPort, &m.proxyUser, &m.proxyPass,
	}
}

func (m *Model) activeInput() *textinput.Model {
	if m.state.ProxyPanel {
		if !m.proxyEdit {
			return nil
		}
		switch m.proxyCursor {
		case 1:
			return &m.proxyAddr
		case 2:
			return &m.proxyPort
		case 3:
			return &m.proxyUser
		case 4:
			return &m.proxyPass
		}
		return nil
	}
	switch m.state.Screen {
	case view.ScreenCredentials:
		if m.credField == 0 {
			return &m.apiID
		}
		return &m.apiHash
	case view.ScreenLogin:
		switch m.state.LoginStep {
		case view.LoginCode:
			return &m.code
		case view.LoginTwoFactor:
			return &m.password
		default:
			return &m.phone
		}
	case view.ScreenMain:
		if m.focus == focusMessages {
			return &m.message
		}
		if m.focus == focusChats && m.searchActive {
			return &m.search
		}
	case view.ScreenSettings:
		return nil
	}
	return nil
}

func (m *Model) focusActive() tea.Cmd {
	m.blurAll()
	in := m.activeInput()
	if in == nil {
		return nil
	}
	return in.Focus()
}

// Update 是 Bubble Tea 事件循环入口。
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case stateMsg:
		cmd := m.applyState(msg.state)
		return m, cmd
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.syncViewport()
		m.rebuildMessages()
		return m, nil
	case tea.KeyMsg:
		return m, m.handleKey(msg)
	}
	// 非按键消息（光标闪烁等）转发给所有输入框与视口。
	var cmds []tea.Cmd
	for _, in := range m.allInputs() {
		_, cmd := in.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	_, cmd := m.messages.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) applyState(s view.State) tea.Cmd {
	old := m.state
	m.state = s
	m.logTransition(old, s)
	if old.Screen != s.Screen {
		// 导航高亮跟随屏幕（011/014）
		switch s.Screen {
		case view.ScreenMain:
			m.navIndex = 0
		case view.ScreenContacts:
			m.navIndex = 1
		case view.ScreenSettings:
			m.navIndex = 2
		}
	}
	m.chatCursor = clamp(m.chatCursor, 0, max(0, len(s.Chats)-1))
	m.syncViewport()
	m.rebuildMessages()
	editKey := ""
	if s.ProxyEditing != nil {
		editKey = s.ProxyEditing.ID
		if s.ProxyEditing.IsNew {
			editKey = "new"
		}
	}
	if editKey != m.proxyLastKey {
		m.proxyLastKey = editKey
		m.proxyCursor = 0
		m.proxyEditID = ""
		m.proxyErr = ""
		if s.ProxyEditing != nil {
			m.proxyType = proxyTypeIndex(s.ProxyEditing.Type)
			m.proxyEditID = s.ProxyEditing.ID
			m.proxyAddr.SetValue(s.ProxyEditing.Addr)
			m.proxyPort.SetValue(s.ProxyEditing.Port)
			m.proxyUser.SetValue(s.ProxyEditing.User)
			m.proxyPass.SetValue("")
		}
	}
	// 会话切换时回填目标会话草稿（docs/026 §3）；同一会话的状态刷新不覆盖输入。
	if s.SelectedChatID != m.draftChatID {
		m.draftChatID = s.SelectedChatID
		m.message.SetValue(s.DraftText)
	}
	// 编辑态以状态快照为准，草稿只在编辑条目变化时刷新。
	m.proxyEdit = s.ProxyEditing != nil
	if !m.proxyEdit {
		m.proxyCursor = clamp(m.proxyCursor, 0, max(0, len(s.Proxies)-1))
	}

	if old.Screen != s.Screen || old.LoginStep != s.LoginStep || old.ProxyPanel != s.ProxyPanel {
		m.localError = ""
		return m.focusActive()
	}
	return nil
}

func (m *Model) logTransition(old, now view.State) {
	logger := slog.Default()
	if old.Screen != now.Screen || old.LoginStep != now.LoginStep {
		logger.Info("tui screen changed", "action", "tui.state",
			"from", string(old.Screen)+"/"+string(old.LoginStep),
			"to", string(now.Screen)+"/"+string(now.LoginStep))
	}
	if old.Connection != now.Connection {
		logger.Info("tui connection changed", "action", "tui.state",
			"from", string(old.Connection), "to", string(now.Connection))
	}
	if old.SelectedChatID != now.SelectedChatID {
		logger.Debug("tui selected chat changed", "action", "tui.state", "chat_id", now.SelectedChatID)
	}
	if old.Error != now.Error && now.Error != "" {
		logger.Warn("tui error state", "action", "tui.state", "error", now.Error)
	}
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		slog.Info("tui quit requested", "action", "tui.key")
		return tea.Quit
	}
	if m.closed.Load() {
		return nil
	}
	if m.state.ProxyPanel {
		return m.handleProxyKey(msg)
	}
	switch m.state.Screen {
	case view.ScreenCredentials:
		return m.handleCredentialsKey(msg)
	case view.ScreenLogin:
		return m.handleLoginKey(msg)
	case view.ScreenSettings:
		return m.handleSettingsKey(msg)
	case view.ScreenMain, view.ScreenContacts:
		return m.handleMainKey(msg)
	default:
		return m.handleMainKey(msg)
	}
}

func (m *Model) handleCredentialsKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "tab", "shift+tab", "up", "down":
		if m.credField == 0 {
			m.credField = 1
		} else {
			m.credField = 0
		}
		return m.focusActive()
	case "enter":
		apiID := m.apiID.Value()
		apiHash := m.apiHash.Value()
		if apiID == "" || apiHash == "" {
			m.localError = "请填写 api_id 与 api_hash"
			return nil
		}
		m.localError = ""
		slog.Info("tui credentials submitted", "action", "tui.credentials", "api_id_set", true)
		m.handler.OnSubmitCredentials(apiID, apiHash)
		return nil
	case "g", "G":
		slog.Info("tui proxy panel opened", "action", "tui.proxy")
		m.handler.OnProxyOpen()
		m.proxyCursor = 0
		return m.focusActive()
	case "esc":
		slog.Info("tui credentials cancelled", "action", "tui.credentials")
		m.handler.OnCancelCredentials()
		return nil
	}
	return m.updateActiveKey(msg)
}

func (m *Model) handleLoginKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "g", "G":
		slog.Info("tui proxy panel opened", "action", "tui.proxy")
		m.handler.OnProxyOpen()
		m.proxyCursor = 0
		return m.focusActive()
	case "esc":
		slog.Info("tui login back", "action", "tui.login", "step", m.state.LoginStep)
		m.handler.OnLoginBack()
		return nil
	case "enter":
		switch m.state.LoginStep {
		case view.LoginCode:
			code := m.code.Value()
			if code == "" {
				m.localError = "请输入验证码"
				return nil
			}
			m.localError = ""
			slog.Info("tui code submitted", "action", "tui.login")
			m.handler.OnVerifyCode(code)
		case view.LoginTwoFactor:
			pass := m.password.Value()
			if pass == "" {
				m.localError = "请输入两步验证密码"
				return nil
			}
			m.localError = ""
			slog.Info("tui password submitted", "action", "tui.login")
			m.handler.OnSubmitPassword(pass)
		default:
			phone := m.phone.Value()
			if phone == "" {
				m.localError = "请输入手机号"
				return nil
			}
			m.localError = ""
			slog.Info("tui phone submitted", "action", "tui.login")
			m.handler.OnRequestCode(phone)
		}
		return nil
	}
	return m.updateActiveKey(msg)
}

func (m *Model) handleMainKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if key == "tab" {
		m.searchActive = false
		switch m.focus {
		case focusNav:
			m.focus = focusChats
		case focusChats:
			m.focus = focusMessages
		default:
			m.focus = focusNav
		}
		return m.focusActive()
	}
	switch m.focus {
	case focusNav:
		switch key {
		case "up", "k":
			m.navIndex = clamp(m.navIndex-1, 0, 2)
		case "down", "j":
			m.navIndex = clamp(m.navIndex+1, 0, 2)
		case "enter":
			switch m.navIndex {
			case 0:
				slog.Info("tui navigate main", "action", "tui.nav")
				m.handler.OnNavigate(view.ScreenMain)
			case 1:
				slog.Info("tui navigate contacts", "action", "tui.nav")
				m.handler.OnNavigate(view.ScreenContacts)
			default:
				slog.Info("tui navigate settings", "action", "tui.nav")
				m.handler.OnNavigate(view.ScreenSettings)
			}
		}
		return nil

	case focusChats:
		if m.searchActive {
			switch key {
			case "esc", "enter":
				m.searchActive = false
				return m.focusActive()
			}
			cmd := m.updateActiveKey(msg)
			slog.Debug("tui search changed", "action", "tui.search")
			m.handler.OnSearch(m.search.Value())
			return cmd
		}
		listLen := len(m.state.Chats)
		if m.state.Screen == view.ScreenContacts {
			listLen = len(m.state.Contacts)
		}
		switch key {
		case "/":
			m.searchActive = true
			return m.focusActive()
		case "up", "k":
			m.chatCursor = clamp(m.chatCursor-1, 0, max(0, listLen-1))
		case "down", "j":
			m.chatCursor = clamp(m.chatCursor+1, 0, max(0, listLen-1))
		case "enter":
			if m.state.Screen == view.ScreenContacts {
				if m.chatCursor < len(m.state.Contacts) {
					c := m.state.Contacts[m.chatCursor]
					slog.Info("tui contact selected", "action", "tui.contact", "contact_id", c.ID)
					m.handler.OnSelectContact(c.ID)
				}
			} else if m.chatCursor < len(m.state.Chats) {
				chat := m.state.Chats[m.chatCursor]
				slog.Info("tui chat selected", "action", "tui.chat", "chat_id", chat.ID)
				// 切换会话前保存当前会话草稿，切换后回填目标草稿（docs/026 §3）。
				if from := m.state.SelectedChatID; from != 0 && from != chat.ID {
					m.handler.OnDraftChanged(from, m.message.Value())
				}
				m.handler.OnSelectChat(chat.ID)
				m.message.SetValue(m.state.DraftText)
			}
		case "1":
			m.filter = view.FilterAll
			m.handler.OnFilter(view.FilterAll)
		case "2":
			m.filter = view.FilterUnread
			m.handler.OnFilter(view.FilterUnread)
		case "3":
			m.filter = view.FilterGroups
			m.handler.OnFilter(view.FilterGroups)
		}
		return nil

	default: // focusMessages
		switch key {
		case "esc":
			if m.state.ChatInfoPanel {
				slog.Info("tui chat info closed", "action", "tui.chatinfo", "chat_id", m.state.SelectedChatID)
				m.handler.OnCloseChatInfo()
				return nil
			}
			m.focus = focusNav
			return m.focusActive()
		case "i", "I":
			slog.Info("tui chat info opened", "action", "tui.chatinfo", "chat_id", m.state.SelectedChatID)
			m.handler.OnOpenChatInfo()
			return nil
		case "up", "down", "pgup", "pgdown":
			_, cmd := m.messages.Update(msg)
			return cmd
		case "ctrl+p":
			slog.Info("tui load earlier", "action", "tui.message", "chat_id", m.state.SelectedChatID)
			m.handler.OnLoadEarlier(m.state.SelectedChatID)
			return nil
		case "ctrl+r":
			if id, ok := lastFailedID(m.state.Messages); ok {
				slog.Info("tui message retry", "action", "tui.message", "chat_id", m.state.SelectedChatID)
				m.handler.OnRetrySend(m.state.SelectedChatID, id)
			}
			return nil
		case "ctrl+d":
			if id, ok := lastFailedID(m.state.Messages); ok {
				slog.Info("tui message discard", "action", "tui.message", "chat_id", m.state.SelectedChatID)
				m.handler.OnDiscardSend(m.state.SelectedChatID, id)
			}
			return nil
		case "enter":
			text := m.message.Value()
			if text == "" {
				return nil
			}
			slog.Info("tui text sent", "action", "tui.message", "chat_id", m.state.SelectedChatID,
				"length", len([]rune(text)))
			m.handler.OnSendText(m.state.SelectedChatID, text)
			m.message.SetValue("")
			m.handler.OnDraftChanged(m.state.SelectedChatID, "")
			return nil
		}
		return m.updateActiveKey(msg)
	}
}

func (m *Model) handleSettingsKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case "up", "k":
		slog.Info("tui settings section", "action", "tui.settings", "section", prevSection(m.state.SettingsSection))
		m.handler.OnSettingsSection(prevSection(m.state.SettingsSection))
		return nil
	case "down", "j":
		slog.Info("tui settings section", "action", "tui.settings", "section", nextSection(m.state.SettingsSection))
		m.handler.OnSettingsSection(nextSection(m.state.SettingsSection))
		return nil
	case "esc":
		slog.Info("tui leave settings", "action", "tui.settings")
		m.handler.OnNavigate(view.ScreenMain)
		return nil
	case "g", "G", "a", "A":
		slog.Info("tui proxy panel opened", "action", "tui.proxy")
		m.handler.OnProxyOpen()
		m.proxyCursor = 0
		return m.focusActive()
	case "left", "right", "h", "l":
		m.handler.OnProxyEnabled(!m.state.ProxyEnabled)
		return nil
	case "t", "T":
		theme := view.ThemeLight
		if m.state.Theme == view.ThemeLight {
			theme = view.ThemeDark
		}
		slog.Info("tui theme changed", "action", "tui.settings", "theme", theme)
		m.handler.OnThemeChanged(theme)
		return nil
	case "n", "N":
		slog.Info("tui notifications toggled", "action", "tui.settings",
			"enabled", !m.state.NotificationsEnabled)
		m.handler.OnNotificationsChanged(!m.state.NotificationsEnabled)
		return nil
	case "c", "C":
		slog.Info("tui edit credentials", "action", "tui.settings")
		m.handler.OnEditCredentials()
		return nil
	case "x", "X":
		slog.Info("tui logout", "action", "tui.settings")
		m.handler.OnLogout()
		return nil
	}
	return nil
}

// handleProxyKey 处理代理面板的列表 / 编辑两种模式。
func (m *Model) handleProxyKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	if key == "esc" {
		if m.proxyEdit {
			slog.Info("tui proxy edit cancelled", "action", "tui.proxy")
			m.leaveProxyEdit()
			m.handler.OnProxyCancelEdit()
			return m.focusActive()
		}
		slog.Info("tui proxy panel closed", "action", "tui.proxy")
		m.leaveProxyEdit()
		m.handler.OnProxyClose()
		return m.focusActive()
	}
	if !m.proxyEdit {
		switch key {
		case "up", "k":
			m.proxyCursor = clamp(m.proxyCursor-1, 0, max(0, len(m.state.Proxies)-1))
		case "down", "j":
			m.proxyCursor = clamp(m.proxyCursor+1, 0, max(0, len(m.state.Proxies)-1))
		case "left", "right", "h", "l":
			m.handler.OnProxyEnabled(!m.state.ProxyEnabled)
		case "a", "A", "enter":
			if key == "enter" && len(m.state.Proxies) > 0 {
				row := m.state.Proxies[m.proxyCursor]
				m.proxyEditID = row.ID
				m.handler.OnProxySelected(row.ID)
				m.handler.OnEditProxy(row.ID)
			} else {
				m.proxyEditID = ""
				m.handler.OnAddProxy()
			}
			m.proxyEdit = true
			m.proxyCursor = 0
			return m.focusActive()
		}
		return nil
	}
	switch key {
	case "tab", "down":
		m.proxyCursor = (m.proxyCursor + 1) % 5
		return m.focusActive()
	case "shift+tab", "up":
		m.proxyCursor = (m.proxyCursor + 4) % 5
		return m.focusActive()
	case "left", "right":
		// 只在类型行切换类型；输入框内保留方向键给 textinput 移动光标。
		if m.proxyCursor == 0 {
			delta := -1
			if key == "right" {
				delta = 1
			}
			m.proxyType = clamp(m.proxyType+delta, 0, len(proxyTypes)-1)
			return nil
		}
	case "d", "D":
		// 输入框内 d 是普通字符，只有类型行聚焦时才是删除快捷键。
		if m.proxyCursor == 0 && m.proxyEditID != "" {
			m.handler.OnDeleteProxy(m.proxyEditID)
			m.leaveProxyEdit()
			return m.focusActive()
		}
	case "t", "T":
		// 只在类型行聚焦时触发测试，避免吞掉输入框里的 t（015 AC-52）。
		if m.proxyCursor == 0 {
			slog.Info("tui proxy test", "action", "tui.proxy", "proxy_type", proxyTypes[m.proxyType])
			m.handler.OnTestProxy(proxyTypes[m.proxyType], m.proxyAddr.Value(),
				m.proxyPort.Value(), m.proxyUser.Value(), m.proxyPass.Value())
			return nil
		}
	case "enter":
		m.saveProxy()
		return m.focusActive()
	}
	return m.updateActiveKey(msg)
}

// leaveProxyEdit 退出编辑态并丢弃本地密码草稿。
func (m *Model) leaveProxyEdit() {
	m.proxyEdit = false
	m.proxyEditID = ""
	m.proxyPass.SetValue("")
}

// saveProxy 先做原位校验（015），再把编辑草稿经回调交给 app；
// 密码只走回调不入 State、不写日志。
func (m *Model) saveProxy() {
	addr, port := m.proxyAddr.Value(), m.proxyPort.Value()
	m.proxyErr = ""
	switch {
	case addr == "":
		m.proxyErr = "地址不能为空"
	case port == "":
		m.proxyErr = "端口不能为空"
	default:
		if _, err := strconv.Atoi(port); err != nil {
			m.proxyErr = "端口必须是数字"
		}
	}
	if m.proxyErr != "" {
		return
	}
	slog.Info("tui proxy saved", "action", "tui.proxy", "proxy_type", proxyTypes[m.proxyType])
	m.handler.OnSaveProxy(m.proxyEditID, proxyTypes[m.proxyType], addr,
		port, m.proxyUser.Value(), m.proxyPass.Value())
	m.leaveProxyEdit()
}

func (m *Model) updateActiveKey(msg tea.KeyMsg) tea.Cmd {
	in := m.activeInput()
	if in == nil {
		return nil
	}
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	return cmd
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func proxyTypeIndex(t string) int {
	for i, v := range proxyTypes {
		if v == t {
			return i
		}
	}
	return 0
}

// lastFailedID 返回最后一条发送失败消息的 ID（TUI 的重试 / 丢弃针对它）。
func lastFailedID(msgs []view.MessageRow) (int64, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Status == view.MessageFailed {
			return msgs[i].ID, true
		}
	}
	return 0, false
}
