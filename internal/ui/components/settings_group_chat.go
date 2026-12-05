package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// chatOption 把一个枚举设置项的显示文案与持久化值配对。
// 存储值用稳定的小写下划线字符串，显示文案可随语言调整。
type chatOption struct {
	display string
	value   string
}

// chatSwitchRow 渲染聊天分组的开关条目。
// 控件 Label 带 chat-switch- 前缀，整行 Label 以 -row 结尾，便于无障碍定位与测试。
func chatSwitchRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label(label).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// chatChoiceRow 渲染聊天分组的单选条目。
// 选项不超过三个用 Segmented，四个及以上用 Select——Segmented 有固有最小宽度，
// 四段在窄桌面会溢出卡片（审计报告问题 2）；存储的是选项的 value 而非显示文案。
func chatChoiceRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label string, options []chatOption, def string) {
	if len(options) == 0 {
		return
	}
	selected := 0
	current := p.Get(key, def)
	for i, option := range options {
		if option.value == current {
			selected = i
			break
		}
	}
	displays := make([]string, 0, len(options))
	for _, option := range options {
		displays = append(displays, option.display)
	}
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if len(options) <= 3 {
				if ui.Segmented(c, &selected, displays...).Label(label).Changed() {
					p.Set(key, options[clampIndex(selected, len(options))].value)
				}
				return
			}
			cur := displays[clampIndex(selected, len(options))]
			if ui.Select(c, &cur, displays).Label(label).Changed() {
				for i, display := range displays {
					if display == cur {
						selected = i
						break
					}
				}
				p.Set(key, options[clampIndex(selected, len(options))].value)
			}
		},
	})
}

// chatInputRow 渲染聊天分组的文本输入条目。
func chatInputRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label, placeholder, def string) {
	value := p.Get(key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if ui.TextInput(c, &value).Placeholder(placeholder).Width(150).Label(label).Changed() {
				p.Set(key, value)
			}
		},
	})
}

// chatInfoRow 渲染无控件的展示/入口行，用于跳转子页面或说明二级内容。
func chatInfoRow(c *ui.Context, label, title, subtitle, trailing string, onClick func()) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label, Trailing: trailing, OnClick: onClick,
	})
}

