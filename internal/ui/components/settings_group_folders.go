package components

import (
	"github.com/egoist/mygo/ui"
)

// FoldersGroupSection 渲染「文件夹」分组（docs/033）。
// 由对应团队在本文件内实现；当前为可编译的占位版本。
func FoldersGroupSection(c *ui.Context, p SettingGroupProps) {
	t := c.Theme()
	settingsCard(c, func() {
		HintSetting(c, "文件夹：设置项实现中（团队占位）")
	})
	_ = t
}
