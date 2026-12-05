package components

import (
	"github.com/egoist/mygo/ui"
)

// NotificationsGroupSection 渲染「通知」分组（docs/033）。
// 由对应团队在本文件内实现；当前为可编译的占位版本。
func NotificationsGroupSection(c *ui.Context, p SettingGroupProps) {
	t := c.Theme()
	settingsCard(c, func() {
		HintSetting(c, "通知：设置项实现中（团队占位）")
	})
	_ = t
}
