package tui

import (
	"bytes"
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
		OnSendTextFn: func(id int64, text string) { sentChat, sentText = id, text },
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

func TestSettingsProxyPasswordNotLogged(t *testing.T) {
	var gotType, gotAddr, gotUser, gotPass string
	h := view.Callbacks{
		OnProxyChangedFn: func(typ, addr, user, pass string) {
			gotType, gotAddr, gotUser, gotPass = typ, addr, user, pass
		},
	}
	m := New(view.State{Screen: view.ScreenSettings}, h)

	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	m.settingIndex = 0
	send(m, special(tea.KeyRight)) // none -> socks5
	m.settingIndex = 1
	m.focusActive()
	send(m, runes("127.0.0.1:1080"))
	m.settingIndex = 2
	m.focusActive()
	send(m, runes("proxy-user"))
	m.settingIndex = 3
	m.focusActive()
	send(m, runes("super-secret-pass"))
	send(m, special(tea.KeyEnter))

	if gotType != "socks5" || gotAddr != "127.0.0.1:1080" || gotUser != "proxy-user" {
		t.Fatalf("代理回调错误: type=%q addr=%q user=%q", gotType, gotAddr, gotUser)
	}
	if gotPass != "super-secret-pass" {
		t.Fatalf("代理密码应来自本地草稿: %q", gotPass)
	}
	if strings.Contains(buf.String(), "super-secret-pass") {
		t.Fatal("代理密码不应写入日志")
	}
	if strings.Contains(m.state.ProxyType, "super-secret-pass") || strings.Contains(m.state.ProxyUser, "super-secret-pass") {
		t.Fatal("代理密码不应进入 view.State")
	}
	if m.proxyPass.EchoMode != 1 { // textinput.EchoPassword
		t.Fatal("代理密码输入应使用掩码")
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
