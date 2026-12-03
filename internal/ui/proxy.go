package ui

import (
	"github.com/egoist/mygo/ui"
)

// proxyButton 是凭据页 / 登录页的地球图标代理入口（用绘制的圆形代替 emoji）。
func (a *App) proxyButton(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Box(c).Size(18, 18).Radius(9).Border(1, t.TextMuted)
		if ui.Button(c, "Proxy").Clicked() {
			logAction("proxy_open")
			a.handler.OnProxyOpen()
		}
	})
}

// proxyPanel 是登录前 / 登录后共用的独立代理面板；有草稿时显示编辑表单。
func (a *App) proxyPanel(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(28, 32).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "网络代理").FontSize(20).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, "关闭").Clicked() {
				logAction("proxy_close")
				a.handler.OnProxyClose()
			}
		})
		if a.state.Error != "" {
			ui.Text(c, a.state.Error).FontSize(13).TextColor(t.Danger)
		}
		if a.state.ProxyEditing != nil {
			a.proxyEditForm(c)
			return
		}
		a.proxyListView(c)
	})
}

// proxyListView 显示总开关、单选列表和添加按钮。
func (a *App) proxyListView(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "使用代理").FontSize(13).TextColor(t.TextMuted)
	enabledSwitch := ui.Segmented(c, &a.d.proxyEnabledIndex, "off", "on").Label("代理总开关")
	if enabledSwitch.Changed() {
		enabled := a.d.proxyEnabledIndex == 1
		logAction("proxy_enabled", "enabled", enabled)
		a.handler.OnProxyEnabled(enabled)
	}
	if len(a.state.Proxies) == 0 {
		ui.Text(c, "暂无代理配置").FontSize(13).TextColor(t.TextMuted).Margin(12, 0, 0, 0)
	}
	for _, proxyEntry := range a.state.Proxies {
		proxyRow(c, proxyEntry, func() {
			logAction("proxy_select", "proxy_id", proxyEntry.ID)
			a.handler.OnProxySelected(proxyEntry.ID)
			a.handler.OnEditProxy(proxyEntry.ID)
		})
	}
	ui.Row(c).Gap(10).Margin(16, 0, 0, 0).Children(func() {
		if ui.PrimaryButton(c, "添加代理").Clicked() {
			logAction("proxy_add")
			a.handler.OnAddProxy()
		}
	})
}

func proxyRow(c *ui.Context, proxyEntry ProxyRow, onClick func()) {
	t := c.Theme()
	mark := "( )"
	if proxyEntry.Selected {
		mark = "(x)"
	}
	box := ui.Box(c).Padding(10, 12).Radius(8).Cursor(ui.CursorPointer).
		Background(func() ui.Color {
			if proxyEntry.Selected {
				return t.Accent
			}
			return t.Surface
		}())
	box.Children(func() {
		ui.Text(c, mark+"  "+proxyEntry.Addr+":"+proxyEntry.Port).FontSize(13).TextColor(t.Text)
	})
	if box.Clicked() {
		onClick()
	}
}

// proxyEditForm 显示单条代理的编辑表单。密码只在本地草稿里。
func (a *App) proxyEditForm(c *ui.Context) {
	t := c.Theme()
	typeSwitch := ui.Segmented(c, &a.d.proxyTypeIndex, "SOCKS5", "HTTP").Label("代理类型")
	if typeSwitch.Changed() {
		logAction("proxy_type_change", "index", a.d.proxyTypeIndex)
	}

	ui.Text(c, "地址").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(8, 0, 0, 0)
	ui.TextInput(c, &a.d.proxyAddr).Placeholder("127.0.0.1").Padding(8, 10).Label("代理地址")
	ui.Text(c, "端口").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(6, 0, 0, 0)
	ui.TextInput(c, &a.d.proxyPort).Placeholder("10808").Padding(8, 10).Label("代理端口")
	ui.Text(c, "用户名").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(6, 0, 0, 0)
	ui.TextInput(c, &a.d.proxyUser).Placeholder("可选").Padding(8, 10).Label("代理用户名")
	ui.Text(c, "密码").FontSize(13).FontWeight(600).TextColor(t.Text).Margin(6, 0, 0, 0)
	ui.TextInput(c, &a.d.proxyPass).Placeholder("可选").Password().Padding(8, 10).Label("代理密码")

	proxyEdit := a.state.ProxyEditing
	ui.Row(c).Gap(10).Margin(16, 0, 0, 0).Children(func() {
		if proxyEdit != nil && !proxyEdit.IsNew {
			if ui.Button(c, "删除").Clicked() {
				logAction("proxy_delete", "proxy_id", proxyEdit.ID)
				a.handler.OnDeleteProxy(proxyEdit.ID)
			}
		}
		if ui.Button(c, "取消").Clicked() {
			logAction("proxy_cancel")
			a.handler.OnProxyCancelEdit()
		}
		if ui.PrimaryButton(c, "保存").Clicked() {
			proxyID := ""
			if proxyEdit != nil {
				proxyID = proxyEdit.ID
			}
			proxyType := "socks5"
			if a.d.proxyTypeIndex == 1 {
				proxyType = "http"
			}
			// 代理密码绝不写入日志。
			logAction("proxy_save", "proxy_type", proxyType)
			a.handler.OnSaveProxy(proxyID, proxyType, a.d.proxyAddr, a.d.proxyPort, a.d.proxyUser, a.d.proxyPass)
		}
	})
}
