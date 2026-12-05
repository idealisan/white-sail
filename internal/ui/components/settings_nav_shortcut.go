// 设置页快捷键录制页：点开某一行后，这一行直接进入「正在录制」态，
// 用户按下的下一个组合键立即生效并返回，不需要任何弹窗（对照原版设置页）。
//
// 本页不持有 ui.Local 副本：直接读写 p.Nav，避免「页面未挂载时不重建、
// 导航状态被重置」导致点击后无法进入录制态、按键丢失的问题。
package components

import (
	"github.com/egoist/mygo/ui"
)

// settingsNavShortcutPage 渲染快捷键录制页：列出当前项「请按下新的组合键」，
// 按下后写回并返回。
func settingsNavShortcutPage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	st := p.Nav
	if st == nil {
		return nil
	}
	root := ui.Column(c).FillWidth().Label("nav-shortcut-page")
	page := st.navTop()
	def := findChatShortcut(value)
	// 先检测按键：按下有效组合键即写回设置并返回上一页。
	combo, ok := captureChatShortcut(c)
	if ok && def != nil {
		p.Set(def.key, combo)
		st.navPop()
		return st
	}

	root.Children(func() {
		// 这里只保留页面骨架自带的「返回」作为唯一退出路径；
		// 之前额外传了「取消」右上操作，和「返回」等价，导致同一页出现两个退出按钮。
		settingsNavPageFrame(c, page.Title, "", func() { st.navPop() }, nil, func() {
			settingsCard(c, func() {
				title := "快捷键"
				if def != nil {
					title = def.title
				}
				ui.Row(c).Fill().MinHeight(56).Padding(10, 14).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, title).FontSize(14).TextColor(c.Theme().Text).Label("nav-shortcut-target")
						ui.Text(c, "请按下新的组合键").FontSize(12).TextColor(c.Theme().Accent)
					})
					ui.Box(c).Shrink(0).Height(30).Padding(0, 10).Radius(6).
						Border(1, c.Theme().Accent).AlignItems(ui.Center).Justify(ui.Center).
						Children(func() {
							ui.Text(c, "录制中").FontSize(12).TextColor(c.Theme().Accent).
								Label("nav-shortcut-recording")
						})
				})
			})
			HintSetting(c, "按下组合键后立即生效；按 Esc 或「返回」放弃录制。")
		})
	})
	return st
}

// captureChatShortcut 扫描当前帧按下的组合键，返回规范化字符串。
// Esc 交给「返回」按钮处理，不参与录制。
func captureChatShortcut(c *ui.Context) (string, bool) {
	for _, mods := range chatRecordMods {
		for _, key := range chatRecordKeys {
			if key == ui.KeyEscape {
				continue
			}
			if c.Shortcut(mods, key) {
				return chatCombo(mods, key), true
			}
		}
	}
	return "", false
}
