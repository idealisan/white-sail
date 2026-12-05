package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// 本文件从 019 §5 起只做「接线」：渲染逻辑搬到 internal/ui/components 的纯函数组件，
// 这里的 App 方法保留为薄包装器，负责从 State/草稿组装 props、把 OnXxx 回调接到
// handler 与日志（像素行为不变）。

// onSettingsSectionSelect 点击设置菜单项：只切换第三列内容，不改变左侧导航选中态（AC-32）；
// 窄屏下第三列作为覆盖页滑入（013）。
func (a *App) onSettingsSectionSelect(item SettingsSection) {
	logAction("settings_section", "section", item)
	a.handler.OnSettingsSection(item)
	// 切换分组时清空子页面导航栈，避免上一个分组残留的选择页影响新分组。
	a.settingsNav = components.SettingsNavState{}
	if a.d.mode == modeNarrow {
		a.d.stackContent = true
	}
}

// settingsPane 渲染第二列设置菜单；第三列只显示选中项的具体内容。
func (a *App) settingsPane(c *ui.Context, width float32) {
	components.SettingsPanel(c, components.SettingsPanelProps{
		Width:    width,
		Section:  a.currentSettingsSection(),
		OnSelect: a.onSettingsSectionSelect,
	})
}

func (a *App) settingsMenuItem(c *ui.Context, label string, item, active SettingsSection) {
	components.SettingsMenuItem(c, components.SettingsMenuItemProps{
		Label: label, Item: item, Active: active,
		OnSelect: a.onSettingsSectionSelect,
	})
}

func (a *App) currentSettingsSection() SettingsSection {
	switch a.state.SettingsSection {
	case SettingsAppearance, SettingsNotifications, SettingsCredentials,
		SettingsProxy, SettingsAbout, SettingsPrivacy, SettingsChat,
		SettingsFolders, SettingsAdvanced, SettingsDevices, SettingsPower:
		return a.state.SettingsSection
	default:
		return SettingsAccount
	}
}

// settingsContent 渲染第三列：当前设置项的详细内容。
// stacked 为 true 时是窄屏覆盖页，顶部显示返回箭头（AC-39）。
func (a *App) settingsContent(c *ui.Context, stacked bool) {
	s := a.state
	components.SettingsContent(c, components.SettingsContentProps{
		Section:    a.currentSettingsSection(),
		Stacked:    stacked,
		BackButton: func(c *ui.Context) { a.stackBackButton(c, "返回设置", "content") },
		SubPage:    a.state.SettingsSubPage,
		CloseSubPage: func() {
			logAction("settings_subpage_close")
			a.settingsNav = components.SettingsNavState{}
			a.handler.OnCloseSettingsSubPage()
		},
		OpenSubPage: func(id string) {
			logAction("settings_subpage_open", "id", id)
			// 进入新的叶子子页时从分组层开始，清空上次残留的选择页。
			a.settingsNav = components.SettingsNavState{}
			a.handler.OnOpenSettingsSubPage(id)
		},
		// 子页面内的导航栈（选择 / 输入 / 说明 / 录制页）。上层在渲染帧结束后
		// 回写，返回叶子子页或切换分组时清空。
		Nav:          a.settingsNav,
		OnNavChanged: func(state components.SettingsNavState) { a.settingsNav = state },

		Account: s.AccountSettings,
		OnPrivacyLevel: func(key, level string) {
			logAction("settings_privacy_level", "key", key, "level", level)
			a.handler.OnPrivacyLevelChanged(key, level)
		},
		OnPrivacyRefresh: func() {
			logAction("settings_privacy_refresh")
			a.handler.OnPrivacyRefresh()
		},
		OnSessionsRefresh: func() {
			logAction("settings_sessions_refresh")
			a.handler.OnSessionsRefresh()
		},
		OnTerminateSession: func(hash int64) {
			logAction("settings_terminate_session", "all", hash == 0)
			a.handler.OnTerminateSession(hash)
		},
		OnSetCloudPassword: func(newPassword, oldPassword, hint string) {
			logAction("settings_cloud_password", "new_len", len(newPassword))
			a.handler.OnSetCloudPassword(newPassword, oldPassword, hint)
		},
		OnSetSensitive: func(enabled bool) {
			logAction("settings_sensitive", "enabled", enabled)
			a.handler.OnSetSensitiveContent(enabled)
		},
		OnSavePasscode: func(secret string) {
			logAction("settings_save_passcode", "len", len(secret))
			a.handler.OnSaveLocalPasscode(secret)
		},
		OnVerifyPasscode: a.handler.OnVerifyLocalPasscode,
		OnDisablePasscode: func() {
			logAction("settings_disable_passcode")
			a.handler.OnDisableLocalPasscode()
		},
		OnOpenAudioSettings: func() {
			logAction("settings_open_audio")
			a.handler.OnOpenSystemAudioSettings()
		},
		OnOpenNotifySettings: func() {
			logAction("settings_open_notify")
			a.handler.OnOpenNotificationsSettings()
		},
		OnTestNotification: func() {
			logAction("settings_test_notification")
			a.handler.OnTestNotification()
		},
		OnOpenDownloadPath: func(path string) {
			logAction("settings_open_download_path")
			a.handler.OnOpenDownloadPath(path)
		},

		AccountPhone: s.Account.Phone, AccountPhoneFull: s.Account.PhoneFull,
		AccountUsername: s.Account.Username, AccountDisplayName: s.Account.DisplayName,
		ShowPhone: a.d.showPhone,
		OnTogglePhone: func() {
			a.d.showPhone = !a.d.showPhone
			logAction("settings_phone_visibility", "visible", a.d.showPhone)
		},
		OnLogout: func() {
			logAction("settings_logout")
			a.handler.OnLogout()
		},

		NotificationsEnabled: s.NotificationsEnabled,
		OnNotificationsChanged: func(enabled bool) {
			logAction("settings_notifications", "enabled", enabled)
			a.handler.OnNotificationsChanged(enabled)
		},

		Theme: s.Theme,
		OnThemeChanged: func(theme ThemeMode) {
			logAction("settings_theme", "theme", theme)
			a.handler.OnThemeChanged(theme)
		},

		APIID: s.APIID, APIHash: s.APIHash,
		OnEditCredentials: func(field string) {
			logAction("settings_edit_credentials", "field", field)
			a.handler.OnEditCredentials()
		},
		OnSaveCredential: func(field, value string) {
			logAction("settings_save_credential", "field", field)
			a.handler.OnSaveCredential(field, value)
		},

		// 代理区与登录前面板共用同一套 proxySection（015 AC-44），这里只包装。
		ProxySection: a.proxySection,

		Version: s.Version,
	})
}

