// 隐私与安全子页面（docs/033 第②-a 到 ②-g）。
//
// 每个叶子子页面都是独立的完整卡片 UI，按 id 分发；控件统一用 privacy-
// 前缀的无障碍 Label。所有设置项经 SettingGroupProps 的 Get/Set 读写，
// 但密码、邮箱、提示语等安全敏感值只放在跨帧局部状态里，绝不写入设置存储。
package components

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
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
	// 屏蔽列表来自账号，由网络层写入；离线时给出明确说明，不展示示例数据。
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "已屏蔽的用户", Subtitle: "屏蔽与解除由服务器处理，列表在联网后自动同步",
			Label: "privacy-blocked-list", Trailing: "联网后同步",
		})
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
		SettingItem(c, SettingItemProps{
			Title: "已登录的网站", Subtitle: "网站授权列表由服务器维护，联网后可见",
			Label: "privacy-websites-list", Trailing: "联网后同步",
		})
	})
}

// ---------- ②-c 活跃会话 ----------

// privacySessionsPage 渲染账号真实的活跃会话：卡片里是本机，然后是其它设备。
// 列表由 OnSessionsRefresh 拉取，终止单个会话经 OnTerminateSession(hash)。
func privacySessionsPage(c *ui.Context, p SettingGroupProps) {
	var current *view.SessionRow
	others := make([]view.SessionRow, 0, len(p.Account.Sessions))
	for i := range p.Account.Sessions {
		s := p.Account.Sessions[i]
		if s.Current && current == nil {
			copied := s
			current = &copied
			continue
		}
		others = append(others, s)
	}

	// 本机会话：只读展示（不允许终止当前设备）。
	settingsCard(c, func() {
		title, sub := "当前会话", "本机设备"
		if current != nil {
			title = sessionTitle(*current)
			sub = sessionSubtitle(*current)
		}
		SettingItem(c, SettingItemProps{
			Title: title, Subtitle: sub, Label: "privacy-sessions-current", Trailing: "本机",
		})
	})

	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "刷新会话列表", Subtitle: "重新读取全部已登录设备",
			Label: "privacy-sessions-refresh", Trailing: sessionsTrailing(p),
			OnClick: func() {
				if p.OnSessionsRefresh != nil && !p.Account.SessionsBusy {
					p.OnSessionsRefresh()
				}
			},
		})
		if len(others) > 0 {
			settingsCardDivider(c, 15)
			ConfirmEntry(c, "sessions-terminate-all", "终止其他所有会话",
				fmt.Sprintf("将退出其余 %d 台设备", len(others)),
				"privacy-sessions-terminate-all", "终止 ›",
				"终止其他所有会话", "终止", "确定退出除本机外的所有已登录设备？", false,
				func() {
					if p.OnTerminateSession != nil {
						p.OnTerminateSession(0)
					}
				})
		}
	})
	HintSetting(c, "会话列表每 24 小时自动刷新。")

	// 其它设备：逐个展示并可单独终止。
	for _, s := range others {
		s := s
		settingsCard(c, func() {
			ConfirmEntry(c, fmt.Sprintf("session-%d", s.Hash), sessionTitle(s), sessionSubtitle(s),
				fmt.Sprintf("privacy-session-item-%d", s.Hash), "终止 ›",
				"终止会话", "终止", "确定退出该设备的登录？", false,
				func() {
					if p.OnTerminateSession != nil {
						p.OnTerminateSession(s.Hash)
					}
				})
		})
	}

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

// sessionTitle 由应用名 / 平台 / 设备拼出会话标题。
func sessionTitle(s view.SessionRow) string {
	switch {
	case s.AppName != "" && s.Platform != "":
		return s.AppName + " · " + s.Platform
	case s.Platform != "":
		return s.Platform
	case s.Device != "":
		return s.Device
	default:
		return "未知设备"
	}
}

// sessionSubtitle 拼出位置、IP 与最近活跃时间（全部是非消息元数据）。
func sessionSubtitle(s view.SessionRow) string {
	parts := make([]string, 0, 3)
	if s.Location != "" {
		parts = append(parts, s.Location)
	}
	if s.IP != "" {
		parts = append(parts, s.IP)
	}
	if s.Active != "" {
		parts = append(parts, "最近活跃 "+s.Active)
	}
	if len(parts) == 0 {
		return "暂无更多信息"
	}
	return strings.Join(parts, " · ")
}

