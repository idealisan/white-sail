package tui

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idealisan/white-sail/internal/view"
)

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func special(t tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: t} }

func send(m *Model, keys ...tea.KeyMsg) {
	for _, k := range keys {
		m.Update(k)
	}
}

func TestCredentialsSubmit(t *testing.T) {
	var gotID, gotHash string
	h := view.Callbacks{
		OnSubmitCredentialsFn: func(id, hash string) { gotID, gotHash = id, hash },
	}
	m := New(view.State{Screen: view.ScreenCredentials}, h)
	m.focusActive()

	send(m, runes("123456"), special(tea.KeyTab), runes("deadbeef"))
	send(m, special(tea.KeyEnter))

	if gotID != "123456" || gotHash != "deadbeef" {
		t.Fatalf("凭据回调参数错误: id=%q hash=%q", gotID, gotHash)
	}
}

func TestCredentialsValidation(t *testing.T) {
	called := false
	h := view.Callbacks{OnSubmitCredentialsFn: func(string, string) { called = true }}
	m := New(view.State{Screen: view.ScreenCredentials}, h)
	m.focusActive()
	send(m, special(tea.KeyEnter))
	if called {
		t.Fatal("空凭据不应触发提交回调")
	}
	if m.localError == "" {
		t.Fatal("空凭据应设置本地错误提示")
	}
}

func TestLoginThreeSteps(t *testing.T) {
	var phone, code, password string
	h := view.Callbacks{
		OnRequestCodeFn:    func(v string) { phone = v },
		OnVerifyCodeFn:     func(v string) { code = v },
		OnSubmitPasswordFn: func(v string) { password = v },
	}
	m := New(view.State{Screen: view.ScreenLogin, LoginStep: view.LoginPhone}, h)
	m.focusActive()

	send(m, runes("+8613800000000"), special(tea.KeyEnter))
	if phone != "+8613800000000" {
		t.Fatalf("手机号回调错误: %q", phone)
	}

	m.Update(stateMsg{state: view.State{Screen: view.ScreenLogin, LoginStep: view.LoginCode}})
	send(m, runes("12345"), special(tea.KeyEnter))
	if code != "12345" {
		t.Fatalf("验证码回调错误: %q", code)
	}

	m.Update(stateMsg{state: view.State{Screen: view.ScreenLogin, LoginStep: view.LoginTwoFactor}})
	send(m, runes("2fa-secret"), special(tea.KeyEnter))
	if password != "2fa-secret" {
		t.Fatalf("密码回调错误: %q", password)
	}
}

func TestMainSelectSendFilterSearch(t *testing.T) {
	var selected int64
	var sentChat int64
	var sentText string
	var gotQuery string
	var gotFilter view.ChatFilter
	h := view.Callbacks{
		OnSelectChatFn: func(id int64) { selected = id },
		OnSendTextFn:   func(id int64, text string) { sentChat, sentText = id, text },
		OnSearchFn:     func(q string) { gotQuery = q },
		OnFilterFn:     func(f view.ChatFilter) { gotFilter = f },
	}
	state := view.State{
		Screen: view.ScreenMain,
		Chats: []view.ChatRow{
			{ID: 11, Title: "甲"},
			{ID: 22, Title: "乙"},
		},
	}
	m := New(state, h)

	m.focus = focusChats
	send(m, special(tea.KeyDown), special(tea.KeyEnter))
	if selected != 22 {
		t.Fatalf("会话选择回调错误: %d", selected)
	}

	send(m, runes("2"))
	if gotFilter != view.FilterUnread {
		t.Fatalf("过滤回调错误: %v", gotFilter)
	}

	send(m, runes("/"))
	if !m.searchActive {
		t.Fatal("/ 应进入搜索输入")
	}
	send(m, runes("关键词"))
	if gotQuery != "关键词" {
		t.Fatalf("搜索回调错误: %q", gotQuery)
	}

	m.focus = focusMessages
	m.focusActive()
	send(m, runes("你好"), special(tea.KeyEnter))
	if sentChat != 0 || sentText != "你好" {
		t.Fatalf("发送回调错误: chat=%d text=%q", sentChat, sentText)
	}
	if m.message.Value() != "" {
		t.Fatal("发送后应清空输入框")
	}
}

