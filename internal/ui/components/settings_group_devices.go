package components

import (
	"github.com/egoist/mygo/ui"
)

// DevicesGroupSection 渲染「设备与通话」分组（docs/033）。
// 由对应团队在本文件内实现；当前为可编译的占位版本。
func DevicesGroupSection(c *ui.Context, p SettingGroupProps) {
	t := c.Theme()
	settingsCard(c, func() {
		HintSetting(c, "设备与通话：设置项实现中（团队占位）")
	})
	_ = t
}
