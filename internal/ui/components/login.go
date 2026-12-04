package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// draft 返回草稿指针；nil 时退回一个局部空串，保证组件自身不会 panic。
// 跨帧的输入草稿一律由上层持有、经 props 传入（019 §8），组件内不留可变状态。
func draft(p *string) *string {
	if p == nil {
		return new(string)
	}
	return p
}

// draftValue 取草稿当前值（nil 指针按空串处理）。
func draftValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// CredentialsViewProps 是登录前「凭据页」（root 窗口 A，现 credentials）的 props。
type CredentialsViewProps struct {
	APIID, APIHash *string // 输入草稿指针，由上层持有
	Busy           bool
	Error          string
	ProxyButton    func(c *ui.Context) // 代理入口按钮渲染器（登录前共享入口，015）

	OnSubmitCredentials func(apiID, apiHash string)
	OnCancelCredentials func()
}

// CredentialsView 渲染凭据引导页：居中卡片 + api_id/api_hash 输入 + 底部按钮行。
func CredentialsView(c *ui.Context, p CredentialsViewProps) {
	t := c.Theme()
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(14).Padding(32).Children(func() {
		ui.Column(c).Width(560).Padding(28).Gap(10).Background(t.Surface).Radius(12).Border(1, t.Border).Children(func() {
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, "欢迎使用 White Sail").FontSize(22).FontWeight(600).TextColor(t.Text)
			})
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, "开始之前，需要填写你自己的 Telegram API 凭据").FontSize(14).TextColor(t.TextMuted)
			})
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, "可在 my.telegram.org → API Development Tools 申请").FontSize(12).TextColor(t.TextMuted)
			})

			ui.Text(c, "api_id").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
			ui.TextInput(c, draft(p.APIID)).Placeholder("1234567").Padding(10, 12).Label("api_id")

			ui.Text(c, "api_hash").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(6, 0, 0, 0)
			ui.TextInput(c, draft(p.APIHash)).Placeholder("0123456789abcdef...").Password().Padding(10, 12).Label("api_hash")

			ui.Text(c, "ⓘ 凭据仅保存在本机 SQLite，不会上传到任何服务器").FontSize(12).TextColor(t.TextMuted).Margin(12, 0, 0, 0)
			if p.Error != "" {
				ui.Text(c, p.Error).FontSize(13).TextColor(t.Danger).Margin(8, 0, 0, 0)
			}
			if p.Busy {
				ui.Text(c, "正在校验，请稍候...").FontSize(12).TextColor(t.TextMuted)
			}

			ui.Row(c).Justify(ui.End).Gap(10).Margin(16, 0, 0, 0).Children(func() {
				if p.ProxyButton != nil {
					p.ProxyButton(c)
				}
				if ui.Button(c, "取消").Disabled(p.Busy).Clicked() && p.OnCancelCredentials != nil {
					p.OnCancelCredentials()
				}
				next := ui.PrimaryButton(c, "下一步").Disabled(p.Busy)
				if next.Clicked() && p.OnSubmitCredentials != nil {
					p.OnSubmitCredentials(draftValue(p.APIID), draftValue(p.APIHash))
				}
			})
		})
	})
}

// LoginViewProps 是登录前「登录页」（root 窗口 B，现 login）的 props。
// 三步（手机号 / 验证码 / 密码）互斥，由 Step 决定当前步。
type LoginViewProps struct {
	Step     view.LoginStep
	CodeHint string // 验证码步的提示文案（009 渠道提示），空时用默认文案
	Busy     bool
	Error    string

	// 登录草稿指针，由上层持有（019 §8）；验证码 / 密码绝不进入 State 或日志。
	Phone, Code, Password *string

	ProxyButton func(c *ui.Context) // 代理入口按钮渲染器（登录前共享入口，015）

	OnRequestCode    func(phone string)
	OnVerifyCode     func(code string)
	OnSubmitPassword func(password string)
	OnBack           func()
}

// LoginView 渲染登录页：居中卡片，按 Step 渲染手机号 / 验证码 / 两步验证密码其中一步。
func LoginView(c *ui.Context, p LoginViewProps) {
	t := c.Theme()
	title, hint := "手机号", "请输入你的 Telegram 账号手机号。"
	switch p.Step {
	case view.LoginCode:
		title = "验证码"
		hint = p.CodeHint
		if hint == "" {
			hint = "验证码已发送，请查看你的 Telegram 客户端或短信。"
		}
	case view.LoginTwoFactor:
		title, hint = "两步验证", "该账号启用了两步验证，请输入密码。"
	}

	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(14).Padding(32).Children(func() {
		ui.Column(c).Width(460).Padding(28).Gap(10).Background(t.Surface).Radius(12).Border(1, t.Border).Children(func() {
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(22).FontWeight(600).TextColor(t.Text)
			})
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Text(c, hint).FontSize(14).TextColor(t.TextMuted)
			})

			switch p.Step {
			case view.LoginCode:
				ui.Text(c, "验证码").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, draft(p.Code)).Placeholder("1 2 3 4 5").Password().Padding(10, 12).Label("验证码")
				if in.Submitted() && !p.Busy && p.OnVerifyCode != nil {
					p.OnVerifyCode(draftValue(p.Code))
				}
			case view.LoginTwoFactor:
				ui.Text(c, "密码").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, draft(p.Password)).Placeholder("密码").Password().Padding(10, 12).Label("密码")
				if in.Submitted() && !p.Busy && p.OnSubmitPassword != nil {
					p.OnSubmitPassword(draftValue(p.Password))
				}
			default:
				ui.Text(c, "手机号").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, draft(p.Phone)).Placeholder("+86 138 0000 1234").Padding(10, 12).Label("手机号")
				if in.Submitted() && !p.Busy && p.OnRequestCode != nil {
					p.OnRequestCode(draftValue(p.Phone))
				}
			}

			if p.Error != "" {
				ui.Text(c, p.Error).FontSize(13).TextColor(t.Danger).Margin(8, 0, 0, 0)
			}
			if p.Busy {
				ui.Text(c, "正在与服务器验证，请稍候...").FontSize(12).TextColor(t.TextMuted)
			}

			ui.Row(c).Justify(ui.End).Gap(10).Margin(16, 0, 0, 0).Children(func() {
				if p.ProxyButton != nil {
					p.ProxyButton(c)
				}
				if ui.Button(c, "返回").Disabled(p.Busy).Clicked() && p.OnBack != nil {
					p.OnBack()
				}
				next := ui.PrimaryButton(c, "下一步").Disabled(p.Busy)
				if next.Clicked() {
					switch p.Step {
					case view.LoginCode:
						if p.OnVerifyCode != nil {
							p.OnVerifyCode(draftValue(p.Code))
						}
					case view.LoginTwoFactor:
						if p.OnSubmitPassword != nil {
							p.OnSubmitPassword(draftValue(p.Password))
						}
					default:
						if p.OnRequestCode != nil {
							p.OnRequestCode(draftValue(p.Phone))
						}
					}
				}
			})
		})
	})
}