// pushState 模拟 app 把新快照投递到 TUI 事件循环。
func pushState(m *Model, mutate func(*view.State)) {
	next := m.state
	mutate(&next)
	m.Update(stateMsg{state: next})
}

func TestProxyOpenFromFirstScreens(t *testing.T) {
	opened := 0
	h := view.Callbacks{OnProxyOpenFn: func() { opened++ }}
	m := New(view.State{Screen: view.ScreenCredentials}, h)

	send(m, runes("G"))
	if opened != 1 {
		t.Fatalf("首屏 G 应打开代理面板，回调次数=%d", opened)
	}
	pushState(m, func(state *view.State) { state.ProxyPanel = true })
	if !strings.Contains(m.View(), "网络代理") {
		t.Fatal("G 后应渲染独立代理面板")
	}

	m.Update(stateMsg{state: view.State{Screen: view.ScreenLogin, LoginStep: view.LoginPhone}})
	send(m, runes("g"))
	if opened != 2 {
		t.Fatalf("登录页 G 应打开代理面板，回调次数=%d", opened)
	}

	m.Update(stateMsg{state: view.State{Screen: view.ScreenSettings}})
	send(m, runes("G"))
	if opened != 3 {
		t.Fatalf("设置页 G 应打开代理面板，回调次数=%d", opened)
	}
}

func TestProxyPanelSelectAndEdit(t *testing.T) {
	var events []string
	h := view.Callbacks{
		OnProxySelectedFn: func(id string) { events = append(events, "selected:"+id) },
		OnEditProxyFn:     func(id string) { events = append(events, "edit:"+id) },
	}
	rows := []view.ProxyRow{
		{ID: "p1", Addr: "127.0.0.1", Port: "1080", Selected: true},
		{ID: "p2", Addr: "10.0.0.1", Port: "8080"},
	}
	state := view.State{Screen: view.ScreenSettings, ProxyPanel: true, Proxies: rows}
	m := New(state, h)
	m.Update(stateMsg{state: state})
	m.focusActive()

	list := m.View()
	for _, part := range []string{"(x) 127.0.0.1:1080", "( ) 10.0.0.1:8080"} {
		if !strings.Contains(list, part) {
			t.Fatalf("代理列表缺少单选摘要 %q", part)
		}
	}

	send(m, special(tea.KeyDown), special(tea.KeyEnter))
	if got := strings.Join(events, ","); got != "selected:p2,edit:p2" {
		t.Fatalf("单项选择/编辑回调错误: %q", got)
	}

	pushState(m, func(state *view.State) {
		state.ProxyEditing = &view.ProxyEdit{ID: "p2", Type: "http", Addr: "10.0.0.1", Port: "8080", User: "alice"}
	})
	if !m.proxyEdit || m.proxyEditID != "p2" || m.proxyType != 1 {
		t.Fatalf("编辑态不同步: edit=%v id=%q type=%d", m.proxyEdit, m.proxyEditID, m.proxyType)
	}
	if m.proxyAddr.Value() != "10.0.0.1" || m.proxyPort.Value() != "8080" || m.proxyUser.Value() != "alice" {
		t.Fatal("编辑表单未载入草稿")
	}
	if m.proxyPass.Value() != "" {
		t.Fatal("编辑已有代理不应回填密码")
	}
	if !strings.Contains(m.View(), "http") {
		t.Fatal("编辑表单应展示当前代理类型")
	}
}