func settingsTitle(section SettingsSection) string {
	return components.SettingsTitle(section)
}

func (a *App) settingsAccount(c *ui.Context) {
	components.AccountSection(c, components.AccountSectionProps{
		Phone: a.state.Account.Phone, PhoneFull: a.state.Account.PhoneFull,
		Username: a.state.Account.Username, DisplayName: a.state.Account.DisplayName,
		ShowPhone: a.d.showPhone,
		OnTogglePhone: func() {
			a.d.showPhone = !a.d.showPhone
			logAction("settings_phone_visibility", "visible", a.d.showPhone)
		},
		OnLogout: func() {
			logAction("settings_logout")
			a.handler.OnLogout()
		},
	})
}

func (a *App) settingsAppearance(c *ui.Context) {
	components.AppearanceSection(c, components.AppearanceSectionProps{
		Theme: a.state.Theme,
		OnChanged: func(theme ThemeMode) {
			logAction("settings_theme", "theme", theme)
			a.handler.OnThemeChanged(theme)
		},
	})
}

func (a *App) settingsNotifications(c *ui.Context) {
	components.NotificationsSection(c, components.NotificationsSectionProps{
		Enabled: a.state.NotificationsEnabled,
		OnChanged: func(enabled bool) {
			logAction("settings_notifications", "enabled", enabled)
			a.handler.OnNotificationsChanged(enabled)
		},
	})
}

func (a *App) settingsCredentials(c *ui.Context) {
	components.CredentialsSection(c, components.CredentialsSectionProps{
		APIID: a.state.APIID, APIHash: a.state.APIHash,
		OnEdit: func(field string) {
			logAction("settings_edit_credentials", "field", field)
			a.handler.OnEditCredentials()
		},
		OnSave: func(field, value string) {
			logAction("settings_save_credential", "field", field)
			a.handler.OnSaveCredential(field, value)
		},
	})
}

// settingsProxy 渲染设置 → 网络代理第三列（015 AC-44）：与登录前面板共用同一套 proxySection，
// 保证两个入口的列表 / 编辑双视图表现完全一致。
func (a *App) settingsProxy(c *ui.Context) {
	components.SettingsProxySection(c, a.proxySection)
}

func (a *App) settingsAbout(c *ui.Context) {
	components.AboutSection(c, components.AboutSectionProps{Version: a.state.Version})
}

func settingRow(c *ui.Context, label, value string) {
	components.SettingRow(c, components.SettingRowProps{Label: label, Value: value})
}

func settingRowWithEdit(c *ui.Context, label, value string, onEdit func()) {
	components.SettingRow(c, components.SettingRowProps{Label: label, Value: value, OnEdit: onEdit})
}
