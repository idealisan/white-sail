// 隐私与安全子页面（docs/033 第②-a 到 ②-g）。
//
// 每个叶子子页面都是独立的完整卡片 UI，按 id 分发；控件统一用 privacy-
// 前缀的无障碍 Label。所有设置项经 SettingGroupProps 的 Get/Set 读写，
// 但密码、邮箱、提示语等安全敏感值只放在跨帧局部状态里，绝不写入设置存储。
package components

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// PrivacySubPage 隐私子页面分发：②-a 屏蔽用户、②-b 网站、②-c 会话、
// ②-d TTL、②-e Passkeys、②-f 云密码、②-g 本地密码。
func PrivacySubPage(c *ui.Context, id string, p SettingGroupProps) {
	switch id {
	case subPrivacyBlocked:
		privacyBlockedPage(c, p)
	case subPrivacyWebsites:
		privacyWebsitesPage(c, p)
	case subPrivacySessions:
		privacySessionsPage(c, p)
	case subPrivacyTTL:
		privacyTTLPage(c, p)
	case subPrivacyPasskeys:
		privacyPasskeysPage(c, p)
	case subPrivacyCloudPass:
		privacyCloudPasswordPage(c, p)
	case subPrivacyLocalPass:
		privacyLocalPasscodePage(c, p)
	default:
		settingsCard(c, func() { HintSetting(c, "隐私子页 "+id+"（暂未实现）") })
	}
}

// privacyPageEntry 渲染子页面里的操作入口行：点击给出明确说明（部分操作为破坏性，
// 单独用 ConfirmEntry；这里是需接入后端数据的操作）。
func privacyPageEntry(c *ui.Context, p SettingGroupProps, key, name, title, subtitle, trailing string) {
	InfoEntry(c, "privacy-page-"+name, title, subtitle, trailing+" ›", title,
		"该操作需要联网并读取账号数据，本客户端暂未接入。")
}

// privacyPageEnumItem 渲染子页面里的枚举选择条目（≤4 项 Segmented，>4 项 Select）。
func privacyPageEnumItem(c *ui.Context, p SettingGroupProps, key, name, title, subtitle, def string, opts []privacyOption) {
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
		Title: title, Subtitle: subtitle, Label: "privacy-" + name,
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

// privacySecretState 是敏感输入的跨帧局部状态：只保存在组件元素上，不进设置存储。
// Value 是用户输入的密码/邮箱/提示语，Clear 表示提交后是否清空输入框。
type privacySecretState struct {
	Value string
}

// privacyPageSelectItem 与 privacyPageEnumItem 相同，但强制用 Select。
// 用于选项较多或标签较长、窄屏下 Segmented 会挤压右内边距的场景（审计报告问题 4）。
func privacyPageSelectItem(c *ui.Context, p SettingGroupProps, key, name, title, subtitle, def string, opts []privacyOption) {
	if len(opts) == 0 {
		return
	}
	cur := 0
	actual := p.Get(key, def)
	labels := privacyLabels(opts)
	for i, o := range opts {
		if o.value == actual {
			cur = i
			break
		}
	}
	selected := labels[clampIndex(cur, len(labels))]
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "privacy-" + name,
		Control: func(c *ui.Context) {
			if ui.Select(c, &selected, labels).Label("privacy-choice-" + name).Changed() {
				for i, l := range labels {
					if l == selected {
						p.Set(key, opts[i].value)
						break
					}
				}
			}
		},
	})
}

