package ui

import (
	"github.com/egoist/mygo/ui"
)

// settingsPane 渲染第二列设置菜单；第三列只显示选中项的具体内容。
func (a *App) settingsPane(c *ui.Context, width float32) {
	t := c.Theme()
	section := a.currentSettingsSection()
	ui.Column(c).Width(width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(16, 18).Gap(3).Children(func() {
			ui.Text(c, "设置").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "选择要查看或修改的设置项").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Column(c).Padding(8, 8).Gap(2).Children(func() {
			a.settingsMenuItem(c, "账号", SettingsAccount, section)
			a.settingsMenuItem(c, "外观", SettingsAppearance, section)
			a.settingsMenuItem(c, "通知", SettingsNotifications, section)
			a.settingsMenuItem(c, "Telegram API 凭据", SettingsCredentials, section)
			a.settingsMenuItem(c, "网络代理", SettingsProxy, section)
			a.settingsMenuItem(c, "关于", SettingsAbout, section)
		})
	})
}

func (a *App) settingsMenuItem(c *ui.Context, label string, item, active SettingsSection) {
	t := c.Theme()
	selected := item == active
	row := ui.Box(c).Height(38).Padding(8, 12).Radius(8).Cursor(ui.CursorPointer).
		Label(label)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		textColor := t.Text
		if selected {
			textColor = t.AccentText
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(textColor)
	})
	if row.Clicked() {
		logAction("settings_section", "section", item)
		// 设置项只切换第三列内容，不改变左侧导航选中态（AC-32）。
		a.handler.OnSettingsSection(item)
		// 窄屏下第三列作为覆盖页滑入（013）。
		if a.d.mode == modeNarrow {
			a.d.stackContent = true
		}
	}
}

func (a *App) currentSettingsSection() SettingsSection {
	switch a.state.SettingsSection {
	case SettingsAppearance, SettingsNotifications, SettingsCredentials,
		SettingsProxy, SettingsAbout:
		return a.state.SettingsSection
	default:
		return SettingsAccount
	}
}

// settingsContent 渲染第三列：当前设置项的详细内容。
// stacked 为 true 时是窄屏覆盖页，顶部显示返回箭头（AC-39）。
func (a *App) settingsContent(c *ui.Context, stacked bool) {
	t := c.Theme()
	section := a.currentSettingsSection()
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		ui.Column(c).Fill().Padding(28, 32).Gap(12).Children(func() {
			if stacked {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					a.stackBackButton(c, "返回设置", "content")
				})
			}
			ui.Text(c, settingsTitle(section)).FontSize(20).FontWeight(600).TextColor(t.Text)

			switch section {
			case SettingsAppearance:
				a.settingsAppearance(c)
			case SettingsNotifications:
				a.settingsNotifications(c)
			case SettingsCredentials:
				a.settingsCredentials(c)
			case SettingsProxy:
				a.settingsProxy(c)
			case SettingsAbout:
				a.settingsAbout(c)
			default:
				a.settingsAccount(c)
			}
		})
	})
}

func settingsTitle(section SettingsSection) string {
	switch section {
	case SettingsAppearance:
		return "外观"
	case SettingsNotifications:
		return "通知"
	case SettingsCredentials:
		return "Telegram API 凭据"
	case SettingsProxy:
		return "网络代理"
	case SettingsAbout:
		return "关于"
	default:
		return "账号"
	}
}

func (a *App) settingsAccount(c *ui.Context) {
	settingRow(c, "手机号", a.state.Account.Phone)
	settingRow(c, "用户名", a.state.Account.Username)
	if ui.Button(c, "退出登录").Margin(6, 0, 0, 0).Clicked() {
		logAction("settings_logout")
		a.handler.OnLogout()
	}
}

func (a *App) settingsAppearance(c *ui.Context) {
	t := c.Theme()
	settingRow(c, "主题", "跟随系统")
	ui.Text(c, "浅色 / 深色外观由系统设置决定。").
		FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
}

func (a *App) settingsNotifications(c *ui.Context) {
	notify := a.state.NotificationsEnabled
	ui.Checkbox(c, &notify, "允许新消息系统通知").OnChange(func() {
		logAction("settings_notifications", "enabled", notify)
		a.handler.OnNotificationsChanged(notify)
	})
}

func (a *App) settingsCredentials(c *ui.Context) {
	settingRowWithEdit(c, "api_id", a.state.APIID, func() {
		logAction("settings_edit_credentials", "field", "api_id")
		a.handler.OnEditCredentials()
	})
	settingRowWithEdit(c, "api_hash", a.state.APIHash, func() {
		logAction("settings_edit_credentials", "field", "api_hash")
		a.handler.OnEditCredentials()
	})
}

func (a *App) settingsProxy(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "使用代理").FontSize(13).TextColor(t.TextMuted)
	enabledSwitch := ui.Switch(c, &a.d.proxyEnabled).Label("使用代理")
	if enabledSwitch.Changed() {
		enabled := a.d.proxyEnabled
		logAction("proxy_enabled", "enabled", enabled)
		a.handler.OnProxyEnabled(enabled)
	}
	if len(a.state.Proxies) == 0 {
		ui.Text(c, "暂无代理配置").FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
	}
	for _, proxyEntry := range a.state.Proxies {
		proxyRow(c, proxyEntry, 360, func() {
			logAction("proxy_select", "proxy_id", proxyEntry.ID)
			a.handler.OnProxySelected(proxyEntry.ID)
			a.handler.OnEditProxy(proxyEntry.ID)
		})
	}
	if ui.Button(c, "添加代理").Width(160).Margin(6, 0, 0, 0).Clicked() {
		logAction("proxy_add")
		a.handler.OnAddProxy()
	}
}

func (a *App) settingsAbout(c *ui.Context) {
	t := c.Theme()
	version := a.state.Version
	if version == "" {
		version = "v0.1.0"
	}
	ui.Text(c, "White Sail "+version).FontSize(13).TextColor(t.Text)
	ui.Text(c, "基于 mygo 原生 UI；设置与缓存仅保存在本机 SQLite。").
		FontSize(12).TextColor(t.TextMuted).Margin(6, 0, 0, 0)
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
