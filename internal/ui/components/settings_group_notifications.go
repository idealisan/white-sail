// 通知分组组件（docs/033 第①节，docs/034 团队 A）。
//
// 按 Telegram Desktop 的通知设置结构分卡片渲染：多账号、全局通知、通知内容、
// 按对话类型、事件、通话、角标、系统集成，以及反应/类型通知子区块。
// 所有设置项经 SettingGroupProps 的 Get/Set 读写（持久化由骨架完成）。
package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 通知分组的 key 常量（docs/034：小写下划线 + notify_ 前缀）。
const (
	keyNotifyShowFrom       = "notify_show_from"
	keyNotifyDesktop        = "notify_desktop"
	keyNotifyFlash          = "notify_flash"
	keyNotifySound          = "notify_sound"
	keyNotifyVolume         = "notify_volume"
	keyNotifyShowName       = "notify_show_name"
	keyNotifyShowText       = "notify_show_text"
	keyNotifyPrivate        = "notify_private"
	keyNotifyGroups         = "notify_groups"
	keyNotifyChannels       = "notify_channels"
	keyNotifyReactions      = "notify_reactions"
	keyNotifyJoined         = "notify_joined"
	keyNotifyPinned         = "notify_pinned"
	keyNotifyCalls          = "notify_calls"
	keyNotifyBadgeMutedChat = "notify_badge_muted_chats"
	keyNotifyBadgeMutedFold = "notify_badge_muted_folders"
	keyNotifyBadgeUnread    = "notify_badge_unread"
	keyNotifyNative         = "notify_native"
	keyNotifySkipFocus      = "notify_skip_focus"
	keyNotifyDisplay        = "notify_display"
	keyNotifyPosition       = "notify_position"
	keyNotifyCount          = "notify_count"
	keyNotifyReactMessages  = "notify_react_messages"
	keyNotifyReactPolls     = "notify_react_polls"
	keyNotifyReactSender    = "notify_react_sender"
)

// notifyOption 是枚举选项：value 写入设置，label 用于界面显示。
type notifyOption struct {
	value string
	label string
}

// notifyLabels 把选项转成界面文字。
func notifyLabels(opts []notifyOption) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o.label)
	}
	return out
}

// notifyBoolItem 渲染带分组前缀 Label 的开关条目。
// 行 Label 为 notify-item-<name>，控件 Label 为 notify-switch-<name>。
func notifyBoolItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "notify-item-" + name,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("notify-switch-" + name).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// notifyEnumItem 渲染枚举选择条目：≤4 项用 Segmented，>4 项用 Select。
// 读到的是约定的 value 字符串，界面显示对应的中文 label。
func notifyEnumItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name, def string, opts []notifyOption) {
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
		Title: title, Subtitle: subtitle, Label: "notify-item-" + name,
		Control: func(c *ui.Context) {
			if len(opts) <= 4 {
				if ui.Segmented(c, &cur, notifyLabels(opts)...).Label("notify-choice-" + name).Changed() {
					p.Set(key, opts[clampIndex(cur, len(opts))].value)
				}
				return
			}
			selected := opts[clampIndex(cur, len(opts))].label
			if ui.Select(c, &selected, notifyLabels(opts)).Label("notify-choice-" + name).Changed() {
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

// notifyIntItem 渲染整数滑块条目：值以十进制字符串存储。
func notifyIntItem(c *ui.Context, p SettingGroupProps, key, title, subtitle, name string, def, lo, hi int) {
	n, err := strconv.Atoi(p.Get(key, strconv.Itoa(def)))
	if err != nil {
		n = def
	}
	value := float64(n)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "notify-item-" + name,
		Control: func(c *ui.Context) {
			if ui.Slider(c, &value, float64(lo), float64(hi)).Label("notify-slider-" + name).Changed() {
				p.Set(key, strconv.Itoa(int(value)))
			}
		},
	})
}

// notifyEntry 渲染子页面入口行：右侧箭头，点击记录一次访问（key 写 opened）。
func notifyEntry(c *ui.Context, p SettingGroupProps, key, name, title, subtitle, trailing string) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "notify-entry-" + name,
		Trailing: trailing + " ›",
		OnClick:  func() { p.Set(key, "opened") },
	})
}

// NotificationsGroupSection 渲染「通知」分组（docs/033 第①节）。
func NotificationsGroupSection(c *ui.Context, p SettingGroupProps) {
	notifyMultiAccountCard(c, p)
	notifyGlobalCard(c, p)
	notifyContentCard(c, p)
	notifyByTypeCard(c, p)
	notifyEventsCallsCard(c, p)
	notifyBadgeCard(c, p)
	notifySystemCard(c, p)
	notifyReactionsCard(c, p)
	notifyTypeDetailCard(c, p)
}

// notifyMultiAccountCard 多账号：显示来自所有账号的通知。
func notifyMultiAccountCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyShowFrom,
			"显示所有账号的通知", "关闭后清理其他账号的通知", "show-from", true)
	})
}

// notifyGlobalCard 全局通知：弹窗、闪烁、声音、音量。
func notifyGlobalCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyDesktop,
			"桌面通知", "接收新消息的弹窗提醒", "desktop", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyFlash,
			"闪烁或任务栏跳动", "有新通知时提醒注意", "flash", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifySound,
			"允许声音", "播放通知提示音", "sound", true)
		settingsCardDivider(c, 150)
		notifyIntItem(c, p, keyNotifyVolume,
			"通知音量", "提示音的播放音量", "volume", 70, 0, 100)
	})
}