// ChatGroupSection 渲染「聊天设置」分组（docs/033 第③节）。
// 所有条目通过 SettingGroupProps 读写本地设置；二级内容以同分组内的卡片区块呈现。
func ChatGroupSection(c *ui.Context, p SettingGroupProps) {
	// 主题与强调色。
	settingsCard(c, func() {
		chatChoiceRow(c, p, "主题模式", "浅色、深色或跟随系统", "chat_theme_mode", "chat-choice-theme-mode",
			[]chatOption{{"浅色", "light"}, {"深色", "dark"}, {"跟随系统", "system"}}, "system")
		settingsCardDivider(c, 142)
		chatChoiceRow(c, p, "强调色", "界面按钮与高亮颜色", "chat_accent_color", "chat-choice-accent-color",
			[]chatOption{{"蓝色", "blue"}, {"红色", "red"}, {"绿色", "green"}, {"紫色", "purple"}, {"橙色", "orange"}}, "blue")
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "跟随系统强调色", "使用系统的配色方案", "chat_follow_system_accent",
			"chat-switch-follow-system-accent", false)
		settingsCardDivider(c, 142)
		settingsInfoRow(c, settingsNav(p), "chat-create-theme", "创建主题", "自定义界面配色", "主题编辑需要颜色选择与实时预览，本客户端暂未接入。")
	})

	// 主题相关设置：名称颜色、自动夜间、字体。
	settingsCard(c, func() {
		chatSwitchRow(c, p, "聊天名称颜色", "为联系人名称显示不同颜色", "chat_peer_name_colors",
			"chat-switch-peer-name-colors", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "自动夜间模式", "在指定时间切换到深色主题", "chat_auto_night",
			"chat-switch-auto-night", false)
		settingsCardDivider(c, 142)
		chatInputRow(c, p, "夜间开始时间", "24 小时制，如 22:00", "chat_auto_night_start",
			"chat-input-auto-night-start", "22:00", "22:00")
		settingsCardDivider(c, 142)
		chatInputRow(c, p, "夜间结束时间", "24 小时制，如 07:00", "chat_auto_night_end",
			"chat-input-auto-night-end", "07:00", "07:00")
		settingsCardDivider(c, 142)
		chatChoiceRow(c, p, "字体", "界面使用的字体", "chat_font_family", "chat-choice-font-family",
			[]chatOption{{"系统默认", "system"}, {"无衬线", "sans"}, {"衬线", "serif"}, {"等宽", "mono"}}, "system")
		settingsCardDivider(c, 142)
		chatChoiceRow(c, p, "字体大小", "消息文字大小", "chat_font_size", "chat-choice-font-size",
			[]chatOption{{"12", "12"}, {"13", "13"}, {"14", "14"}, {"15", "15"}, {"16", "16"}, {"17", "17"}, {"18", "18"}}, "14")
	})

	// 云端主题入口。
	settingsCard(c, func() {
		settingsInfoRow(c, settingsNav(p), "chat-cloud-themes", "在线主题", "浏览并应用云端主题", "在线主题需要联网从服务端拉取，本客户端暂未接入。")
	})

	// 聊天背景。
	settingsCard(c, func() {
		settingsInfoRow(c, settingsNav(p), "chat-background", "聊天背景", "从图库或文件选择背景图", "背景选择需要文件对话框与预览，本客户端暂未接入。")
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "平铺背景", "将背景图片平铺显示", "chat_tile_wallpaper",
			"chat-switch-tile-wallpaper", false)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "宽屏自适应", "宽屏下自动调整聊天布局", "chat_adaptive_wide",
			"chat-switch-adaptive-wide", true)
	})

	// 聊天列表快捷操作（滑动对话时执行的动作）。
	settingsCard(c, func() {
		chatChoiceRow(c, p, "聊天列表快捷操作", "滑动对话时执行的动作", "chat_quick_dialog_action",
			"chat-choice-quick-dialog-action",
			[]chatOption{{"禁用", "none"}, {"静音", "mute"}, {"置顶", "pin"}, {"标记已读", "read"}, {"删除", "delete"}, {"归档", "archive"}}, "none")
	})

	// 贴纸与表情。
	settingsCard(c, func() {
		chatSwitchRow(c, p, "使用大表情", "单个表情放大显示", "chat_large_emoji",
			"chat-switch-large-emoji", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "用表情替换笑脸", "将文本笑脸显示为表情符号", "chat_replace_smileys",
			"chat-switch-replace-smileys", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "显示表情建议", "输入时推荐可用表情", "chat_suggest_emoji",
			"chat-switch-suggest-emoji", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "建议动态表情", "推荐使用动态表情", "chat_suggest_animated_emoji",
			"chat-switch-suggest-animated-emoji", false)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "按表情建议贴纸", "根据输入的表情推荐贴纸", "chat_suggest_stickers_by_emoji",
			"chat-switch-suggest-stickers-by-emoji", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "循环播放动态贴纸", "重复播放动态贴纸动画", "chat_loop_animated_stickers",
			"chat-switch-loop-animated-stickers", false)
		settingsCardDivider(c, 142)
		settingsInfoRow(c, settingsNav(p), "chat-my-stickers", "我的贴纸", "查看已添加的贴纸", "贴纸管理需要联网读取账号贴纸，本客户端暂未接入。")
		settingsCardDivider(c, 142)
		settingsInfoRow(c, settingsNav(p), "chat-manage-emoji", "管理表情包", "整理表情包顺序", "表情包管理需要联网读取账号数据，本客户端暂未接入。")
	})

	// 消息发送与互动行为。
	settingsCard(c, func() {
		chatChoiceRow(c, p, "发送消息的方式", "回车或组合键发送", "chat_send_with_enter", "chat-choice-send-with-enter",
			[]chatOption{{"Enter", "enter"}, {"Ctrl+Enter", "ctrl_enter"}}, "enter")
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "快捷反应", "在消息上快速添加反应", "chat_quick_reaction",
			"chat-switch-quick-reaction", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "角标回复", "双击消息直接回复", "chat_corner_reply",
			"chat-switch-corner-reply", true)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "角标反应", "双击消息直接添加反应", "chat_corner_reaction",
			"chat-switch-corner-reaction", false)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "上滑切换频道", "上滑切换到下一个频道", "chat_swipe_next_channel",
			"chat-switch-swipe-next-channel", false)
	})

	// 敏感内容。
	settingsCard(c, func() {
		chatSwitchRow(c, p, "禁用内容过滤", "显示可能被过滤的内容，需年龄验证",
			"chat_disable_content_filter", "chat-switch-disable-content-filter", false)
	})
	HintSetting(c, "修改敏感内容设置需要通过年龄验证。")

	// 二级内容：键盘快捷键与归档设置。
	settingsCard(c, func() {
		chatInfoRow(c, "chat-detail-shortcuts", "键盘快捷键", "查看并重新录制快捷键", "›", func() { p.OpenSubPage(subChatShortcuts) })
		settingsCardDivider(c, 142)
		settingsInfoRow(c, settingsNav(p), "chat-archive", "归档设置", "管理已归档的对话", "归档设置需要联网同步，本客户端暂未接入。")
	})

	// 二级内容：Support 模式专用设置（仅在 Support 模式下显示）。
	settingsCard(c, func() {
		chatSwitchRow(c, p, "发送并切换", "发送消息后切换到下一个对话", "chat_support_send_and_switch",
			"chat-switch-support-send-and-switch", false)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "模板自动补全", "输入时补全预设模板", "chat_support_template_autocomplete",
			"chat-switch-support-template-autocomplete", false)
		settingsCardDivider(c, 142)
		chatSwitchRow(c, p, "静音发送", "发送消息时不提醒对方", "chat_support_silent_send",
			"chat-switch-support-silent-send", false)
		settingsCardDivider(c, 142)
		chatChoiceRow(c, p, "加载聊天时间范围", "打开对话时加载的消息范围", "chat_support_load_range",
			"chat-choice-support-load-range",
			[]chatOption{{"最近", "recent"}, {"全部", "all"}, {"自定义", "custom"}}, "recent")
	})
	HintSetting(c, "Support 模式专用设置仅在 Support 账号下显示。")
}
