package ui

import (
	"github.com/egoist/mygo/ui"
)

// credentials 是首次启动 / 修改凭据时的引导页（A1、A2）。
func (a *App) credentials(c *ui.Context) {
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
			ui.TextInput(c, &a.d.apiID).Placeholder("1234567").Padding(10, 12).Label("api_id")

			ui.Text(c, "api_hash").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(6, 0, 0, 0)
			ui.TextInput(c, &a.d.apiHash).Placeholder("0123456789abcdef...").Password().Padding(10, 12).Label("api_hash")

			ui.Text(c, "ⓘ 凭据仅保存在本机 SQLite，不会上传到任何服务器").FontSize(12).TextColor(t.TextMuted).Margin(12, 0, 0, 0)
			if a.state.Error != "" {
				ui.Text(c, a.state.Error).FontSize(13).TextColor(t.Danger).Margin(8, 0, 0, 0)
			}
			if a.state.Busy {
				ui.Text(c, "正在校验，请稍候...").FontSize(12).TextColor(t.TextMuted)
			}

			ui.Row(c).Justify(ui.End).Gap(10).Margin(16, 0, 0, 0).Children(func() {
				a.proxyButton(c)
				if ui.Button(c, "取消").Disabled(a.state.Busy).Clicked() {
					logAction("credentials_cancel")
					a.handler.OnCancelCredentials()
				}
				next := ui.PrimaryButton(c, "下一步").Disabled(a.state.Busy)
				if next.Clicked() {
					// api_hash / 验证码 / 密码绝不写入日志。
					logAction("credentials_submit", "api_id_len", len(a.d.apiID))
					a.handler.OnSubmitCredentials(a.d.apiID, a.d.apiHash)
				}
			})
		})
	})
}

// login 覆盖手机号、验证码、2FA 与忙碌态（B1~B4）。
func (a *App) login(c *ui.Context) {
	t := c.Theme()
	title, hint := "手机号", "请输入你的 Telegram 账号手机号。"
	switch a.state.LoginStep {
	case LoginCode:
		title = "验证码"
		hint = a.state.CodeHint
		if hint == "" {
			hint = "验证码已发送，请查看你的 Telegram 客户端或短信。"
		}
	case LoginTwoFactor:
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

			switch a.state.LoginStep {
			case LoginCode:
				ui.Text(c, "验证码").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, &a.d.code).Placeholder("1 2 3 4 5").Password().Padding(10, 12).Label("验证码")
				if in.Submitted() && !a.state.Busy {
					a.verifyCode()
				}
			case LoginTwoFactor:
				ui.Text(c, "密码").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, &a.d.password).Placeholder("密码").Password().Padding(10, 12).Label("密码")
				if in.Submitted() && !a.state.Busy {
					a.submitPassword()
				}
			default:
				ui.Text(c, "手机号").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(14, 0, 0, 0)
				in := ui.TextInput(c, &a.d.phone).Placeholder("+86 138 0000 1234").Padding(10, 12).Label("手机号")
				if in.Submitted() && !a.state.Busy {
					a.requestCode()
				}
			}

			if a.state.Error != "" {
				ui.Text(c, a.state.Error).FontSize(13).TextColor(t.Danger).Margin(8, 0, 0, 0)
			}
			if a.state.Busy {
				ui.Text(c, "正在与服务器验证，请稍候...").FontSize(12).TextColor(t.TextMuted)
			}

			ui.Row(c).Justify(ui.End).Gap(10).Margin(16, 0, 0, 0).Children(func() {
				a.proxyButton(c)
				if ui.Button(c, "返回").Disabled(a.state.Busy).Clicked() {
					logAction("login_back", "step", a.state.LoginStep)
					a.handler.OnLoginBack()
				}
				next := ui.PrimaryButton(c, "下一步").Disabled(a.state.Busy)
				if next.Clicked() {
					switch a.state.LoginStep {
					case LoginCode:
						a.verifyCode()
					case LoginTwoFactor:
						a.submitPassword()
					default:
						a.requestCode()
					}
				}
			})
		})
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