// sessionsTrailing 返回刷新条目的右侧文字。
func sessionsTrailing(p SettingGroupProps) string {
	if p.Account.SessionsBusy {
		return "加载中…"
	}
	return fmt.Sprintf("%d 台 ›", len(p.Account.Sessions))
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
	// 通行密钥由系统凭证管理器与服务器共同托管，本客户端只展示状态入口。
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "已注册的 Passkey", Subtitle: "列表由系统凭证管理器维护，联网后可见",
			Label: "privacy-passkeys-list", Trailing: "联网后同步",
		})
	})
}

// ---------- ②-f 云密码（2FA 流程）----------

// privacyCloudPasswordPage 对齐 Telegram Desktop 两步验证：未设置时是一行「设置两步验证」
// 入口，点击弹出密码弹层（设置+确认），提交后调用网络层写入账号；已启用时展示服务端状态，
// 并提供修改密码 / 关闭两步验证。密码等敏感值只在弹层内瞬时使用，绝不落库、不入日志。
func privacyCloudPasswordPage(c *ui.Context, p SettingGroupProps) {
	anchor := ui.Column(c).Fill()
	dlg := PasswordDialogOpen(anchor, "cloud-pass")
	// 弹层用途：create（首次设置）/ change（修改）/ disable（关闭）。
	mode := ui.Local(anchor, "cloud-mode", func() string { return "create" })
	enabled := p.Account.CloudPassword.Enabled
	anchor.Children(func() {
		if !enabled {
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "设置两步验证", Subtitle: "为账号设置额外的登录密码",
					Label: "privacy-cloud-setup", Trailing: "设置",
					OnClick: func() {
						*mode = "create"
						dlg.Pass, dlg.Pass2, dlg.Error = "", "", ""
						dlg.Open = true
					},
				})
			})
		} else {
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "两步验证已启用", Subtitle: "新设备登录时需要输入此密码",
					Label: "privacy-cloud-enabled", Trailing: "已启用",
				})
			})
			if hint := p.Account.CloudPassword.Hint; hint != "" {
				settingsCard(c, func() {
					SettingItem(c, SettingItemProps{
						Title: "密码提示", Subtitle: "帮助回忆密码，会公开显示",
						Label: "privacy-cloud-hint", Trailing: hint,
					})
				})
			}
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "修改密码", Subtitle: "设置新的两步验证密码", Label: "privacy-cloud-change",
					Trailing: "修改",
					OnClick: func() {
						*mode = "change"
						dlg.Pass, dlg.Pass2, dlg.Error = "", "", ""
						dlg.Open = true
					},
				})
			})
			ui.Row(c).Fill().Justify(ui.Center).Padding(12, 16).Children(func() {
				if ui.Button(c, "关闭两步验证").Label("cloud-disable").Clicked() {
					*mode = "disable"
					dlg.Pass, dlg.Pass2, dlg.Error = "", "", ""
					dlg.Open = true
				}
			})
		}
		HintSetting(c, "两步验证密码只用于保护账号登录，白帆不会把它保存到本地。")
	})
	PasswordDialog(c, dlg, PasswordDialogProps{
		Title:        cloudDialogTitle(*mode),
		About:        cloudDialogAbout(*mode),
		Confirm:      *mode == "create",
		Action:       cloudDialogAction(*mode),
		InputLabel:   "cloud-input",
		InputLabel2:  "cloud-password-new",
		Placeholder:  cloudDialogPlaceholder(*mode),
		Label2:       cloudDialogLabel2(*mode),
		Placeholder2: "输入新的两步验证密码",
		OnSubmit: func(pass string) error {
			if strings.TrimSpace(pass) == "" {
				return errPasswordRequired
			}
			if p.OnSetCloudPassword == nil {
				return errCloudUnavailable
			}
			// change 弹层两栏（当前密码 + 新密码），旧密码先校验再设新密码；
			// disable 只有一栏，填的就是当前密码。
			switch *mode {
			case "change":
				if strings.TrimSpace(dlg.Pass2) == "" {
					return errNewPasswordRequired
				}
				p.OnSetCloudPassword(dlg.Pass2, pass, "")
			case "disable":
				p.OnSetCloudPassword("", pass, "")
			default:
				p.OnSetCloudPassword(pass, "", "")
			}
			return nil
		},
	})
}

// cloudDialogPlaceholder 返回第一个输入框的占位提示。
func cloudDialogPlaceholder(mode string) string {
	switch mode {
	case "change", "disable":
		return "输入当前密码"
	default:
		return "设置密码"
	}
}

// cloudDialogLabel2 返回修改密码时第二个输入框的说明（其它用途不需要第二栏）。
func cloudDialogLabel2(mode string) string {
	if mode == "change" {
		return "新密码"
	}
	return ""
}

