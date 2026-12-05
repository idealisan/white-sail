// 隐私与安全分组组件（docs/033 第②节，docs/034 团队 A）。
//
// 按 Telegram Desktop 的隐私与安全设置结构分卡片渲染：安全区（2FA、TTL、
// 本地密码、屏蔽用户、会话等）、隐私区（各可见性规则）、其它与自毁账号，
// 以及屏蔽用户/会话/网站/TTL/密码等子区块。
// 所有设置项经 SettingGroupProps 的 Get/Set 读写（持久化由骨架完成）。
package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 隐私与安全分组的 key 常量（docs/034：小写下划线 + privacy_ 前缀）。
const (
	keyPrivacy2FA          = "privacy_2fa"
	keyPrivacyTTL          = "privacy_ttl"
	keyPrivacyTTLValue     = "privacy_ttl_value"
	keyPrivacyTTLCustom    = "privacy_ttl_custom"
	keyPrivacyApplyTTL     = "privacy_apply_ttl"
	keyPrivacyPasscode     = "privacy_local_passcode"
	keyPrivacyLockTime     = "privacy_lock_time"
	keyPrivacyPasskeys     = "privacy_passkeys"
	keyPrivacyLoginEmail   = "privacy_login_email"
	keyPrivacyEmailHint    = "privacy_email_hint"
	keyPrivacyBlocked      = "privacy_blocked"
	keyPrivacyWebsites     = "privacy_websites"
	keyPrivacySessions     = "privacy_sessions"
	keyPrivacyCurrent      = "privacy_current_session"
	keyPrivacyTerminate    = "privacy_terminate_all"
	keyPrivacyIncomplete   = "privacy_incomplete_sessions"
	keyPrivacyOther        = "privacy_other_sessions"
	keyPrivacyAutoEnd      = "privacy_auto_end"
	keyPrivacyUnknownMute  = "privacy_unknown_mute"
	keyPrivacyPayments     = "privacy_clear_payments"
	keyPrivacyFileExt      = "privacy_file_extensions"
	keyPrivacyTopPeers     = "privacy_top_peers"
	keyPrivacySelfDestruct = "privacy_self_destruct"
)

// privacyOption 是枚举选项：value 写入设置，label 用于界面显示。
type privacyOption struct {
	value string
	label string
}

// privacyLabels 把选项转成界面文字。
func privacyLabels(opts []privacyOption) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o.label)
	}
	return out
}

// privacyBoolItem 渲染带分组前缀 Label 的开关条目。
func privacyBoolItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "privacy-item-" + name,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("privacy-switch-" + name).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// privacyEnumItem 渲染枚举选择条目：≤4 项用 Segmented，>4 项用 Select。
func privacyEnumItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name, def string, opts []privacyOption) {
	if len(opts) == 0 {
		return
	}
	cur := 0
	actual := p.Get(key, def)
	for i, o := range opts {
		if o.value == actual {
			cur = i
			break
		}
	}
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "privacy-item-" + name,
		Control: func(c *ui.Context) {
			if len(opts) <= 4 {
				if ui.Segmented(c, &cur, privacyLabels(opts)...).Label("privacy-choice-" + name).Changed() {
					p.Set(key, opts[clampIndex(cur, len(opts))].value)
				}
				return
			}
			selected := opts[clampIndex(cur, len(opts))].label
			if ui.Select(c, &selected, privacyLabels(opts)).Label("privacy-choice-" + name).Changed() {
				for i, o := range opts {
					if o.label == selected {
						cur = i
						p.Set(key, o.value)
						break
					}
				}
			}
		},
	})
}

// privacyInputItem 渲染文本输入条目：Label 带分组前缀，变化经 Set 上抛。
// 注意：不写入任何真实用户隐私值（如密码、手机号原文），这里只放可公开的配置文本。
func privacyInputItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name, def, placeholder string) {
	value := p.Get(key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "privacy-item-" + name,
		Control: func(c *ui.Context) {
			if ui.TextInput(c, &value).Placeholder(placeholder).Width(200).
				Label("privacy-input-" + name).Changed() {
				p.Set(key, value)
			}
		},
	})
}

