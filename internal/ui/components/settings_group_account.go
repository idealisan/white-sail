// 账号与关于分组组件（docs/033 / docs/034）。
//
// 团队 D 负责：账号资料编辑增强（主页「我的资料 / 编辑资料信息」条目）
// 与「关于」分组的信息展示。账号真实资料（姓名、用户名、电话、简介）属于
// 隐私数据，按 docs/034 禁止写入设置 Extras；本文件只搭 UI 结构与回调占位，
// 展示值来自可注入的占位数据，保存动作仅记录被编辑的字段名，不含真实值。
package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 账号分组的本地设置 key（docs/034：小写下划线 + 分组前缀）。
const (
	// accountKeyShowPhone 是本机显示完整手机号的偏好，属于非隐私开关，可持久化。
	accountKeyShowPhone = "account_show_phone"
	// accountKeyEditField 是资料编辑的回调占位：只保存被编辑的字段名，
	// 绝不保存姓名/电话等真实内容；后续接入账号接口时由主代理替换该回调。
	accountKeyEditField = "account_edit_field"
)

// 账号资料展示用的占位 key。这些 key 只读不写：集成方可通过 SettingValues
// 注入可控的演示数据，未注入时回落到下面的合成占位值。
const (
	accountKeyDisplayName     = "account_display_name"
	accountKeyDisplayUsername = "account_display_username"
	accountKeyDisplayPhone    = "account_display_phone"
	accountKeyDisplayBio      = "account_display_bio"
	accountKeyLocalID         = "account_local_id"
)

// 合成占位数据，不对应任何真实账号。
const (
	accountPlaceholderName     = "示例用户"
	accountPlaceholderUsername = "@example_user"
	accountPlaceholderPhone    = "+86 0000 0000 0000"
	accountPlaceholderBio      = "这个人很懒，还没有填写简介。"
	accountPlaceholderLocalID  = "本地演示账号"
)

// 关于分组的只读信息 key。
const (
	aboutKeyVersion = "about_version"
	aboutKeyStorage = "about_storage"
	aboutKeyUI      = "about_ui"
)

// accountGet / accountSet 对 SettingGroupProps 做 nil 防护，便于单独渲染组件做测试。
func accountGet(p SettingGroupProps, key, def string) string {
	if p.Get == nil {
		return def
	}
	return p.Get(key, def)
}

func accountSet(p SettingGroupProps, key, value string) {
	if p.Set != nil {
		p.Set(key, value)
	}
}

// accountBool 读取布尔偏好，缺省为 false。
func accountBool(p SettingGroupProps, key string) bool {
	v := accountGet(p, key, "")
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false
	}
	return b
}

// accountRequestEdit 是资料编辑的回调占位：只上抛字段名（非隐私值），
// 姓名、电话、简介等真实内容不会经过本地设置存储。
func accountRequestEdit(p SettingGroupProps, field string) {
	accountSet(p, accountKeyEditField, field)
}

// accountDetailRow 给 DetailSetting 套一层带分组前缀 Label 的容器，
// 便于 tester.Find("account-detail-xxx") 稳定定位条目。
func accountDetailRow(c *ui.Context, label string, p DetailSettingProps) {
	ui.Box(c).Fill().Label(label).Children(func() {
		DetailSetting(c, p)
	})
}

// accountMaskPhone 把号码尾四位以外的字符替换为星号，用于默认隐藏态展示。
func accountMaskPhone(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return strings.Repeat("*", len(r))
	}
	return strings.Repeat("*", len(r)-4) + string(r[len(r)-4:])
}

