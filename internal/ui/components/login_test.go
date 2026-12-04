package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 登录页三步互斥：手机号 / 验证码 / 两步验证密码，各渲染对应标题与输入框。
func TestLoginViewStepsMutuallyExclusive(t *testing.T) {
	cases := []struct {
		step     view.LoginStep
		title    string
		input    string
		wantHint string
		absent   []string
	}{
		{view.LoginPhone, "手机号", "手机号", "请输入你的 Telegram 账号手机号。", []string{"验证码已发送", "两步验证"}},
		{view.LoginCode, "验证码", "验证码", "验证码已发送，请查看你的 Telegram 客户端或短信。", []string{"两步验证"}},
		{view.LoginCode, "验证码", "验证码", "渠道：短信。验证码已发到你的手机。", []string{"两步验证"}},
		{view.LoginTwoFactor, "两步验证", "密码", "该账号启用了两步验证，请输入密码。", []string{"验证码已发送"}},
	}
	for i, tc := range cases {
		codeHint := ""
		if i == 2 {
			codeHint = "渠道：短信。验证码已发到你的手机。"
		}
		tester := newTester(func(c *ui.Context) {
			LoginView(c, LoginViewProps{
				Step:     tc.step,
				CodeHint: codeHint,
				Phone:    new(string), Code: new(string), Password: new(string),
			})
		}, 1000, 700)
		tester.Frame()
		if !tester.HasText(tc.title) {
			t.Fatalf("case %d 缺少标题 %q，实际文本: %v", i, tc.title, tester.Texts())
		}
		if !tester.HasText(tc.input) {
			t.Fatalf("case %d 缺少输入框标签 %q，实际文本: %v", i, tc.input, tester.Texts())
		}
		if !tester.HasText(tc.wantHint) {
			t.Fatalf("case %d 缺少提示 %q，实际文本: %v", i, tc.wantHint, tester.Texts())
		}
		for _, ab := range tc.absent {
			if tester.HasText(ab) {
				t.Fatalf("case %d 不应出现 %q，实际文本: %v", i, ab, tester.Texts())
			}
		}
		// 每页都有返回与下一步，以及代理入口（渲染器注入时）。
		for _, b := range []string{"返回", "下一步"} {
			if !tester.HasText(b) {
				t.Fatalf("case %d 缺少按钮 %q，实际文本: %v", i, b, tester.Texts())
			}
		}
	}
}

// 「下一步」按当前步触发对应 OnXxx 回调，并携带草稿值；「返回」触发 OnBack。
func TestLoginViewCallbacksPerStep(t *testing.T) {
	phone, code, password := "+86 138 0000 1234", "12345", "s3cret"
	cases := []struct {
		step     view.LoginStep
		btn      string
		wantCall string
	}{
		{view.LoginPhone, "下一步", "request"},
		{view.LoginCode, "下一步", "verify"},
		{view.LoginTwoFactor, "下一步", "password"},
	}
	for _, tc := range cases {
		var gotReq, gotVerify, gotPass string
		back := false
		tester := newTester(func(c *ui.Context) {
			LoginView(c, LoginViewProps{
				Step:  tc.step,
				Phone: &phone, Code: &code, Password: &password,
				OnRequestCode:    func(p string) { gotReq = p },
				OnVerifyCode:     func(s string) { gotVerify = s },
				OnSubmitPassword: func(s string) { gotPass = s },
				OnBack:           func() { back = true },
			})
		}, 1000, 700)
		tester.Frame()
		if err := tester.Click(tc.btn); err != nil {
			t.Fatalf("step=%v 点击下一步失败: %v", tc.step, err)
		}
		switch tc.wantCall {
		case "request":
			if gotReq != phone || gotVerify != "" || gotPass != "" {
				t.Fatalf("step=%v 回调不符: req=%q verify=%q pass=%q", tc.step, gotReq, gotVerify, gotPass)
			}
		case "verify":
			if gotVerify != code || gotReq != "" || gotPass != "" {
				t.Fatalf("step=%v 回调不符: req=%q verify=%q pass=%q", tc.step, gotReq, gotVerify, gotPass)
			}
		case "password":
			if gotPass != password || gotReq != "" || gotVerify != "" {
				t.Fatalf("step=%v 回调不符: req=%q verify=%q pass=%q", tc.step, gotReq, gotVerify, gotPass)
			}
		}
		if err := tester.Click("返回"); err != nil {
			t.Fatalf("step=%v 点击返回失败: %v", tc.step, err)
		}
		if !back {
			t.Fatalf("step=%v 返回未触发 OnBack", tc.step)
		}
	}
}

