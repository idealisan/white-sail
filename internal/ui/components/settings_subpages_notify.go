package components

import "github.com/egoist/mygo/ui"

// NotificationsSubPage 通知子页面（①-a 私聊/群/频道通知类型、①-b 反应通知）。
func NotificationsSubPage(c *ui.Context, id string, p SettingGroupProps) {
	settingsCard(c, func() { HintSetting(c, "通知子页 "+id+"（实现中）") })
}