// notifyContentCard 通知内容：发送者姓名与消息预览，内容依赖姓名开启。
func notifyContentCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyShowName,
			"显示发送者姓名", "在通知中显示是谁发的消息", "show-name", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyShowText,
			"显示消息内容", "在通知中显示消息预览", "show-text", true)
	})
}

// notifyByTypeCard 按对话类型：私聊、群组、频道、反应的通知总开关。
func notifyByTypeCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyPrivate,
			"私聊通知", "来自私聊的新消息", "private", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyGroups,
			"群组通知", "来自群组的新消息", "groups", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyChannels,
			"频道通知", "来自频道的新消息", "channels", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyReactions,
			"反应通知", "消息反应相关提醒", "reactions", true)
	})
}

// notifyEventsCallsCard 事件与通话：联系人加入、置顶消息、本设备接听。
func notifyEventsCallsCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyJoined,
			"联系人加入通知", "有联系人加入时提醒", "joined", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyPinned,
			"置顶消息通知", "聊天中有置顶消息时提醒", "pinned", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyCalls,
			"在本设备接听通话", "允许在此设备接听来电", "calls", true)
	})
}

// notifyBadgeCard 角标：静音聊天、静音文件夹、未读消息计数。
func notifyBadgeCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyBadgeMutedChat,
			"包含已静音聊天", "角标统计静音聊天的未读", "badge-muted-chats", false)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyBadgeMutedFold,
			"包含已静音文件夹", "角标统计静音文件夹的未读", "badge-muted-folders", false)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyBadgeUnread,
			"统计未读消息", "在角标中显示未读消息数", "badge-unread", true)
	})
}

// notifySystemCard 系统集成与高级：原生通知、聚焦跳过、显示位置/数量。
func notifySystemCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyNative,
			"使用系统原生通知", "由操作系统展示通知", "native", true)
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifySkipFocus,
			"窗口聚焦时跳过弹窗", "应用处于前台时不再弹窗", "skip-focus", false)
		settingsCardDivider(c, 150)
		notifyEnumItem(c, p, keyNotifyDisplay,
			"通知显示屏幕", "多显示器时选择弹窗屏幕", "display", "window", []notifyOption{
				{value: "window", label: "当前窗口"},
				{value: "primary", label: "主屏幕"},
				{value: "all", label: "所有屏幕"},
			})
		settingsCardDivider(c, 150)
		notifyEnumItem(c, p, keyNotifyPosition,
			"通知位置", "弹窗出现在屏幕的位置", "position", "top-right", []notifyOption{
				{value: "top-left", label: "左上"},
				{value: "top-right", label: "右上"},
				{value: "bottom-right", label: "右下"},
			})
		settingsCardDivider(c, 150)
		notifyIntItem(c, p, keyNotifyCount,
			"同时显示数量", "最多同时显示的通知数", "count", 3, 1, 5)
	})
}

// notifyReactionsCard 反应通知子页：消息反应/投票可见范围、显示发送者。
func notifyReactionsCard(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyEnumItem(c, p, keyNotifyReactMessages,
			"消息反应", "谁的反应会通知我", "react-messages", "contacts", notifyVisibilityOptions())
		settingsCardDivider(c, 150)
		notifyEnumItem(c, p, keyNotifyReactPolls,
			"投票表决", "谁的投票会通知我", "react-polls", "contacts", notifyVisibilityOptions())
		settingsCardDivider(c, 150)
		notifyBoolItem(c, p, keyNotifyReactSender,
			"显示发送者", "在反应通知中显示发送者", "react-sender", true)
	})
}

// notifyVisibilityOptions 反应通知的可见范围选项。
func notifyVisibilityOptions() []notifyOption {
	return []notifyOption{
		{value: "all", label: "所有人"},
		{value: "contacts", label: "联系人"},
		{value: "none", label: "无人"},
	}
}

// notifyTypeDetailCard 按类型通知子页：私聊/群组/频道各自的启用、声音、提示音、
// 每个对话音量与例外管理（三个入口结构相同，共用一组 key 前缀）。
func notifyTypeDetailCard(c *ui.Context, p SettingGroupProps) {
	types := []struct {
		name  string
		title string
	}{
		{name: "private", title: "私聊"},
		{name: "groups", title: "群组"},
		{name: "channels", title: "频道"},
	}
	for _, typ := range types {
		settingsCard(c, func() {
			notifyBoolItem(c, p, "notify_"+typ.name+"_enable",
				typ.title+"启用通知", "接收此类对话的通知", typ.name+"-enable", true)
			settingsCardDivider(c, 150)
			notifyBoolItem(c, p, "notify_"+typ.name+"_sound",
				"声音", "此类通知播放提示音", typ.name+"-sound", true)
			settingsCardDivider(c, 150)
			notifyEnumItem(c, p, "notify_"+typ.name+"_tone",
				"提示音", "选择通知铃声", typ.name+"-tone", "default", []notifyOption{
					{value: "default", label: "默认"},
					{value: "chime", label: "清脆"},
					{value: "bell", label: "铃声"},
				})
			settingsCardDivider(c, 150)
			notifyBoolItem(c, p, "notify_"+typ.name+"_per_chat_volume",
				"每个对话音量", "单独设置每个对话的音量", typ.name+"-per-chat-volume", false)
			settingsCardDivider(c, 150)
			notifyEntry(c, p, "notify_"+typ.name+"_exceptions", typ.name+"-exceptions",
				"例外", "为特定对话设置例外", "添加或清除")
		})
	}
}