// AccountGroupSection 渲染增强版「账号」分组（docs/033 主页的我的资料 / 编辑资料信息）。
//
// 结构：资料编辑卡片（姓名 / 用户名 / 电话 / 简介）+ 本机显示偏好卡片。
// 资料编辑行均为 iOS 风格「›」详情行，点击弹出编辑层；保存走回调占位，
// 不把真实资料写入 SQLite。显示完整手机号是本机偏好，走 p.Get/p.Set。
func AccountGroupSection(c *ui.Context, p SettingGroupProps) {
	showPhone := accountBool(p, accountKeyShowPhone)

	// 资料编辑卡片：仅展示占位数据，保存按钮只记录字段名。
	settingsCard(c, func() {
		accountDetailRow(c, "account-detail-name", DetailSettingProps{
			Title:       "姓名",
			Subtitle:    "你的显示名称",
			Value:       accountGet(p, accountKeyDisplayName, accountPlaceholderName),
			ValueLabel:  "account-value-name",
			Placeholder: "输入姓名",
			OnSave: func(string) {
				accountRequestEdit(p, "name")
			},
		})
		settingsCardDivider(c, 142)
		accountDetailRow(c, "account-detail-username", DetailSettingProps{
			Title:       "用户名",
			Subtitle:    "他人可见的标识",
			Value:       accountGet(p, accountKeyDisplayUsername, accountPlaceholderUsername),
			ValueLabel:  "account-value-username",
			Placeholder: "输入用户名",
			OnSave: func(string) {
				accountRequestEdit(p, "username")
			},
		})
		settingsCardDivider(c, 142)
		phone := accountGet(p, accountKeyDisplayPhone, accountPlaceholderPhone)
		if !showPhone {
			phone = accountMaskPhone(phone)
		}
		accountDetailRow(c, "account-detail-phone", DetailSettingProps{
			Title:         "电话号码",
			Subtitle:      "登录所用号码，默认隐藏",
			Value:         phone,
			ValueLabel:    "account-value-phone",
			ValueMaxRunes: 18,
			Placeholder:   "输入电话号码",
			OnSave: func(string) {
				accountRequestEdit(p, "phone")
			},
		})
		settingsCardDivider(c, 142)
		accountDetailRow(c, "account-detail-bio", DetailSettingProps{
			Title:         "简介",
			Subtitle:      "资料页展示的个人介绍",
			Value:         accountGet(p, accountKeyDisplayBio, accountPlaceholderBio),
			ValueLabel:    "account-value-bio",
			ValueMaxRunes: 24,
			Placeholder:   "输入简介",
			OnSave: func(string) {
				accountRequestEdit(p, "bio")
			},
		})
	})

	HintSetting(c, "资料内容仅用于界面演示；真实资料编辑接入账号接口后启用，隐私值不会写入本地设置。")

	// 本机显示偏好卡片：只影响当前设备，不涉及账号隐私。
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title:    "显示完整手机号",
			Subtitle: "仅在本机临时显示，关闭后重新隐藏",
			Label:    "account-item-show-phone",
			Control: func(c *ui.Context) {
				if ui.Switch(c, &showPhone).Label("account-switch-show-phone").Changed() {
					accountSet(p, accountKeyShowPhone, strconv.FormatBool(showPhone))
				}
			},
		})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title:    "账号标识",
			Subtitle: "当前账号的本地标识",
			Label:    "account-item-local-id",
			Trailing: accountGet(p, accountKeyLocalID, accountPlaceholderLocalID),
		})
	})

	HintSetting(c, "显示开关是本机偏好，只影响当前设备上的展示。")
}

// AboutGroupSection 渲染增强版「关于」分组：版本、数据存储位置、UI 框架等只读信息。
// 信息项通过 p.Get 读取，可由上层注入构建参数；不涉及账号隐私，也不写入设置。
func AboutGroupSection(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title:    "版本",
			Subtitle: "应用版本",
			Label:    "about-row-version",
			Trailing: accountGet(p, aboutKeyVersion, "White Sail v0.1.0"),
		})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title:    "数据",
			Subtitle: "存储位置",
			Label:    "about-row-storage",
			Trailing: accountGet(p, aboutKeyStorage, "仅保存在本机 SQLite"),
		})
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title:    "界面",
			Subtitle: "UI 框架",
			Label:    "about-row-ui",
			Trailing: accountGet(p, aboutKeyUI, "mygo 原生 UI"),
		})
	})
	HintSetting(c, "关于页面的信息由本地构建参数提供，不涉及账号隐私数据。")
}
