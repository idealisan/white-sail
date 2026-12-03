package tui

import (
	"bytes"
	"fmt"
	"log/slog"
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