// 忙碌态禁用下一步/返回并显示忙碌提示；错误原位显示。
func TestLoginViewBusyAndError(t *testing.T) {
	called := false
	tester := newTester(func(c *ui.Context) {
		LoginView(c, LoginViewProps{
			Step:          view.LoginPhone,
			Busy:          true,
			Error:         "手机号格式不正确",
			Phone:         new(string),
			OnRequestCode: func(string) { called = true },
			OnBack:        func() { called = true },
		})
	}, 1000, 700)
	tester.Frame()
	if !tester.HasText("正在与服务器验证，请稍候...") {
		t.Fatalf("忙碌时应显示忙碌提示，实际文本: %v", tester.Texts())
	}
	if !tester.HasText("手机号格式不正确") {
		t.Fatalf("应原位显示错误，实际文本: %v", tester.Texts())
	}
	_ = tester.Click("下一步")
	_ = tester.Click("返回")
	if called {
		t.Fatal("忙碌态下不应触发任何回调")
	}
}

// 代理入口由上层注入渲染器；组件渲染时应调用它。
func TestLoginViewProxyButtonRenderProp(t *testing.T) {
	tester := newTester(func(c *ui.Context) {
		LoginView(c, LoginViewProps{
			Step:  view.LoginPhone,
			Phone: new(string), Code: new(string), Password: new(string),
			ProxyButton: func(c *ui.Context) { ui.Text(c, "PROXY_ENTRY_MARKER") },
		})
	}, 1000, 700)
	tester.Frame()
	if !tester.HasText("PROXY_ENTRY_MARKER") {
		t.Fatalf("应渲染注入的代理入口，实际文本: %v", tester.Texts())
	}
}

// 凭据页：「下一步」携带草稿 api_id/api_hash 触发 OnSubmitCredentials；「取消」触发 OnCancelCredentials。
func TestCredentialsViewCallbacks(t *testing.T) {
	apiID, apiHash := "12345678", "0123456789abcdef"
	var gotID, gotHash string
	cancelled := false
	tester := newTester(func(c *ui.Context) {
		CredentialsView(c, CredentialsViewProps{
			APIID: &apiID, APIHash: &apiHash,
			OnSubmitCredentials: func(id, hash string) { gotID, gotHash = id, hash },
			OnCancelCredentials: func() { cancelled = true },
			ProxyButton:         func(c *ui.Context) { ui.Text(c, "PROXY_ENTRY_MARKER") },
		})
	}, 1000, 700)
	tester.Frame()
	for _, w := range []string{"欢迎使用 White Sail", "api_id", "api_hash", "下一步", "取消", "PROXY_ENTRY_MARKER"} {
		if !tester.HasText(w) {
			t.Fatalf("凭据页缺少 %q，实际文本: %v", w, tester.Texts())
		}
	}
	if err := tester.Click("下一步"); err != nil {
		t.Fatalf("点击下一步失败: %v", err)
	}
	if gotID != apiID || gotHash != apiHash {
		t.Fatalf("OnSubmitCredentials = (%q, %q), 期望 (%q, %q)", gotID, gotHash, apiID, apiHash)
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击取消失败: %v", err)
	}
	if !cancelled {
		t.Fatal("取消未触发 OnCancelCredentials")
	}
}

// 凭据页忙碌态：显示校验提示且按钮禁用。
func TestCredentialsViewBusy(t *testing.T) {
	called := false
	tester := newTester(func(c *ui.Context) {
		CredentialsView(c, CredentialsViewProps{
			APIID: new(string), APIHash: new(string),
			Busy:                true,
			Error:               "凭据校验失败",
			OnSubmitCredentials: func(string, string) { called = true },
			OnCancelCredentials: func() { called = true },
		})
	}, 1000, 700)
	tester.Frame()
	if !tester.HasText("正在校验，请稍候...") || !tester.HasText("凭据校验失败") {
		t.Fatalf("忙碌/错误提示缺失，实际文本: %v", tester.Texts())
	}
	_ = tester.Click("下一步")
	_ = tester.Click("取消")
	if called {
		t.Fatal("忙碌态下不应触发回调")
	}
}

// 草稿指针为 nil 时组件不应 panic（防御性契约）。
func TestViewsTolerateNilDrafts(t *testing.T) {
	tester := newTester(func(c *ui.Context) {
		LoginView(c, LoginViewProps{Step: view.LoginPhone})
	}, 1000, 700)
	tester.Frame()
	tester = newTester(func(c *ui.Context) {
		CredentialsView(c, CredentialsViewProps{})
	}, 1000, 700)
	tester.Frame()
}
