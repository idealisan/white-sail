package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// 登录前的两个 root 窗口（凭据页 / 登录页）从 019 §5 起由
// internal/ui/components 的 CredentialsView / LoginView 渲染，
// 这里的 App 方法保留为薄包装器：组装 props（草稿指针 + OnXxx 回调接到 handler 与日志）。

// credentials 是首次启动 / 修改凭据时的引导页（A1、A2）。
func (a *App) credentials(c *ui.Context) {
	components.CredentialsView(c, components.CredentialsViewProps{
		APIID: &a.d.apiID, APIHash: &a.d.apiHash,
		Busy:  a.state.Busy,
		Error: a.state.Error,
		// 代理入口按钮与登录前面板共用（015）。
		ProxyButton: a.proxyButton,
		OnSubmitCredentials: func(apiID, apiHash string) {
			// api_hash / 验证码 / 密码绝不写入日志。
			logAction("credentials_submit", "api_id_len", len(apiID))
			a.handler.OnSubmitCredentials(apiID, apiHash)
		},
		OnCancelCredentials: func() {
			logAction("credentials_cancel")
			a.handler.OnCancelCredentials()
		},
	})
}

// login 覆盖手机号、验证码、2FA 与忙碌态（B1~B4）。
func (a *App) login(c *ui.Context) {
	components.LoginView(c, components.LoginViewProps{
		Step:     a.state.LoginStep,
		CodeHint: a.state.CodeHint,
		Busy:     a.state.Busy,
		Error:    a.state.Error,
		// 登录草稿（手机号 / 验证码 / 密码）由 App 持有，经 props 传入组件（019 §8）。
		Phone: &a.d.phone, Code: &a.d.code, Password: &a.d.password,
		ProxyButton:      a.proxyButton,
		OnRequestCode:    func(string) { a.requestCode() },
		OnVerifyCode:     func(string) { a.verifyCode() },
		OnSubmitPassword: func(string) { a.submitPassword() },
		OnBack: func() {
			logAction("login_back", "step", a.state.LoginStep)
			a.handler.OnLoginBack()
		},
	})
}

func (a *App) requestCode() {
	logAction("login_request_code", "phone", maskPhone(a.d.phone))
	a.handler.OnRequestCode(a.d.phone)
}

func (a *App) verifyCode() {
	logAction("login_verify_code") // 验证码绝不入日志
	a.handler.OnVerifyCode(a.d.code)
}

func (a *App) submitPassword() {
	logAction("login_2fa") // 密码绝不入日志
	a.handler.OnSubmitPassword(a.d.password)
}
