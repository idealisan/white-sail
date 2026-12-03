package ui

import (
	"github.com/egoist/mygo/ui"
)

// settings 渲染设置页（E），替换右侧消息区显示。所有改动通过回调上抛，
// 由上层写入 SQLite。
func (a *App) settings(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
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
			ui.Text(c, "使用代理").FontSize(13).TextColor(t.TextMuted)
			enabledSwitch := ui.Segmented(c, &a.d.proxyEnabledIndex, "off", "on").Width(120).Label("代理总开关")
			if enabledSwitch.Changed() {
				enabled := a.d.proxyEnabledIndex == 1
				logAction("proxy_enabled", "enabled", enabled)
				a.handler.OnProxyEnabled(enabled)
			}
			if len(a.state.Proxies) == 0 {
				ui.Text(c, "暂无代理配置").FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
			}
			for _, proxyEntry := range a.state.Proxies {
				proxyRow(c, proxyEntry, 320, func() {
					logAction("proxy_select", "proxy_id", proxyEntry.ID)
					a.handler.OnProxySelected(proxyEntry.ID)
					a.handler.OnEditProxy(proxyEntry.ID)
				})
			}
			if ui.Button(c, "添加代理").Width(160).Margin(6, 0, 0, 0).Clicked() {
				logAction("proxy_add")
				a.handler.OnAddProxy()
			}

			ui.Text(c, "关于").FontSize(15).FontWeight(600).TextColor(t.Text).Margin(18, 0, 0, 0)
			version := a.state.Version
			if version == "" {
				version = "v0.1.0"
			}
			ui.Text(c, "White Sail "+version+" · 基于 mygo 原生 UI").FontSize(12).TextColor(t.TextMuted)
		})
	})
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
