package ui

import (
	"fmt"
	"strings"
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
			name: "login code app delivery",
			st: State{Screen: ScreenLogin, LoginStep: LoginCode, Theme: ThemeLight,
				CodeDelivery: CodeDeliveryApp,
				CodeHint:     "渠道：Telegram 客户端消息。验证码已发送到你其他已登录的 Telegram 客户端，请在那台设备上查看。",
				Busy:         false},
			want: "渠道：Telegram 客户端消息",
		},
		{
			name: "contacts",
			st: State{Screen: ScreenContacts, Theme: ThemeLight,
				Contacts: []ContactRow{{ID: 1, Title: "Synthetic Contact A", Initial: "A", AvatarColor: 0x4A90D9}}},
			want: "联系人",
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
				APIID:   "1234567", APIHash: "0123456789ab...", Version: "v0.1.0",
				ProxyEnabled: true,
				Proxies:      []ProxyRow{{ID: "p1", Addr: "127.0.0.1", Port: "10808", Selected: true}}},
			want: "网络代理",
		},
		{
			name: "settings empty proxy list",
			st:   State{Screen: ScreenSettings, Theme: ThemeLight},
			want: "暂无代理配置",
		},
		{
			name: "proxy panel list",
			st: State{Screen: ScreenSettings, ProxyPanel: true, ProxyEnabled: true,
				Proxies: []ProxyRow{{ID: "p1", Addr: "127.0.0.1", Port: "10808", Selected: true}}},
			want: "添加代理",
		},
		{
			name: "proxy panel edit",
			st: State{Screen: ScreenSettings, ProxyPanel: true,
				ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}},
			want: "保存",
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

func TestFormatCountCompact(t *testing.T) {
	cases := map[int]string{
		0: "0", 99: "99", 9999: "9999", 10000: "10K", 15000: "15K",
		1000000: "1M", 2500000: "2.5M", 1000000000: "1B", -1: "",
	}
	for input, want := range cases {
		if got := formatCount(input); got != want {
			t.Fatalf("formatCount(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestMutedChatRenderHasNoTextBadge(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Muted Chat", Initial: "M", UnreadCount: 3, Muted: true}},
		SelectedChatID: 0}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()
	if tester.HasText("免打扰") {
		t.Fatal("免打扰会话不应再显示文字标记")
	}
}

// 会话行右侧应是上下两行：未读数量在上、时间在下。
func TestChatRowMetaStacking(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats: []ChatRow{{
			ID: 1, Title: "Synthetic Layout", Initial: "S",
			LastMessage: "摘要", TimeLabel: "23:59", UnreadCount: 7, Muted: true,
		}}}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()

	title, ok := tester.Find("Synthetic Layout")
	if !ok {
		t.Fatalf("未找到会话标题，实际文本: %v", tester.Texts())
	}
	count, ok := tester.Find("7")
	if !ok {
		t.Fatalf("未找到未读数量，实际文本: %v", tester.Texts())
	}
	clock, ok := tester.Find("23:59")
	if !ok {
		t.Fatalf("未找到时间标签，实际文本: %v", tester.Texts())
	}
	if count.Y >= clock.Y {
		t.Fatalf("未读数量应位于时间上方：count.y=%v time.y=%v", count.Y, clock.Y)
	}
	if count.X <= title.X {
		t.Fatalf("未读数量应在标题右侧：count.x=%v title.x=%v", count.X, title.X)
	}
	if clock.X <= title.X {
		t.Fatalf("时间应在标题右侧：time.x=%v title.x=%v", clock.X, title.X)
	}
}

func TestMaskPhone(t *testing.T) {
	got := maskPhone("+86 138 0000 1234")
	if got != "*********1234" {
		t.Fatalf("maskPhone = %q", got)
	}
}

// 首屏与登录页的 Proxy 按钮都应打开独立代理面板。
func TestProxyEntryButtons(t *testing.T) {
	cases := []struct {
		name string
		st   State
	}{
		{name: "credentials", st: State{Screen: ScreenCredentials, Theme: ThemeLight}},
		{name: "login", st: State{Screen: ScreenLogin, LoginStep: LoginPhone, Theme: ThemeLight}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opened := false
			a := New(tc.st, Callbacks{OnProxyOpenFn: func() { opened = true }})
			tester := ui.NewTester(a.view, 1100, 720)
			tester.Frame()
			if err := tester.Click("Proxy"); err != nil {
				t.Fatalf("点击 Proxy 入口失败: %v", err)
			}
			if !opened {
				t.Fatal("点击 Proxy 未触发 OnProxyOpen")
			}
		})
	}
}

