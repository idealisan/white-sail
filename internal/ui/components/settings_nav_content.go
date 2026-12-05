// 设置内容列的渲染入口：处理「分组主页 / 叶子子页 → 再一层选择页」的栈式导航。
//
// 导航状态由上层（App 的 SettingsNavState）持有，本文件只消费与回写：
//   - 分组主页：渲染分组组件；若栈里已有更深的选择页，则改为渲染栈顶页。
//   - 叶子子页：渲染叶子组件；同样在有更深页面时改为渲染栈顶页。
//   - 栈顶页（单选 / 多选 / 输入 / 说明 / 录制）自带「‹ 返回 + 标题」头，
//     此时外层不再额外画头，保证任何时刻只有一组返回按钮。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// settingsContentBody 渲染当前设置内容并处理导航栈。
func settingsContentBody(c *ui.Context, p SettingsContentProps) {
	subNav := p.Nav
	base := settingGroupProps(p)
	onChoice := base.OnPrivacyLevel
	// 单选页点选后同时同步给网络层（隐私可见范围等），本地设置照常写入。
	subNav.OnChoice = func(key, level string) {
		if onChoice != nil {
			onChoice(key, level)
		}
	}
	// 回写导航栈；测试或旧调用方可能没注入回调，nil 时安全跳过。
	commit := func(s SettingsNavState) {
		if p.OnNavChanged != nil {
			p.OnNavChanged(s)
		}
	}

	// 栈里有更深页面时：无论当前在分组主页还是叶子子页，都渲染栈顶页，
	// 头部由帧页自己的 settingsNavPageFrame 负责。
	if subNav.Depth > 0 {
		if state := settingsNavPageView(c, settingGroupPropsWithNav(base, &subNav), subNav.navTop()); state != nil {
			subNav = *state
		}
		commit(subNav)
		return
	}

	if p.SubPage == "" {
		// 分组主页：绑定导航，让入口行（如隐私可见范围规则）能压栈，
		// 并在帧末把压栈结果回写上层，否则点击后页面停住不跳转。
		renderSettingsSection(c, p, &subNav)
		commit(subNav)
		return
	}

	// 停留在叶子页本身（栈为空）：这里画唯一一组「返回 + 标题」头。
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Label("subpage-header").Children(func() {
		subPageBackButton(c, p.CloseSubPage)
		ui.Text(c, subPageTitle(p.SubPage)).FontSize(20).FontWeight(600).TextColor(t.Text)
	})
	SettingsSubPage(c, p.SubPage, settingGroupPropsWithNav(base, &subNav))
	commit(subNav)
}

// renderSettingsSection 按当前分节渲染分组主页；nav 是本次渲染要绑定给分组组件的
// 导航状态，入口行的压栈会写进它，由调用方在帧末回写。
func renderSettingsSection(c *ui.Context, p SettingsContentProps, nav *SettingsNavState) {
	t := c.Theme()
	ui.Text(c, SettingsTitle(p.Section)).FontSize(24).FontWeight(600).TextColor(t.Text)
	props := settingGroupPropsWithNav(settingGroupPropsFrom(p, nav), nav)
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