func TestProxyEditSaveKeepsPasswordOutOfStateAndLogs(t *testing.T) {
	type savedProxy struct{ id, proxyType, addr, port, user, pass string }
	var saved savedProxy
	h := view.Callbacks{
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) {
			saved = savedProxy{id: id, proxyType: proxyType, addr: addr, port: port, user: user, pass: pass}
		},
	}
	state := view.State{
		Screen:       view.ScreenCredentials,
		ProxyPanel:   true,
		ProxyEditing: &view.ProxyEdit{Type: "socks5", IsNew: true},
	}
	m := New(state, h)
	m.Update(stateMsg{state: state})
	m.focusActive()

	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	send(m, special(tea.KeyRight)) // socks5 -> http
	send(m, special(tea.KeyTab), runes("10.0.0.9"))
	send(m, special(tea.KeyTab), runes("3128"))
	send(m, special(tea.KeyTab), runes("dave-jk")) // 含 d/j/k：输入框内不应被快捷键吞掉
	send(m, special(tea.KeyTab), runes("super-secret-pass"))
	send(m, special(tea.KeyEnter))

	want := savedProxy{id: "", proxyType: "http", addr: "10.0.0.9", port: "3128", user: "dave-jk", pass: "super-secret-pass"}
	if saved != want {
		t.Fatalf("保存回调错误: got=%+v want=%+v", saved, want)
	}
	if strings.Contains(fmt.Sprintf("%+v", m.state), "super-secret-pass") {
		t.Fatal("代理密码不应进入 view.State")
	}
	if strings.Contains(buf.String(), "super-secret-pass") {
		t.Fatal("代理密码不应写入日志")
	}
	if m.proxyPass.EchoMode != 1 { // textinput.EchoPassword
		t.Fatal("代理密码输入应使用掩码")
	}
	if m.proxyPass.Value() != "" {
		t.Fatal("保存后应清空本地密码草稿")
	}
}

func TestProxyEditCancelAndDelete(t *testing.T) {
	closed := 0
	cancelled := 0
	saved := false
	var deleted string
	h := view.Callbacks{
		OnProxyCloseFn:      func() { closed++ },
		OnProxyCancelEditFn: func() { cancelled++ },
		OnSaveProxyFn:       func(string, string, string, string, string, string) { saved = true },
		OnDeleteProxyFn:     func(id string) { deleted = id },
	}
	state := view.State{
		Screen:       view.ScreenSettings,
		ProxyPanel:   true,
		ProxyEditing: &view.ProxyEdit{ID: "p1", Type: "socks5", Addr: "1.2.3.4", Port: "1080"},
	}
	m := New(state, h)
	m.Update(stateMsg{state: state})
	m.focusActive()

	send(m, special(tea.KeyTab), special(tea.KeyTab), special(tea.KeyTab), special(tea.KeyTab), runes("draft-pass"))
	send(m, special(tea.KeyEsc))
	if cancelled != 1 || closed != 0 || saved {
		t.Fatalf("Esc 应取消编辑并返回列表而非关闭面板或保存: cancel=%d close=%d save=%v",
			cancelled, closed, saved)
	}
	if m.proxyEdit || m.proxyEditID != "" || m.proxyPass.Value() != "" {
		t.Fatal("取消后应退出编辑态并丢弃密码草稿")
	}

	// 重新进入编辑后，类型行聚焦时 D 删除当前条目。
	m.Update(stateMsg{state: view.State{Screen: view.ScreenSettings, ProxyPanel: true}})
	m.Update(stateMsg{state: state})
	send(m, runes("d"))
	if deleted != "p1" {
		t.Fatalf("删除回调错误: id=%q", deleted)
	}
}

func TestSettingsEmbedsProxySummary(t *testing.T) {
	state := view.State{
		Screen:       view.ScreenSettings,
		ProxyEnabled: true,
		Proxies: []view.ProxyRow{
			{ID: "p1", Addr: "127.0.0.1", Port: "1080", Selected: true},
			{ID: "p2", Addr: "10.0.0.1", Port: "8080"},
		},
	}
	m := New(state, view.Callbacks{})
	m.Update(stateMsg{state: state})
	out := m.View()
	for _, part := range []string{"网络代理: on", "(x) 127.0.0.1:1080", "( ) 10.0.0.1:8080"} {
		if !strings.Contains(out, part) {
			t.Fatalf("设置页缺少内嵌代理摘要 %q", part)
		}
	}
}

func TestSettingsProxySwitch(t *testing.T) {
	var enabledCalls []bool
	h := view.Callbacks{OnProxyEnabledFn: func(enabled bool) { enabledCalls = append(enabledCalls, enabled) }}
	state := view.State{Screen: view.ScreenSettings, ProxyEnabled: false}
	m := New(state, h)
	m.Update(stateMsg{state: state})

	send(m, special(tea.KeyRight))
	pushState(m, func(state *view.State) { state.ProxyEnabled = true })
	send(m, special(tea.KeyLeft))
	if len(enabledCalls) != 2 || !enabledCalls[0] || enabledCalls[1] {
		t.Fatalf("设置页总开关回调错误: %v", enabledCalls)
	}
}