// 代理面板空列表时显示占位提示，且不应出现任何代理条目。
func TestProxyPanelEmptyList(t *testing.T) {
	a := New(State{ProxyPanel: true, ProxyEnabled: true}, Callbacks{})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("暂无代理配置") {
		t.Fatalf("空列表缺少占位提示，实际文本: %v", tester.Texts())
	}
}

// 非空列表展示每条代理；点击条目时先选中再进入编辑，顺序不能颠倒。
func TestProxyPanelListSelectThenEdit(t *testing.T) {
	var calls []string
	a := New(State{ProxyPanel: true, ProxyEnabled: true,
		Proxies: []ProxyRow{{ID: "p1", Addr: "127.0.0.1", Port: "10808"}}}, Callbacks{
		OnProxySelectedFn: func(id string) { calls = append(calls, "select:"+id) },
		OnEditProxyFn:     func(id string) { calls = append(calls, "edit:"+id) },
	})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("127.0.0.1:10808") {
		t.Fatalf("列表缺少代理条目，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("( )  127.0.0.1:10808"); err != nil {
		t.Fatalf("点击代理条目失败: %v", err)
	}
	want := []string{"select:p1", "edit:p1"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("点击条目的回调顺序 = %v, 期望 %v", calls, want)
	}
}

// 编辑表单底部只有删除 / 取消 / 保存，没有额外「返回」按钮。
func TestProxyEditFormButtons(t *testing.T) {
	deleted, cancelled, saved := "", false, false
	a := New(State{ProxyPanel: true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}}, Callbacks{
		OnDeleteProxyFn:     func(id string) { deleted = id },
		OnProxyCancelEditFn: func() { cancelled = true },
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) {
			saved = true
		},
	})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	for _, label := range []string{"删除", "取消", "保存"} {
		if !tester.HasText(label) {
			t.Fatalf("编辑表单缺少按钮 %q，实际文本: %v", label, tester.Texts())
		}
	}
	if tester.HasText("返回") {
		t.Fatal("编辑表单不应出现「返回」按钮")
	}
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("点击删除失败: %v", err)
	}
	if deleted != "p1" {
		t.Fatalf("删除回调 id = %q, 期望 p1", deleted)
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if !cancelled {
		t.Fatal("点击取消未触发 OnProxyCancelEdit")
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if !saved {
		t.Fatal("点击保存未触发 OnSaveProxy")
	}
}

// 代理密码只在草稿里，绝不进入 State。
func TestProxyPasswordStaysInDraft(t *testing.T) {
	a := New(State{
		ProxyPanel:   true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "http", Addr: "127.0.0.1", Port: "8080"},
	}, Callbacks{})
	a.d.proxyPass = "s3cret"
	if strings.Contains(fmt.Sprint(a.State()), "s3cret") {
		t.Fatal("代理密码泄漏到 view.State")
	}
}

func TestSaveProxyCallback(t *testing.T) {
	var gotID, gotType, gotAddr, gotPort, gotUser, gotPass string
	called := false
	a := New(State{Screen: ScreenSettings}, Callbacks{
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) {
			called = true
			gotID, gotType, gotAddr, gotPort, gotUser, gotPass = id, proxyType, addr, port, user, pass
		},
	})
	a.d.proxyTypeIndex = 1
	a.d.proxyAddr = "127.0.0.1"
	a.d.proxyPort = "8080"
	a.d.proxyUser = "demo"
	a.d.proxyPass = "s3cret"
	a.handler.OnSaveProxy("p1", "http", a.d.proxyAddr, a.d.proxyPort, a.d.proxyUser, a.d.proxyPass)
	if !called || gotID != "p1" || gotType != "http" || gotAddr != "127.0.0.1" ||
		gotPort != "8080" || gotUser != "demo" || gotPass != "s3cret" {
		t.Fatalf("回调参数不符: called=%v id=%q type=%q addr=%q port=%q user=%q pass=%q",
			called, gotID, gotType, gotAddr, gotPort, gotUser, gotPass)
	}
	if strings.Contains(fmt.Sprint(a.State()), "s3cret") {
		t.Fatal("代理字段不应因草稿保存而写入 State")
	}
}
