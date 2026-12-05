package components

import "github.com/egoist/mygo/ui"

// ChatShortcutsSubPage 聊天子页面（③-a 键盘快捷键）。
func ChatShortcutsSubPage(c *ui.Context, p SettingGroupProps) {
	settingsCard(c, func() { HintSetting(c, "键盘快捷键（实现中）") })
}
