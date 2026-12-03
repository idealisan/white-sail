package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 用 mygo 的无窗口 Tester 渲染各个界面，确保 view 在任何状态下都不会 panic。
func TestScreensRender(t *testing.T) {
	cases := []struct {
		name string
		st   State
		want string
	}{
		{
			name: "credentials",
			st:   State{Screen: ScreenCredentials, Theme: ThemeLight},
			want: "欢迎使用 White Sail",
		},
		{
			name: "login phone",
			st: State{Screen: ScreenLogin, LoginStep: LoginPhone, Theme: ThemeLight,
				Error: "手机号格式不正确", Busy: false},
			want: "手机号",
		},
		{
			name: "login code",
			st: State{Screen: ScreenLogin, LoginStep: LoginCode, Theme: ThemeLight,
				CodeSentTo: "+86 **** **** 1234", Busy: true},
			want: "验证码",
		},
		{
			name: "login 2fa",
			st:   State{Screen: ScreenLogin, LoginStep: LoginTwoFactor, Theme: ThemeDark},
			want: "两步验证",
		},
		{
			name: "main no selection",
			st:   State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline},
			want: "从左侧选择一个会话开始聊天",
		},
		{
			name: "main empty chat",
			st: State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
				Chats: []ChatRow{{ID: 1, Title: "张三", Initial: "张"}}, SelectedChatID: 1},
			want: "还没有消息",
		},
		{
			name: "main with messages",
			st: State{
				Screen: ScreenMain, Theme: ThemeDark, Connection: ConnectionOnline,
				Chats:          []ChatRow{{ID: 1, Title: "张三", Initial: "张", LastMessage: "收到"}},
				SelectedChatID: 1,
				Messages: []MessageRow{
					{ID: 10, ChatID: 1, Text: "早上好", DateLabel: "今天", TimeLabel: "09:58", Status: MessageRead},
					{ID: 11, ChatID: 1, Text: "好的", Outgoing: true, TimeLabel: "10:01", Status: MessageSent},
				},
				HasMoreMessages: true,
			},
			want: "早上好",
		},
		{
			name: "settings",
			st: State{Screen: ScreenSettings, Theme: ThemeLight,
				Account: Account{Phone: "+86 **** **** 1234", Username: "@demo"},
				APIID: "1234567", APIHash: "0123456789ab...", Version: "v0.1.0",
				ProxyType: "socks5", ProxyAddr: "127.0.0.1:10808", ProxyUser: "demo"},
			want: "网络代理",
		},
		{
			name: "settings proxy hint",
			st: State{Screen: ScreenSettings, Theme: ThemeLight,
				ProxyType: "http", ProxyAddr: "127.0.0.1:10809"},
			want: "重启应用后生效",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(tc.st, Callbacks{})
			tester := ui.NewTester(a.view, 1100, 720)
			tester.Frame()
			if !tester.HasText(tc.want) {
				t.Fatalf("界面缺少文本 %q，实际文本: %v", tc.want, tester.Texts())
			}
		})
	}
}

func TestMaskPhone(t *testing.T) {
	got := maskPhone("+86 138 0000 1234")
	if got != "*********1234" {
		t.Fatalf("maskPhone = %q", got)
	}
}

func TestProxyHelpers(t *testing.T) {
	if got := proxyTypeIndex("http"); got != 2 {
		t.Fatalf("proxyTypeIndex(http) = %d", got)
	}
	if got := proxyTypeIndex("unknown"); got != 0 {
		t.Fatalf("proxyTypeIndex(unknown) = %d", got)
	}
	if got := proxyTypeFromIndex(1); got != "socks5" {
		t.Fatalf("proxyTypeFromIndex(1) = %q", got)
	}
	if got := maskProxyAddr("socks5://user:secret@127.0.0.1:10808"); got != "127.0.0.1:10808" {
		t.Fatalf("maskProxyAddr = %q", got)
	}
}

// 代理密码只在草稿里，保存时必须原样传给回调，且绝不写入 State。
func TestSaveProxyCallback(t *testing.T) {
	var gotType, gotAddr, gotUser, gotPass string
	called := false
	a := New(State{Screen: ScreenSettings}, Callbacks{
		OnProxyChangedFn: func(proxyType, addr, user, pass string) {
			called = true
			gotType, gotAddr, gotUser, gotPass = proxyType, addr, user, pass
		},
	})
	a.d.proxyIndex = 1
	a.d.proxyAddr = "127.0.0.1:10808"
	a.d.proxyUser = "demo"
	a.d.proxyPass = "s3cret"
	a.saveProxy()
	if !called || gotType != "socks5" || gotAddr != "127.0.0.1:10808" ||
		gotUser != "demo" || gotPass != "s3cret" {
		t.Fatalf("回调参数不符: called=%v type=%q addr=%q user=%q pass=%q",
			called, gotType, gotAddr, gotUser, gotPass)
	}
	if a.State().ProxyType != "" || a.State().ProxyUser != "" {
		t.Fatal("代理字段不应因草稿保存而写入 State")
	}
}