func TestSetStateQueuedWithoutMutatingModelDirectly(t *testing.T) {
	m := New(view.State{Screen: view.ScreenCredentials, Theme: view.ThemeLight}, view.Callbacks{})
	m.SetState(view.State{Screen: view.ScreenMain, Theme: view.ThemeDark})
	if m.state.Screen != view.ScreenCredentials {
		t.Fatal("SetState 不应在事件循环之外直接修改模型")
	}
	select {
	case s := <-m.stateCh:
		m.Update(stateMsg{state: s})
	default:
		t.Fatal("SetState 应把快照投递到 channel")
	}
	if m.state.Screen != view.ScreenMain || m.state.Theme != view.ThemeDark {
		t.Fatal("投递的状态未被事件循环应用")
	}
}

func TestViewRendersAllScreens(t *testing.T) {
	state := view.State{
		Screen:         view.ScreenMain,
		Connection:     view.ConnectionOnline,
		Chats:          []view.ChatRow{{ID: 1, Title: "会话", Initial: "会", LastMessage: "你好", TimeLabel: "12:00"}},
		Messages:       []view.MessageRow{{ID: 1, Text: "收到", SenderName: "对方"}},
		SelectedChatID: 1,
	}
	m := New(state, view.Callbacks{})
	for _, screen := range []view.Screen{view.ScreenCredentials, view.ScreenLogin, view.ScreenMain, view.ScreenSettings} {
		m.state.Screen = screen
		if out := m.View(); out == "" {
			t.Fatalf("screen %s 渲染为空", screen)
		}
	}
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// TestChatListRowLayout 对齐 010：静音斜铃图标（非「静音」文字）、置顶标记、群标、
// 未读胶囊宽度自适应（1.2K）、右列未读在上/时间在下。
func TestChatListRowLayout(t *testing.T) {
	state := view.State{
		Screen: view.ScreenMain,
		Chats: []view.ChatRow{
			{ID: 1, Title: "林晓", Initial: "林", UnreadCount: 3, Pinned: true, TimeLabel: "09:42", LastMessage: "在吗"},
			{ID: 2, Title: "赵雨桐", Initial: "赵", Muted: true, UnreadCount: 1200, TimeLabel: "昨天", LastMessage: "好的"},
			{ID: 3, Title: "设计组", Initial: "设", IsGroup: true, TimeLabel: "09:18", LastMessage: "新图标稿"},
		},
		SelectedChatID: 1,
	}
	m := New(state, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	out := stripANSI(m.View())
	if strings.Contains(out, "[静音]") || strings.Contains(out, "静音]") {
		t.Fatal("静音会话不应出现「静音」文字（010：用斜铃图标）")
	}
	for _, want := range []string{"⊘", "▲", "群", "1.2K"} {
		if !strings.Contains(out, want) {
			t.Fatalf("会话列表缺少 %q", want)
		}
	}
	if strings.Contains(out, "1200") {
		t.Fatal("未读数 1200 应显示为紧凑格式 1.2K（胶囊宽度自适应）")
	}
	// 右列：未读在上、时间在下（010）
	lines := strings.Split(out, "\n")
	foundMuted := false
	for i, l := range lines {
		if strings.Contains(l, "⊘") {
			foundMuted = true
			if !strings.Contains(l, "1.2K") {
				t.Fatalf("未读胶囊应与标题同行（右列上方），行: %q", l)
			}
			if i+1 >= len(lines) || !strings.Contains(lines[i+1], "昨天") {
				t.Fatalf("时间应在未读下一行（右列下方），下一行: %q", lines[i+1])
			}
		}
	}
	if !foundMuted {
		t.Fatal("未找到静音会话行")
	}
}

// TestMessageBubbleLayout 对齐 016/017：时间在气泡外底部对齐（incoming 右 / outgoing 左）、
// 勾在气泡内（✓✓/✓/…/!）、尾部在头像侧中线、日期标签居中。
func TestMessageBubbleLayout(t *testing.T) {
	state := view.State{
		Screen: view.ScreenMain, SelectedChatID: 1,
		Chats: []view.ChatRow{{ID: 1, Title: "林晓", Initial: "林"}},
		Messages: []view.MessageRow{
			{ID: 1, SenderName: "林晓", Text: "在吗？", TimeLabel: "12:20", DateLabel: "今天"},
			{ID: 2, SenderName: "我", Text: "在的", TimeLabel: "12:23", Outgoing: true, Status: view.MessageRead},
			{ID: 3, SenderName: "我", Text: "忙完了", TimeLabel: "12:24", Outgoing: true, Status: view.MessageSent},
			{ID: 4, SenderName: "我", Text: "发不出", TimeLabel: "12:25", Outgoing: true, Status: view.MessageFailed},
			{ID: 5, SenderName: "我", Text: "发送中", TimeLabel: "12:26", Outgoing: true, Status: view.MessageSending},
		},
	}
	m := New(state, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.rebuildMessages()
	content := stripANSI(m.messages.View())
	lines := strings.Split(content, "\n")

	if !strings.Contains(content, "── 今天 ──") {
		t.Fatal("应有居中日期标签")
	}
	for _, want := range []string{"◖", "◗", "✓✓", "✓", "!", "…"} {
		if !strings.Contains(content, want) {
			t.Fatalf("气泡内容缺少 %q", want)
		}
	}
	// 时间必须在气泡外：含勾的行不允许出现对应时间
	for _, l := range lines {
		if strings.Contains(l, "✓✓") && strings.Contains(l, "12:23") {
			t.Fatalf("outgoing 时间应在气泡外，行: %q", l)
		}
	}
	// outgoing：时间在气泡左侧、底部对齐（底行以时间开头）
	foundOutTime := false
	for _, l := range lines {
		if strings.Contains(l, "╰") && strings.Contains(l, "12:23") &&
			strings.HasPrefix(strings.TrimLeft(l, " "), "12:23") {
			foundOutTime = true
		}
	}
	if !foundOutTime {
		t.Fatal("outgoing 时间应在气泡左侧底部对齐")
	}
	// incoming：时间在气泡右侧、底部对齐（底行以时间结尾）
	foundInTime := false
	for _, l := range lines {
		if strings.Contains(l, "╯") && strings.Contains(l, "12:20") &&
			strings.HasSuffix(strings.TrimRight(l, " "), "12:20") {
			foundInTime = true
		}
	}
	if !foundInTime {
		t.Fatal("incoming 时间应在气泡右侧底部对齐")
	}
}

// TestInputBracketCursor 输入框渲染为 [内容|光标]，静态输出也能看清（用户要求）。
func TestInputBracketCursor(t *testing.T) {
	m := New(view.State{Screen: view.ScreenLogin, LoginStep: view.LoginPhone}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Init()
	out := stripANSI(m.View())
	if !strings.Contains(out, "[|]") {
		t.Fatalf("空输入且聚焦应显示 [|]，实际输出含: %q", out)
	}
	send(m, runes("861"))
	if out = stripANSI(m.View()); !strings.Contains(out, "[861|]") {
		t.Fatalf("输入后应显示 [861|]: %q", out)
	}
	send(m, special(tea.KeyLeft))
	if out = stripANSI(m.View()); !strings.Contains(out, "[86|1]") {
		t.Fatalf("光标左移后应显示 [86|1]: %q", out)
	}
}

// TestPasswordInputMasked 密码框只显示圆点；api_hash 字段本身不脱敏（用户确认）。
func TestPasswordInputMasked(t *testing.T) {
	m := New(view.State{Screen: view.ScreenLogin, LoginStep: view.LoginTwoFactor}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Init()
	send(m, runes("secret"))
	out := stripANSI(m.View())
	if strings.Contains(out, "secret") {
		t.Fatal("密码框不应回显原文")
	}
	if !strings.Contains(out, "[••••••|]") {
		t.Fatalf("密码框应显示圆点+光标: %q", out)
	}
}

// TestCredentialsShowsAPIHashAsIs api_hash 原样显示，不做脱敏（用户明确回复不需要脱敏）。
func TestCredentialsShowsAPIHashAsIs(t *testing.T) {
	state := view.State{Screen: view.ScreenCredentials, APIID: "123456", APIHash: "abcdef0123456789abcdef0123456789"}
	m := New(state, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	out := stripANSI(m.View())
	if !strings.Contains(out, "abcdef0123456789abcdef0123456789") {
		t.Fatal("api_hash 应原样显示（不脱敏）")
	}
}

// TestNavFollowsScreen 导航高亮跟随当前屏幕（011/014）。
func TestNavFollowsScreen(t *testing.T) {
	m := New(view.State{Screen: view.ScreenMain}, view.Callbacks{})
	if m.navIndex != 0 {
		t.Fatalf("main 屏幕 navIndex 应为 0，实际 %d", m.navIndex)
	}
	m.Update(stateMsg{state: view.State{Screen: view.ScreenContacts}})
	if m.navIndex != 1 {
		t.Fatalf("contacts 屏幕 navIndex 应为 1，实际 %d", m.navIndex)
	}
	m.Update(stateMsg{state: view.State{Screen: view.ScreenSettings}})
	if m.navIndex != 2 {
		t.Fatalf("settings 屏幕 navIndex 应为 2，实际 %d", m.navIndex)
	}
}

// TestChatInfoPanel 对齐 011/013：i 打开、Esc 关闭，宽屏并排第四列、窄屏覆盖内容列。
func TestChatInfoPanel(t *testing.T) {
	var opened, closed int
	h := view.Callbacks{
		OnOpenChatInfoFn:  func() { opened++ },
		OnCloseChatInfoFn: func() { closed++ },
	}
	state := view.State{
		Screen: view.ScreenMain, SelectedChatID: 1,
		Chats: []view.ChatRow{{ID: 1, Title: "林晓", Initial: "林", IsGroup: true, UnreadCount: 2, Muted: true}},
	}
	m := New(state, h)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.focus = focusMessages
	send(m, runes("i"))
	if opened != 1 {
		t.Fatalf("i 应触发 OnOpenChatInfo，实际 %d", opened)
	}
	pushState(m, func(s *view.State) { s.ChatInfoPanel = true })
	out := stripANSI(m.View())
	for _, want := range []string{"免打扰", "未读", "类型", "仅展示会话元数据"} {
		if !strings.Contains(out, want) {
			t.Fatalf("宽屏信息面板缺少 %q", want)
		}
	}
	send(m, special(tea.KeyEsc))
	if closed != 1 {
		t.Fatalf("Esc 应触发 OnCloseChatInfo，实际 %d", closed)
	}
	// 窄屏：信息面板覆盖内容列
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	pushState(m, func(s *view.State) { s.ChatInfoPanel = true })
	if out = stripANSI(m.View()); !strings.Contains(out, "仅展示会话元数据") {
		t.Fatal("窄屏信息面板应覆盖内容列显示")
	}
}

// TestProxyEditValidationAndTest 015：原位校验错误、T 触发测试连接、合法表单才保存。
func TestProxyEditValidationAndTest(t *testing.T) {
	testCalls := 0
	var saved bool
	h := view.Callbacks{
		OnTestProxyFn: func(typ, addr, port, user, pass string) {
			testCalls++
			if addr != "1.2.3.4" || port != "1080" {
				t.Errorf("测试连接参数错误: %q %q", addr, port)
			}
		},
		OnSaveProxyFn: func(string, string, string, string, string, string) { saved = true },
	}
	state := view.State{
		Screen: view.ScreenSettings, ProxyPanel: true,
		ProxyEditing: &view.ProxyEdit{IsNew: true, Type: "socks5"},
	}
	m := New(state, h)
	m.Update(stateMsg{state: state})
	m.focusActive()

	send(m, special(tea.KeyEnter)) // 空地址保存
	if saved {
		t.Fatal("空地址不应触发保存")
	}
	if m.proxyErr == "" {
		t.Fatal("空地址应产生原位校验错误")
	}
	if !strings.Contains(stripANSI(m.View()), m.proxyErr) {
		t.Fatal("校验错误应显示在编辑表单内")
	}

	send(m, special(tea.KeyTab), runes("1.2.3.4"))
	send(m, special(tea.KeyTab), runes("1080"))
	send(m, special(tea.KeyUp), special(tea.KeyUp)) // 回到类型行
	send(m, runes("t"))
	if testCalls != 1 {
		t.Fatalf("类型行按 T 应触发一次测试连接，实际 %d", testCalls)
	}
	send(m, special(tea.KeyEnter))
	if !saved {
		t.Fatal("地址端口合法后 Enter 应保存")
	}
}

// TestProxyTestResultRendered 渲染 State.ProxyTest 结果（015 AC-52）。
func TestProxyTestResultRendered(t *testing.T) {
	state := view.State{
		Screen: view.ScreenSettings, ProxyPanel: true,
		ProxyEditing: &view.ProxyEdit{IsNew: true},
		ProxyTest:    &view.ProxyTestResult{Status: view.ProxyTestOK, LatencyMs: 123},
	}
	m := New(state, view.Callbacks{})
	m.Update(stateMsg{state: state})
	out := stripANSI(m.View())
	if !strings.Contains(out, "连接成功") || !strings.Contains(out, "123 ms") {
		t.Fatalf("应渲染测试成功结果: %q", out)
	}
}

// TestProxyListRadioGlyphs 代理列表单选用 ( )/(x) 并带类型徽标与编辑标记（008 §4.4、015）。
func TestProxyListRadioGlyphs(t *testing.T) {
	state := view.State{
		Screen: view.ScreenSettings, ProxyPanel: true,
		Proxies: []view.ProxyRow{
			{ID: "p1", Addr: "1.1.1.1", Port: "80", Selected: true, Type: "socks5"},
			{ID: "p2", Addr: "2.2.2.2", Port: "81", Type: "http"},
		},
	}
	m := New(state, view.Callbacks{})
	m.Update(stateMsg{state: state})
	out := stripANSI(m.View())
	for _, want := range []string{"[off]", "(x) 1.1.1.1:80 [socks5]", "( ) 2.2.2.2:81 [http]", "✎"} {
		if !strings.Contains(out, want) {
			t.Fatalf("代理列表缺少 %q", want)
		}
	}
}

// TestSettingsSectionKeys 设置页 ↑↓ 切换设置项（同 GUI 第二列菜单）。
func TestSettingsSectionKeys(t *testing.T) {
	var got []view.SettingsSection
	h := view.Callbacks{OnSettingsSectionFn: func(s view.SettingsSection) { got = append(got, s) }}
	state := view.State{Screen: view.ScreenSettings, SettingsSection: view.SettingsProxy}
	m := New(state, h)
	m.Update(stateMsg{state: state})
	send(m, special(tea.KeyDown)) // proxy -> about
	if len(got) != 1 || got[0] != view.SettingsAbout {
		t.Fatalf("Down 应从 proxy 切到 about: %v", got)
	}
	pushState(m, func(s *view.State) { s.SettingsSection = view.SettingsAbout })
	send(m, special(tea.KeyUp)) // about -> proxy
	if len(got) != 2 || got[1] != view.SettingsProxy {
		t.Fatalf("Up 应从 about 切回 proxy: %v", got)
	}
}

// 切换会话与发送时草稿经 OnDraftChanged 上报（docs/026 §3）。
func TestMainDraftPersistedOnSwitchAndSend(t *testing.T) {
	var gotChat int64
	var gotText string
	h := view.Callbacks{
		OnDraftChangedFn: func(id int64, text string) {
			gotChat, gotText = id, text
		},
	}
	state := view.State{
		Screen:         view.ScreenMain,
		SelectedChatID: 11,
		Chats: []view.ChatRow{
			{ID: 11, Title: "甲"},
			{ID: 22, Title: "乙"},
		},
	}
	m := New(state, h)
	m.focus = focusChats
	m.chatCursor = 1 // 准备切到会话 22
	m.message.SetValue("未发出的草稿")
	send(m, special(tea.KeyEnter))
	if gotChat != 11 || gotText != "未发出的草稿" {
		t.Fatalf("切换会话前应保存草稿: chat=%d text=%q", gotChat, gotText)
	}

	m.focus = focusMessages
	m.message.Focus()
	m.message.SetValue("")
	send(m, runes("发一条"), special(tea.KeyEnter))
	if gotChat != 11 || gotText != "" {
		t.Fatalf("发送后应清空草稿: chat=%d text=%q", gotChat, gotText)
	}
}