// privacySecretInput 渲染一行敏感文本输入：值只存在 ui.Local 中，不调用 p.Set。
// 用 Password 隐藏密码类输入；邮箱/提示语等明文字段传 password=false。
func privacySecretInput(c *ui.Context, name, title, subtitle, placeholder string, password bool) {
	// 用 Row 而非 Box：Box 是纵向布局且 cross-axis 居中，会把标签列水平推到中间、
	// 输入框掉到标签下方，行高翻倍（审计报告问题 1）。Row 保证标签与控件左右并排。
	row := ui.Row(c).Fill().MinHeight(56).Padding(10, 16).Cursor(ui.CursorPointer).
		AlignItems(ui.Center).Label("privacy-" + name)
	st := ui.Local(row, "privacy-secret-"+name, func() privacySecretState {
		return privacySecretState{}
	})
	row.Children(func() {
		ui.Column(c).Width(settingItemLabelWidth).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(14).TextColor(c.Theme().Text).MaxLines(1).Ellipsis("...")
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(2).Ellipsis("...")
			}
		})
		ui.Row(c).Fill().Justify(ui.End).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &st.Value).Placeholder(placeholder).Width(200).
				Label("privacy-input-" + name)
			if password {
				input.Password()
			}
		})
	})
}

// ---------- ②-a 屏蔽的用户 ----------

func privacyBlockedPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyPageEntry(c, p, keyPrivacyBlocked, "blocked-add", "添加屏蔽用户",
			"选择要屏蔽的用户", "添加")
	})
	HintSetting(c, "屏蔽列表支持搜索；每个条目可单独解除屏蔽。")
	// 列表项只展示合成占位，不读取任何真实用户数据。
	settingsCard(c, func() {
		ConfirmEntry(c, "blocked-unblock", "已屏蔽的用户", "示例条目，可逐个解除屏蔽",
			"privacy-blocked-list", "解除 ›",
			"解除屏蔽", "解除", "确定解除对该用户的屏蔽？", false, func() {})
	})
}

// ---------- ②-b 已登录的网站 ----------

func privacyWebsitesPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyPageEntry(c, p, keyPrivacyWebsites, "websites-disconnect-all",
			"断开所有连接", "退出所有已授权网站与机器人", "断开")
	})
	HintSetting(c, "每个已登录条目可查看 IP、位置与登录时间并单独断开。")
	settingsCard(c, func() {
		ConfirmEntry(c, "websites-disconnect-one", "已登录的网站", "示例条目，可查看信息并断开",
			"privacy-websites-list", "断开 ›",
			"断开连接", "断开", "确定断开该网站的登录？", true, func() {})
	})
}

// ---------- ②-c 活跃会话 ----------

func privacySessionsPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyPageEntry(c, p, keyPrivacyCurrent, "sessions-current",
			"当前会话", "本机设备信息", "本机")
		settingsCardDivider(c, 150)
		privacyPageEntry(c, p, keyPrivacyTerminate, "sessions-terminate-all",
			"终止其他所有会话", "退出其他已登录设备", "终止")
		settingsCardDivider(c, 150)
		privacyPageEntry(c, p, keyPrivacyIncomplete, "sessions-incomplete",
			"未完成的登录", "查看待确认的登录请求", "0")
		settingsCardDivider(c, 150)
		privacyPageEntry(c, p, keyPrivacyOther, "sessions-other",
			"其他会话", "查看或重命名已登录设备", "0")
	})
	HintSetting(c, "会话列表每 24 小时自动刷新。")
	settingsCard(c, func() {
		privacyPageEnumItem(c, p, keyPrivacyAutoEnd, "sessions-auto-end",
			"不活跃则自动终止", "长期不使用的会话自动退出", "off", []privacyOption{
				{value: "off", label: "关闭"},
				{value: "1w", label: "1 周"},
				{value: "1m", label: "1 个月"},
				{value: "3m", label: "3 个月"},
			})
	})
}

// ---------- ②-d 全局 TTL ----------

func privacyTTLPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyPageEnumItem(c, p, keyPrivacyTTLValue, "ttl-delete-time",
			"消息自动删除时间", "新消息的默认保留时长", "off", []privacyOption{
				{value: "off", label: "关闭"},
				{value: "24h", label: "24 小时"},
				{value: "7d", label: "7 天"},
				{value: "1m", label: "1 个月"},
				{value: "custom", label: "自定义"},
			})
	})
	// 自定义时间是时长配置（非密码/隐私值），可以经 p.Set 持久化。
	settingsCard(c, func() {
		privacyInputItem(c, p, keyPrivacyTTLCustom, "自定义时间",
			"输入自定义保留时长", "ttl-custom", "", "例如 30 天")
	})
	settingsCard(c, func() {
		privacyPageEntry(c, p, keyPrivacyApplyTTL, "ttl-apply-existing",
			"应用到现有聊天", "批量设置已有聊天的保留时间", "应用")
	})
}