// cloudDialogAbout 按用途返回弹层说明。
func cloudDialogAbout(mode string) string {
	switch mode {
	case "change":
		return "先输入当前密码验证身份，再设置一个新的两步验证密码。"
	case "disable":
		return "输入当前密码以关闭两步验证。关闭后新设备登录只需手机验证码。"
	default:
		return "设置一个只在登录新设备时使用的密码，与手机验证码一同保护账号。"
	}
}

// cloudDialogTitle / cloudDialogAction 按弹层用途返回标题与按钮文案。
func cloudDialogTitle(mode string) string {
	switch mode {
	case "change":
		return "修改两步验证密码"
	case "disable":
		return "关闭两步验证"
	default:
		return "设置两步验证密码"
	}
}

func cloudDialogAction(mode string) string {
	switch mode {
	case "change":
		return "修改密码"
	case "disable":
		return "关闭两步验证"
	default:
		return "设置密码"
	}
}

// errCloudUnavailable 表示当前环境无法连接账号。
var errCloudUnavailable = errors.New("无法连接账号，两步验证暂不可用")

// errNewPasswordRequired 表示修改时未填写新密码。
var errNewPasswordRequired = errors.New("请输入新的两步验证密码")

// ---------- ②-g 本地密码锁 ----------

// privacyLocalPasscodePage 对齐 Telegram Desktop：设置里是入口行（未启用=一行「启用」，
// 已启用=管理页），点击后弹出独占的密码输入弹层（图标+标题+说明+密码框+居中按钮），
// 创建时同页两框「设置+确认」。密码只在内存，绝不写入设置存储。
func privacyLocalPasscodePage(c *ui.Context, p SettingGroupProps) {
	anchor := ui.Column(c).Fill()
	// 创建/修改共用一个弹层；修改前无需再次校验（本地锁在当前会话内）。
	dlg := PasswordDialogOpen(anchor, "local-passcode")
	anchor.Children(func() {
		enabled := p.Get(keyPrivacyPasscode, "") == "on"
		if !enabled {
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "启用本地密码锁", Subtitle: "打开应用时需要输入密码",
					Label: "privacy-local-enable", Trailing: "启用",
					OnClick: func() {
						dlg.Pass, dlg.Pass2, dlg.Error = "", "", ""
						dlg.Open = true
					},
				})
			})
		} else {
			settingsCard(c, func() {
				SettingItem(c, SettingItemProps{
					Title: "修改密码", Subtitle: "设置一个新的本地密码", Label: "privacy-local-change",
					Trailing: "修改",
					OnClick: func() {
						dlg.Pass, dlg.Pass2, dlg.Error = "", "", ""
						dlg.Open = true
					},
				})
			})
			settingsCard(c, func() {
				privacyPageSelectItem(c, p, keyPrivacyLockTime, "local-lock-time",
					"锁定超时", "离开应用后多久自动锁定", "5m", []privacyOption{
						{value: "immediate", label: "立即"},
						{value: "1m", label: "1 分钟"},
						{value: "5m", label: "5 分钟"},
						{value: "1h", label: "1 小时"},
					})
			})
			ui.Row(c).Fill().Justify(ui.Center).Padding(12, 16).Children(func() {
				if ui.Button(c, "关闭密码锁").Label("local-disable").Clicked() {
					if p.OnDisablePasscode != nil {
						p.OnDisablePasscode()
					} else {
						p.Set(keyPrivacyPasscode, "")
					}
				}
			})
		}
		HintSetting(c, "本地密码保存在系统钥匙串里，不会上传到服务器，也不写入本地设置库。")
	})
	PasswordDialog(c, dlg, PasswordDialogProps{
		Title:       "创建本地密码",
		About:       "为白帆设置一个本地密码。每次打开应用时需要输入它，密码只保存在本机钥匙串。",
		Confirm:     true,
		Action:      "创建密码",
		InputLabel:  "local-create",
		InputLabel2: "local-check",
		OnSubmit: func(pass string) error {
			if strings.TrimSpace(pass) == "" {
				return errPasswordRequired
			}
			if p.OnSavePasscode == nil {
				return errPasscodeUnavailable
			}
			p.OnSavePasscode(pass)
			return nil
		},
	})
}

// errPasscodeUnavailable 表示当前环境无法访问系统钥匙串。
var errPasscodeUnavailable = errors.New("当前平台不支持系统钥匙串，无法保存本地密码")

// errPasswordRequired 表示密码为空。
var errPasswordRequired = errors.New("请输入密码")