// privacyEntry 渲染入口行：点击给出明确说明（需联网/后台数据的功能暂不提供）。
func privacyEntry(c *ui.Context, p SettingGroupProps, key, name, title, subtitle, trailing string) {
	InfoEntry(c, "privacy-"+name, title, subtitle, trailing+" ›", title,
		"该功能需要联网并读取账号数据，本客户端暂未接入。")
}

// privacyOpenSubPageEntry 渲染子页面入口行：点击调用 p.OpenSubPage(id) 打开叶子子页面。
func privacyOpenSubPageEntry(c *ui.Context, p SettingGroupProps, id, name, title, subtitle, trailing string) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "privacy-entry-" + name,
		Trailing: trailing + " ›",
		OnClick:  func() { p.OpenSubPage(id) },
	})
}

// PrivacyGroupSection 渲染「隐私与安全」分组（docs/033 第②节）。
// 安全区的 7 个叶子（屏蔽用户/网站/会话/TTL/Passkeys/云密码/本地密码）
// 改为子页面入口，不再在本分组内联渲染子区块。
func PrivacyGroupSection(c *ui.Context, p SettingGroupProps) {
	privacySecurityCard(c, p)
	privacyVisibilityCard(c, p)
	privacyOtherCard(c, p)
	privacySelfDestructCard(c, p)
}

// privacyVisibilityOptions 是统一隐私规则：所有人 / 联系人 / 无人。
func privacyVisibilityOptions() []privacyOption {
	return []privacyOption{
		{value: "all", label: "所有人"},
		{value: "contacts", label: "联系人"},
		{value: "none", label: "无人"},
	}
}

// privacySecurityCard 安全区：2FA 入口、TTL、本地密码、Passkeys、登录邮箱、
// 屏蔽用户、已登录网站、活跃会话。
func privacySecurityCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyOpenSubPageEntry(c, p, subPrivacyCloudPass, "2fa", "两步验证密码", "为账号增加一层云密码保护", "设置")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacyTTL, "ttl", "自动删除消息", "设置默认的历史保留时间", "关闭")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacyLocalPass, "local-passcode", "本地密码锁", "锁定本机应用", "关闭")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacyPasskeys, "passkeys", "通行密钥", "使用生物识别登录", "管理")
		settingsCardDivider(c, 150)
		privacyEntry(c, p, keyPrivacyLoginEmail, "login-email", "登录邮箱", "用于接收登录验证码", "未设置")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacyBlocked, "blocked", "屏蔽的用户", "查看与管理屏蔽列表", "0")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacyWebsites, "websites", "已登录的网站", "查看已授权机器人与网站", "0")
		settingsCardDivider(c, 150)
		privacyOpenSubPageEntry(c, p, subPrivacySessions, "sessions", "活跃会话", "查看已登录设备", "0")
	})
	HintSetting(c, "会话列表每 24 小时自动刷新。")
}