// ---------- ②-e Passkeys ----------

func privacyPasskeysPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		privacyPageEntry(c, p, keyPrivacyPasskeys, "passkeys-create",
			"创建 Passkey", "通过生物识别注册新通行密钥", "创建")
	})
	HintSetting(c, "Passkey 列表可逐个删除，删除后需要用其它方式重新登录。")
	settingsCard(c, func() {
		ConfirmEntry(c, "passkeys-delete", "Passkey", "示例条目，可逐个删除",
			"privacy-passkeys-list", "删除 ›",
			"删除 Passkey", "删除", "确定删除该 Passkey？删除后需用其它方式重新登录。", true, func() {})
	})
}

// ---------- ②-f 云密码（2FA 流程）----------

// privacyCloudPasswordPage 用卡片区块呈现设置/输入/管理/提示/邮箱各步骤。
// 所有密码与邮箱输入只存局部状态，不写入设置存储。
// cloudWizardState 是云密码向导的跨帧状态（只存在本次会话，不写 SQLite）。
type cloudWizardState struct {
	Step  int // 0 设置密码 / 1 提示语 / 2 邮箱 / 3 完成
	Pass  string
	Pass2 string
	Hint  string
	Email string
	Error string
}

// privacyCloudPasswordPage 按原版向导呈现两步验证：设置密码 → 提示语 → 邮箱 → 完成。
// 密码等敏感值只保存在会话内，不写入本地设置。
func privacyCloudPasswordPage(c *ui.Context, p SettingGroupProps) {
	t := c.Theme()
	anchor := ui.Column(c).Fill()
	st := ui.Local(anchor, "cloud-wizard", func() cloudWizardState { return cloudWizardState{} })
	anchor.Children(func() {
		test := func() {
			switch st.Step {
			case 0:
				if strings.TrimSpace(st.Pass) == "" {
					st.Error = "请输入密码"
					return
				}
				if st.Pass != st.Pass2 {
					st.Error = "两次输入的密码不一致"
					return
				}
				st.Error = ""
				st.Step = 1
			case 1:
				st.Error = ""
				st.Step = 2
			case 2:
				st.Error = ""
				st.Step = 3
			}
		}
		switch st.Step {
		case 0:
			settingsSectionHeader(c, "设置两步验证密码")
			settingsCard(c, func() {
				cloudPasswordField(c, "cloud-input", "新密码", "输入新密码", &st.Pass)
				settingsCardDivider(c, 150)
				cloudPasswordField(c, "cloud-password-new", "确认密码", "再次输入新密码", &st.Pass2)
			})
			cloudPageError(c, st.Error)
			ui.Row(c).Fill().Justify(ui.End).Children(func() {
				if ui.Button(c, "继续").Label("cloud-next").Clicked() {
					test()
				}
			})
		case 1:
			settingsSectionHeader(c, "添加密码提示")
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "提示语", Subtitle: "帮助回忆密码（可留空）", Label: "privacy-cloud-hint",
					Control: func(c *ui.Context) {
						ui.TextInput(c, &st.Hint).Placeholder("输入提示语").Width(200).Label("privacy-input-cloud-hint")
					},
				})
			})
			HintSetting(c, "提示语会公开显示，不要写密码本身。")
			ui.Row(c).Fill().Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "跳过").Label("cloud-skip").Clicked() {
					st.Hint = ""
					st.Step = 2
				}
				if ui.Button(c, "继续").Label("cloud-next").Clicked() {
					test()
				}
			})
		case 2:
			settingsSectionHeader(c, "添加恢复邮箱")
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "邮箱", Subtitle: "忘记密码时通过邮箱找回", Label: "privacy-cloud-email",
					Control: func(c *ui.Context) {
						ui.TextInput(c, &st.Email).Placeholder("输入邮箱").Width(200).Label("privacy-input-cloud-email")
					},
				})
			})
			ui.Row(c).Fill().Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "跳过").Label("cloud-skip").Clicked() {
					st.Email = ""
					st.Step = 3
				}
				if ui.Button(c, "保存并完成").Label("cloud-save").Clicked() {
					test()
				}
			})
		case 3:
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "两步验证已设置", Subtitle: "密码仅保存在本次会话，未写入本地存储",
					Label: "privacy-cloud-done", Trailing: "完成",
				})
			})
			if ui.Button(c, "重新设置").Label("cloud-restart").Clicked() {
				*st = cloudWizardState{}
			}
		}
		_ = t
	})
}

