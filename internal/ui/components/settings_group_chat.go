package components

import (
	"github.com/egoist/mygo/ui"
)

// ChatGroupSection 渲染「聊天设置」分组（docs/033）。
// 由对应团队在本文件内实现；当前为可编译的占位版本。
func ChatGroupSection(c *ui.Context, p SettingGroupProps) {
	t := c.Theme()
	settingsCard(c, func() {
		HintSetting(c, "聊天设置：设置项实现中（团队占位）")
	})
	_ = t
}
