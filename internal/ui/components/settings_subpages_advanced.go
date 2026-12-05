package components

import "github.com/egoist/mygo/ui"

// AdvancedSubPage 高级子页面（⑤-a 本地存储、⑤-b 实验性功能）。
func AdvancedSubPage(c *ui.Context, id string, p SettingGroupProps) {
	settingsCard(c, func() { HintSetting(c, "高级子页 "+id+"（实现中）") })
}