// cloudPasswordField 渲染一个隐藏密码输入行。
func cloudPasswordField(c *ui.Context, name, title, placeholder string, value *string) {
	SettingItem(c, SettingItemProps{
		Title: title, Label: "privacy-" + name,
		Control: func(c *ui.Context) {
			ui.TextInput(c, value).Placeholder(placeholder).Password().Width(200).Label("privacy-input-" + name)
		},
	})
}

// cloudPageError 显示向导错误提示。
func cloudPageError(c *ui.Context, msg string) {
	if msg == "" {
		return
	}
	ui.Text(c, msg).FontSize(12).TextColor(c.Theme().Danger).Label("cloud-error")
}

// ---------- ②-g 本地密码锁 ----------

// privacyLocalPasscodePage 本地密码流程：创建/校验/管理，密码只存局部状态。
// localPasscodeState 是本地密码页的跨帧状态（密码仅存在会话内）。
type localPasscodeState struct {
	Pass  string
	Pass2 string
	Set   bool
	Error string
}

// privacyLocalPasscodePage 按原版呈现本地密码：创建（两次输入 + 保存）→ 管理（修改/关闭/锁定超时）。
func privacyLocalPasscodePage(c *ui.Context, p SettingGroupProps) {
	anchor := ui.Column(c).Fill()
	st := ui.Local(anchor, "local-passcode", func() localPasscodeState { return localPasscodeState{} })
	anchor.Children(func() {
		settingsCard(c, func() {
			if !st.Set {
				cloudPasswordField(c, "local-create", "创建本地密码", "输入密码", &st.Pass)
				settingsCardDivider(c, 150)
				cloudPasswordField(c, "local-check", "确认密码", "再次输入密码", &st.Pass2)
			} else {
				SettingItem(c, SettingItemProps{
					Title: "本地密码锁", Subtitle: "已启用", Label: "privacy-local-enabled",
					Trailing: "已开启",
				})
			}
		})
		cloudPageError(c, st.Error)
		ui.Row(c).Fill().Justify(ui.End).Gap(10).Children(func() {
			if !st.Set {
				if ui.Button(c, "保存密码").Label("local-save").Clicked() {
					if strings.TrimSpace(st.Pass) == "" {
						st.Error = "请输入密码"
					} else if st.Pass != st.Pass2 {
						st.Error = "两次输入的密码不一致"
					} else {
						st.Error = ""
						st.Set = true
					}
				}
			} else {
				if ui.Button(c, "关闭密码锁").Label("local-disable").Clicked() {
					*st = localPasscodeState{}
				}
			}
		})
	})
	if st.Set {
		settingsCard(c, func() {
			privacyPageSelectItem(c, p, keyPrivacyLockTime, "local-lock-time",
				"锁定超时", "离开应用后多久自动锁定", "5m", []privacyOption{
					{value: "immediate", label: "立即"},
					{value: "1m", label: "1 分钟"},
					{value: "5m", label: "5 分钟"},
					{value: "1h", label: "1 小时"},
				})
		})
	}
	HintSetting(c, "本地密码不会上传到服务器，也不写入本地设置存储。")
}
