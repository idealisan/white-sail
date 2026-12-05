// 设置内容列的渲染入口：处理「分组主页 → 叶子子页 → 再一层选择页」的栈式导航。
//
// 导航状态由上层（App 的 SettingsNavState）持有，本文件只消费与回写：
//   - 分组主页：直接渲染分组组件。
//   - 叶子子页：渲染叶子组件；叶子里的入口行会把更深一层的页面压进 nav。
//     若 nav 里已经有更深页面，则渲染最上层那一页（它自带「‹ 返回」标题）。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// settingsContentBody 渲染当前设置内容并处理导航栈。
func settingsContentBody(c *ui.Context, p SettingsContentProps) {
	if p.SubPage == "" {
		renderSettingsSection(c, p)
		return
	}
	subNav := p.Nav
	base := settingGroupProps(p)
	onChoice := base.OnPrivacyLevel
	// 单选页点选后同时同步给网络层（隐私可见范围等），本地设置照常写入。
	subNav.OnChoice = func(key, level string) {
		if onChoice != nil {
			onChoice(key, level)
		}
	}
	if renderSubPageWithNav(c, p.SubPage, &subNav, base) {
		p.OnNavChanged(subNav)
	}
}

// renderSubPageWithNav 渲染叶子子页或（若已压栈）更上层的选择页。
// 返回导航状态是否可能发生变化（需要写回上层）。
func renderSubPageWithNav(c *ui.Context, subID string, nav *SettingsNavState, base SettingGroupProps) bool {
	if nav.Depth > 0 {
		frame := nav.navTop()
		if state := settingsNavPageView(c, settingGroupPropsWithNav(base, nav), frame); state != nil {
			*nav = *state
		}
		return true
	}
	SettingsSubPage(c, subID, settingGroupPropsWithNav(base, nav))
	return true
}

// renderSettingsSection 按当前分节渲染分组主页。
func renderSettingsSection(c *ui.Context, p SettingsContentProps) {
	t := c.Theme()
	ui.Text(c, SettingsTitle(p.Section)).FontSize(24).FontWeight(600).TextColor(t.Text)
	props := settingGroupProps(p)
	switch p.Section {
	case view.SettingsAppearance:
		AppearanceSection(c, AppearanceSectionProps{
			Theme: p.Theme, OnChanged: p.OnThemeChanged,
		})
	case view.SettingsNotifications:
		NotificationsGroupSection(c, props)
	case view.SettingsCredentials:
		CredentialsSection(c, CredentialsSectionProps{
			APIID: p.APIID, APIHash: p.APIHash, OnEdit: p.OnEditCredentials,
			OnSave: p.OnSaveCredential,
		})
	case view.SettingsProxy:
		SettingsProxySection(c, p.ProxySection)
	case view.SettingsPrivacy:
		PrivacyGroupSection(c, props)
	case view.SettingsChat:
		ChatGroupSection(c, props)
	case view.SettingsFolders:
		FoldersGroupSection(c, props)
	case view.SettingsAdvanced:
		AdvancedGroupSection(c, props)
	case view.SettingsDevices:
		DevicesGroupSection(c, props)
	case view.SettingsPower:
		PowerGroupSection(c, props)
	case view.SettingsAbout:
		AboutSection(c, AboutSectionProps{Version: p.Version})
	default:
		AccountSection(c, AccountSectionProps{
			Phone: p.AccountPhone, PhoneFull: p.AccountPhoneFull,
			Username: p.AccountUsername, DisplayName: p.AccountDisplayName,
			ShowPhone: p.ShowPhone, OnTogglePhone: p.OnTogglePhone,
			OnLogout: p.OnLogout,
		})
	}
}
