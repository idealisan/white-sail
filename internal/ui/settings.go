package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// settings 渲染设置页（E），替换右侧消息区显示。所有改动通过回调上抛，
// 由上层写入 SQLite。
func (a *App) settings(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(28, 32).Gap(12).Children(func() {
		ui.Text(c, "设置").FontSize(20).FontWeight(600).TextColor(t.Text)

		ui.Text(c, "账号").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(12, 0, 0, 0)
		settingRow(c, "手机号", a.state.Account.Phone)
		settingRow(c, "用户名", a.state.Account.Username)
		if ui.Button(c, "退出登录").Margin(6, 0, 0, 0).Clicked() {
			logAction("settings_logout")
			a.handler.OnLogout()
		}

		ui.Text(c, "外观").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
		ui.Text(c, "主题").FontSize(13).TextColor(t.TextMuted)
		theme := a.state.Theme
		ui.Row(c).Gap(24).Children(func() {
			ui.Radio(c, &theme, ThemeLight, "浅色").OnChange(func() {
				logAction("settings_theme", "theme", theme)
				a.handler.OnThemeChanged(theme)
			})
			ui.Radio(c, &theme, ThemeDark, "深色").OnChange(func() {
				logAction("settings_theme", "theme", theme)
				a.handler.OnThemeChanged(theme)
			})
		})

		ui.Text(c, "通知").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
		notify := a.state.NotificationsEnabled
		ui.Checkbox(c, &notify, "允许新消息系统通知").OnChange(func() {
			logAction("settings_notifications", "enabled", notify)
			a.handler.OnNotificationsChanged(notify)
		})

		ui.Text(c, "Telegram API 凭据").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
		settingRowWithEdit(c, "api_id", a.state.APIID, func() {
			logAction("settings_edit_credentials", "field", "api_id")
			a.handler.OnEditCredentials()
		})
		settingRowWithEdit(c, "api_hash", a.state.APIHash, func() {
			logAction("settings_edit_credentials", "field", "api_hash")
			a.handler.OnEditCredentials()
		})

		ui.Text(c, "网络代理").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
		ui.Text(c, "类型").FontSize(13).TextColor(t.TextMuted)
		ui.Segmented(c, &a.d.proxyIndex, "不使用", "SOCKS5", "HTTP").Label("代理类型")
		ui.Row(c).Gap(16).Children(func() {
			ui.Text(c, "地址").FontSize(13).TextColor(t.TextMuted).Width(90)
			ui.TextInput(c, &a.d.proxyAddr).Placeholder("127.0.0.1:10808").Grow(1).Label("代理地址")
		})
		ui.Row(c).Gap(16).Children(func() {
			ui.Text(c, "用户名").FontSize(13).TextColor(t.TextMuted).Width(90)
			ui.TextInput(c, &a.d.proxyUser).Placeholder("可选").Grow(1).Label("代理用户名")
		})
		ui.Row(c).Gap(16).Children(func() {
			ui.Text(c, "密码").FontSize(13).TextColor(t.TextMuted).Width(90)
			ui.TextInput(c, &a.d.proxyPass).Password().Placeholder("可选").Grow(1).Label("代理密码")
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.PrimaryButton(c, "保存代理设置").Clicked() {
				a.saveProxy()
			}
			ui.Text(c, "重启应用后生效").FontSize(12).TextColor(t.TextMuted)
		})

		ui.Text(c, "关于").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
		version := a.state.Version
		if version == "" {
			version = "v0.1.0"
		}
		ui.Text(c, "White Sail "+version+" · 基于 mygo 原生 UI").FontSize(12).TextColor(t.TextMuted)
	})
}

// proxyTypes 与 Segmented 的三个选项一一对应。
var proxyTypes = []string{"none", "socks5", "http"}

func proxyTypeIndex(t string) int {
	for i, v := range proxyTypes {
		if v == t {
			return i
		}
	}
	return 0
}

func proxyTypeFromIndex(i int) string {
	if i >= 0 && i < len(proxyTypes) {
		return proxyTypes[i]
	}
	return "none"
}

// saveProxy 把代理输入（含只存在于草稿里的密码）一次性抛给上层。
// 日志只记类型与地址，用户名只记长度，绝不记密码（AC-22）。
func (a *App) saveProxy() {
	typ := proxyTypeFromIndex(a.d.proxyIndex)
	logAction("settings_proxy_save",
		"proxy_type", typ, "proxy_addr", maskProxyAddr(a.d.proxyAddr),
		"proxy_user_len", len(a.d.proxyUser))
	a.d.proxyType = typ
	a.handler.OnProxyChanged(typ, a.d.proxyAddr, a.d.proxyUser, a.d.proxyPass)
}

// maskProxyAddr 去掉可能混入地址的用户信息，日志里只留 host:port。
func maskProxyAddr(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return addr[i+1:]
	}
	return addr
}

func settingRow(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, value).FontSize(13).TextColor(t.Text)
	})
}

func settingRowWithEdit(c *ui.Context, label, value string, onEdit func()) {
	t := c.Theme()
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, value).FontSize(13).TextColor(t.Text).Grow(1)
		if ui.Button(c, "修改").Clicked() {
			onEdit()
		}
	})
}
