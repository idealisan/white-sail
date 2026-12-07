package app

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// loginApp 构造一个已进入主界面、带两个合成会话的 app（参照既有测试的直接 setState 模式）。
func loginApp(t *testing.T) (*App, *fakeClient, *fakeStore) {
	t.Helper()
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 42, APIHash: "0123456789abcdef"}
	// loadChats 从 store 读取会话记录，因此直接播种两条合成会话。
	st.chats = []store.ChatRecord{
		{ID: 42, Type: "private", Title: "Ada", SortKey: 200},
		{ID: 43, Type: "private", Title: "Bob", SortKey: 100},
	}
	c := &fakeClient{
		self: &tg.User{ID: 1, FirstName: "Self", Self: true},
		dialogs: []telegram.DialogEntry{
			{
				Dialog: &tg.Dialog{Peer: &tg.PeerUser{UserID: 42}},
				User:   &tg.User{ID: 42, AccessHash: 1, FirstName: "Ada"},
				Last:   &tg.Message{ID: 1, Message: "hi", Date: 100, PeerID: &tg.PeerUser{UserID: 42}},
			},
			{
				Dialog: &tg.Dialog{Peer: &tg.PeerUser{UserID: 43}},
				User:   &tg.User{ID: 43, AccessHash: 2, FirstName: "Bob"},
				Last:   &tg.Message{ID: 2, Message: "yo", Date: 200, PeerID: &tg.PeerUser{UserID: 43}},
			},
		},
	}
	a := newTestApp(t, st, c)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	if _, err := a.ensureClient(); err != nil {
		t.Fatalf("ensureClient: %v", err)
	}
	a.loadChats()
	waitFor(t, func() bool { return len(a.State().Chats) == 2 })
	return a, c, st
}

func TestCoverageAuthFlow(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 42, APIHash: "0123456789abcdef"}
	c := &fakeClient{auth: &fakeAuth{delivery: telegram.CodeDeliveryApp}, self: &tg.User{ID: 1, FirstName: "Self", Self: true}}
	a := newTestApp(t, st, c)

	// 空验证码应报错。
	a.OnVerifyCode("")
	if a.State().Error == "" {
		t.Fatal("空验证码应有错误提示")
	}
	// 发送验证码 → 进入验证码步骤。
	a.OnRequestCode("+8613800000000")
	waitFor(t, func() bool { return a.State().LoginStep == view.LoginCode })
	if a.State().CodeDelivery != view.CodeDeliveryApp {
		t.Fatalf("渠道应回显: %v", a.State().CodeDelivery)
	}
	// 验证码登录成功 → 主界面。
	a.OnVerifyCode("12345")
	waitFor(t, func() bool { return a.State().Screen == view.ScreenMain })
	// 登录后返回 → 回到手机号步骤。
	a.OnLoginBack()
	if a.State().LoginStep != view.LoginPhone {
		t.Fatalf("OnLoginBack 应回到手机号步骤: %v", a.State().LoginStep)
	}
	// 有凭据时取消 → 回到登录页。
	a.OnCancelCredentials()
	if a.State().Screen != view.ScreenLogin {
		t.Fatalf("有凭据 OnCancelCredentials 应回登录页: %v", a.State().Screen)
	}
}

func TestCoverageAuthFlow2FA(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 42, APIHash: "0123456789abcdef"}
	c := &fakeClient{auth: &fakeAuth{delivery: telegram.CodeDeliverySMS, signInErr: telegram.ErrPasswordRequired}, self: &tg.User{ID: 1, FirstName: "Self", Self: true}}
	a := newTestApp(t, st, c)

	a.OnRequestCode("+8613800000000")
	waitFor(t, func() bool { return a.State().LoginStep == view.LoginCode })
	a.OnVerifyCode("12345")
	waitFor(t, func() bool { return a.State().LoginStep == view.LoginTwoFactor })
	// 密码错误 → 错误提示。
	c.auth.passwordErr = errors.New("wrong password")
	a.OnSubmitPassword("bad")
	waitFor(t, func() bool { return a.State().Error != "" })
	// 密码正确 → 主界面。
	c.auth.passwordErr = nil
	a.OnSubmitPassword("good")
	waitFor(t, func() bool { return a.State().Screen == view.ScreenMain })
}

