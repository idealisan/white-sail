package components

import "github.com/egoist/mygo/ui"

// notifyTypeSpec 描述一种「按对话类型」通知页的 id、key 后缀名与标题（docs/033 ①-a）。
type notifyTypeSpec struct {
	id    string
	name  string
	title string
}

// notifyTypeSpecs 私聊/群组/频道三种通知类型页，结构相同、入口标题不同。
var notifyTypeSpecs = []notifyTypeSpec{
	{id: subNotifyTypePrivate, name: "private", title: "私聊"},
	{id: subNotifyTypeGroups, name: "groups", title: "群组"},
	{id: subNotifyTypeChannels, name: "channels", title: "频道"},
}

// NotificationsSubPage 通知子页面（①-a 私聊/群/频道通知类型、①-b 反应通知）。
// 每个叶子页是独立的完整卡片 UI，统一经 SettingGroupProps 读写设置。
func NotificationsSubPage(c *ui.Context, id string, p SettingGroupProps) {
	for _, spec := range notifyTypeSpecs {
		if id == spec.id {
			notifyTypeSubPage(c, spec, p)
			return
		}
	}
	if id == subNotifyReactions {
		notifyReactionsSubPage(c, p)
		return
	}
	settingsCard(c, func() { HintSetting(c, "通知子页 "+id+"（实现中）") })
}

// notifyTypeSubPage 渲染一种对话类型的通知设置页（docs/033 ①-a）：
// 启用通知、声音、提示音、每个对话音量，以及例外管理。
// 控件 Label 带 notify- 前缀，按 name 区分三种类型。
func notifyTypeSubPage(c *ui.Context, spec notifyTypeSpec, p SettingGroupProps) {
	key := func(suffix string) string { return "notify_" + spec.name + "_" + suffix }
	name := func(suffix string) string { return spec.name + "-" + suffix }

	settingsCard(c, func() {
		notifyBoolItem(c, p, key("enable"),
			spec.title+"启用通知", "接收此类对话的通知", name("enable"), true)
		settingsCardDivider(c, settingItemLabelWidth)
		notifyBoolItem(c, p, key("sound"),
			"声音", "此类通知播放提示音", name("sound"), true)
		settingsCardDivider(c, settingItemLabelWidth)
		notifyEnumItem(c, p, key("tone"),
			"提示音", "选择通知铃声", name("tone"), "default", notifyToneOptions())
		settingsCardDivider(c, settingItemLabelWidth)
		notifyBoolItem(c, p, key("per_chat_volume"),
			"每个对话音量", "单独设置每个对话的音量", name("per-chat-volume"), false)
	})

	// 添加例外：弹出选择列表（占位演示，后续接真实会话列表）。
	settingsCard(c, func() {
		addAnchor := ui.Column(c).Fill()
		addOpen := PickDialogOpen(addAnchor, "notify-exc-"+name("add"))
		addAnchor.Children(func() {
			SettingItem(c, SettingItemProps{
				Title: "添加例外", Subtitle: "为特定对话设置通知例外",
				Label: "notify-entry-" + name("add-exception"), Trailing: "›",
				OnClick: func() { *addOpen = true },
			})
		})
		PickDialog(c, addOpen, "选择对话", []string{"示例对话 A", "示例对话 B", "示例群组"}, func(int) {})
		settingsCardDivider(c, settingItemLabelWidth)
		// 清除例外：破坏性操作，二次确认。
		ConfirmEntry(c, "notify-clear-"+name("exc"), "清除所有例外", "删除此类对话的全部通知例外",
			"notify-entry-"+name("clear-exceptions"), "›",
			"清除例外", "清除", "确定清除此类对话的全部通知例外？", true, func() {})
	})
}

// notifyReactionsSubPage 渲染反应通知设置页（docs/033 ①-b）：
// 消息反应/投票表决的可见范围，以及是否显示发送者。
func notifyReactionsSubPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() {
		notifyEnumItem(c, p, keyNotifyReactMessages,
			"消息反应", "谁的反应会通知我", "react-messages", "contacts", notifyVisibilityOptions())
		settingsCardDivider(c, settingItemLabelWidth)
		notifyEnumItem(c, p, keyNotifyReactPolls,
			"投票表决", "谁的投票会通知我", "react-polls", "contacts", notifyVisibilityOptions())
	})
	settingsCard(c, func() {
		notifyBoolItem(c, p, keyNotifyReactSender,
			"显示发送者", "在反应通知中显示发送者", "react-sender", true)
	})
}

// notifyToneOptions 提示音选项（docs/033 ①-a）。
func notifyToneOptions() []notifyOption {
	return []notifyOption{
		{value: "default", label: "默认"},
		{value: "chime", label: "清脆"},
		{value: "bell", label: "铃声"},
	}
}
