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
				APIID: "1234567", APIHash: "0123456789ab...", Version: "v0.1.0"},
			want: "退出登录",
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