func TestCoverageCancelCredentialsWithoutCreds(t *testing.T) {
	a := newTestApp(t, newFakeStore(), &fakeClient{})
	if a.State().Screen != view.ScreenCredentials {
		t.Fatalf("无凭据首屏应为凭据引导: %v", a.State().Screen)
	}
	a.setError("x")
	a.OnCancelCredentials()
	s := a.State()
	if s.Screen != view.ScreenCredentials || s.Error != "" {
		t.Fatalf("无凭据时应留在引导页并清错: %v %q", s.Screen, s.Error)
	}
}

func TestCoverageFailPath(t *testing.T) {
	// NewClient 工厂失败 → OnRequestCode 走 fail() 错误路径。
	a, err := New(Deps{
		Store:   newFakeStore(),
		Cache:   newFakeCache(),
		DataDir: filepath.Join("..", "..", "TMP"),
		NewClient: func(telegram.Options) (telegram.Client, error) {
			return nil, errors.New("no client")
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	a.BindRenderer(&fakeRenderer{})
	a.OnRequestCode("+8613800000000")
	waitFor(t, func() bool { return a.State().Error != "" })
}

func TestCoverageSearchAndFilter(t *testing.T) {
	a, _, _ := loginApp(t)
	if len(a.State().Chats) != 2 {
		t.Fatalf("应有 2 个会话: %d", len(a.State().Chats))
	}
	a.OnSearch("ada")
	if got := len(a.State().Chats); got != 1 {
		t.Fatalf("搜索 ada 应剩 1 个会话，实得 %d", got)
	}
	a.OnSearch("")
	if got := len(a.State().Chats); got != 2 {
		t.Fatalf("清空搜索应恢复 2 个，实得 %d", got)
	}
	a.OnFilter(view.FilterAll)
	if a.State().Error != "" {
		t.Fatal("正常过滤不应有错误")
	}
}

func TestCoverageSettingsHandlers(t *testing.T) {
	a, _, st := loginApp(t)

	a.OnThemeChanged(view.ThemeDark)
	if s := a.State(); s.Theme != view.ThemeDark {
		t.Fatalf("主题应更新: %v", s.Theme)
	}
	if st.settings.Theme != "dark" {
		t.Fatalf("主题应持久化: %q", st.settings.Theme)
	}
	a.OnNotificationsChanged(false)
	if s := a.State(); s.NotificationsEnabled {
		t.Fatal("通知开关应关闭")
	}
	a.OnNavigate(view.ScreenSettings)
	if s := a.State(); s.Screen != view.ScreenSettings {
		t.Fatalf("应切到设置页: %v", s.Screen)
	}
	a.OnSettingsSection(view.SettingsProxy)
	if a.State().SettingsSection != view.SettingsProxy {
		t.Fatalf("设置分区: %v", a.State().SettingsSection)
	}
	a.OnSelectContact(43)
	if a.State().SelectedContactID != 43 {
		t.Fatal("选中联系人")
	}
	a.OnSelectChat(42)
	if a.State().SelectedChatID != 42 {
		t.Fatal("选中会话")
	}
	a.OnOpenChatInfo()
	if !a.State().ChatInfoPanel {
		t.Fatal("应打开会话详情层")
	}
	a.OnCloseChatInfo()
	if a.State().ChatInfoPanel {
		t.Fatal("应关闭会话详情层")
	}
	a.OnEditCredentials()
	if s := a.State(); s.Screen != view.ScreenCredentials || s.APIHash == "" {
		t.Fatalf("编辑凭据应回引导页且脱敏回显: %v %q", s.Screen, s.APIHash)
	}
	// 无凭据时导航被拦回引导页。
	a2 := newTestApp(t, newFakeStore(), &fakeClient{})
	a2.OnNavigate(view.ScreenMain)
	if s := a2.State(); s.Screen != view.ScreenCredentials || s.Error == "" {
		t.Fatalf("无凭据导航应拦回引导页: %v %q", s.Screen, s.Error)
	}
	// 注销 → 回登录页。
	a.OnLogout()
	if s := a.State(); s.Screen != view.ScreenLogin || s.LoginStep != view.LoginPhone {
		t.Fatalf("注销后应回登录页: %v %v", s.Screen, s.LoginStep)
	}
}

func TestCoverageProxyHandlers(t *testing.T) {
	a, _, st := loginApp(t)

	a.OnProxyOpen()
	if s := a.State(); !s.ProxyPanel || s.ProxyEditing != nil {
		t.Fatalf("打开代理面板: panel=%v editing=%v", s.ProxyPanel, s.ProxyEditing)
	}
	a.OnAddProxy()
	if e := a.State().ProxyEditing; e == nil || !e.IsNew || e.Type != "socks5" {
		t.Fatalf("新增代理表单: %+v", e)
	}
	// 非法输入应报错且不保存。
	a.OnSaveProxy("", "bad", "", "", "", "")
	if a.State().Error == "" {
		t.Fatal("非法代理类型应报错")
	}
	a.OnSaveProxy("", "socks5", "127.0.0.1", "99999", "", "")
	if a.State().Error == "" {
		t.Fatal("非法端口应报错")
	}
	// 合法保存。
	a.OnSaveProxy("", "socks5", "127.0.0.1", "1080", "u", "p")
	if len(st.settings.ProxyList) != 1 {
		t.Fatalf("应保存 1 条代理: %+v", st.settings.ProxyList)
	}
	if a.State().ProxyEditing != nil || a.State().ProxyPanel {
		t.Fatal("保存后应退出编辑并关闭面板")
	}
	id := st.settings.ProxyList[0].ID
	a.OnEditProxy(id)
	if e := a.State().ProxyEditing; e == nil || e.ID != id || e.Addr != "127.0.0.1" {
		t.Fatalf("编辑已有代理: %+v", e)
	}
	a.OnEditProxy("nope")
	if a.State().Error == "" {
		t.Fatal("编辑不存在的代理应报错")
	}
	a.OnProxyCancelEdit()
	if a.State().ProxyEditing != nil {
		t.Fatal("取消编辑应清空表单")
	}
	a.OnProxyClose()
	if a.State().ProxyPanel {
		t.Fatal("关闭代理面板")
	}
}

func TestLatencyBucket(t *testing.T) {
	if latencyBucket(500*time.Millisecond) != "<1s" ||
		latencyBucket(2*time.Second) != "1-3s" ||
		latencyBucket(5*time.Second) != ">3s" {
		t.Fatal("latencyBucket 档次错误")
	}
}

func TestCoverageSendFailureAndRefresh(t *testing.T) {
	a, c, _ := loginApp(t)
	a.OnSelectChat(42)

	// 发送失败 → 乐观消息标记为 failed（覆盖 markPendingFailed）。
	c.send = func(int64, string) (*tg.Message, error) { return nil, errors.New("rpc boom") }
	a.OnSendText(42, "will fail")
	waitFor(t, func() bool {
		for _, m := range a.State().Messages {
			if m.Status == view.MessageFailed {
				return true
			}
		}
		return false
	})

	// 实时消息 → handleUpdate；refreshMessagesFor 直接调用覆盖头像刷新路径。
	c.history = func(int64, int) ([]*tg.Message, error) {
		return []*tg.Message{{ID: 10, Message: "hello", Date: 300, PeerID: &tg.PeerChat{ChatID: 42}, FromID: &tg.PeerUser{UserID: 1}}}, nil
	}
	c.emit(42, &tg.Message{ID: 11, Message: "rt", Date: 301, PeerID: &tg.PeerUser{UserID: 42}, FromID: &tg.PeerUser{UserID: 42}})
	a.refreshMessagesFor(42)
	waitFor(t, func() bool {
		for _, m := range a.State().Messages {
			if m.ID == 11 {
				return true
			}
		}
		return false
	})
}