// privacyVisibilityCard 隐私区：每项规则都是 所有人 / 联系人 / 无人。
func privacyVisibilityCard(c *ui.Context, p SettingGroupProps) {
	items := []struct {
		name, title, subtitle, key, def string
	}{
		{name: "phone", title: "电话号码", subtitle: "谁可以看到我的手机号", key: "privacy_phone", def: "contacts"},
		{name: "last-seen", title: "上次在线时间", subtitle: "谁可以看到我的在线状态", key: "privacy_last_seen", def: "contacts"},
		{name: "photo", title: "个人头像", subtitle: "谁可以看到我的头像", key: "privacy_photo", def: "all"},
		{name: "forwards", title: "转发消息", subtitle: "谁可以通过转发找到我", key: "privacy_forwards", def: "contacts"},
		{name: "calls", title: "通话", subtitle: "谁可以给我拨打语音通话", key: "privacy_calls", def: "contacts"},
		{name: "voices", title: "语音消息", subtitle: "谁可以给我发送语音消息", key: "privacy_voices", def: "contacts"},
		{name: "new-chats", title: "新用户消息", subtitle: "谁可以发起新聊天", key: "privacy_new_chats", def: "all"},
		{name: "birthday", title: "生日", subtitle: "谁可以看到我的生日", key: "privacy_birthday", def: "contacts"},
		{name: "gifts", title: "礼物自动保存", subtitle: "谁发送的礼物自动保存到媒体", key: "privacy_gifts", def: "all"},
		{name: "bio", title: "简介", subtitle: "谁可以看到我的个人简介", key: "privacy_bio", def: "all"},
		{name: "saved-music", title: "收藏的音乐", subtitle: "谁可以看到我收藏的音乐", key: "privacy_saved_music", def: "contacts"},
		{name: "groups", title: "群组邀请", subtitle: "谁可以邀请我加入群组", key: "privacy_groups_invites", def: "contacts"},
	}
	// 每项规则用「条目 + 选择弹层」呈现：点击打开选择，选中即生效并关闭，
	// 比裸 Segmented 即时写多一步明确交互（对照原版 EditPrivacyBox 的规则选择）。
	labels := []string{"所有人", "联系人", "无人"}
	values := []string{"all", "contacts", "none"}
	for _, it := range items {
		it := it
		settingsCard(c, func() {
			anchor := ui.Column(c).Fill()
			open := PickDialogOpen(anchor, "privacy-rule-"+it.name)
			// 优先用网络层返回的生效值；离线 / 未登录时回落到本地缓存或默认。
			current := p.Get(it.key, it.def)
			if v, ok := p.Account.PrivacyLevels[it.key]; ok && v != "" {
				current = v
			}
			currentLabel := "所有人"
			for i, v := range values {
				if v == current {
					currentLabel = labels[i]
				}
			}
			if p.Account.PrivacyBusy == it.key {
				currentLabel = "保存中…"
			}
			anchor.Children(func() {
				SettingItem(c, SettingItemProps{
					Title: it.title, Subtitle: it.subtitle,
					Label: "privacy-item-" + it.name, Trailing: currentLabel + " ›",
					OnClick: func() { *open = true },
				})
			})
			PickDialog(c, open, it.title+"可见范围", labels, func(i int) {
				level := values[i]
				if p.OnPrivacyLevel != nil {
					p.OnPrivacyLevel(it.key, level)
					return
				}
				p.Set(it.key, level)
			})
		})
	}
}

// privacyOtherCard 其它：陌生人归档、清除付款信息、文件例外、最常联系人。
func privacyOtherCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyBoolItem(c, p, keyPrivacyUnknownMute,
			"自动归档陌生人消息", "静音并归档陌生人的新消息", "unknown-mute", false)
		settingsCardDivider(c, 150)
		privacyEntry(c, p, keyPrivacyPayments, "clear-payments", "清除付款信息", "删除已保存的支付信息", "清除")
		settingsCardDivider(c, 150)
		privacyInputItem(c, p, keyPrivacyFileExt, "文件例外扩展名",
			"编辑需要确认的文件扩展名", "file-extensions", "", "例如 doc,exe")
		settingsCardDivider(c, 150)
		privacyBoolItem(c, p, keyPrivacyTopPeers,
			"推荐最常联系人", "在分享面板显示常用联系人", "top-peers", true)
	})
	HintSetting(c, "陌生人消息归档与最常联系人推荐仅影响本机展示。")
}

// privacySelfDestructCard 自毁账号：长期未登录后的销毁时间。
func privacySelfDestructCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyEnumItem(c, p, keyPrivacySelfDestruct,
			"长期未登录则销毁账号", "选择自动销毁的等待时间", "self-destruct", "off", []privacyOption{
				{value: "off", label: "关闭"},
				{value: "1m", label: "1 个月"},
				{value: "3m", label: "3 个月"},
				{value: "6m", label: "6 个月"},
				{value: "12m", label: "12 个月"},
			})
	})
}
