// 「省电模式」页面（docs/033 主页省电条目 / 高级 → 性能 → 省电模式）。
//
// 对照 Telegram Desktop 的省电设置：直接在设置页里列出各项耗电选项并即时生效，
// 不弹窗、不要求用户去别处逐个调整。每一项都是本地应用级开关。
package components

import (
	"github.com/egoist/mygo/ui"
)

// 「省电模式」分组的扩展设置 key（docs/033 主页条目、docs/034 命名规范）。
const (
	keyPowerAnimation = "power_animation"
	keyPowerStickers  = "power_stickers"
	keyPowerEffects   = "power_effects"
)

// PowerGroupSection 渲染「省电模式」分组（docs/033 主页省电条目）。
// 省电模式通过关闭动画、贴纸与特效来降低耗电，全部为本地应用级设置。
func PowerGroupSection(c *ui.Context, p SettingGroupProps) {
	powerOptionsCards(c, p)
	HintSetting(c, "开启省电模式可降低电量消耗，部分视觉效果将不再播放。")
}

// PowerSubPage 与分组主页内容相同，供「高级 → 省电模式」进入时复用，
// 保证两个入口看到的是同一组开关，而不是一句「请去别处调整」的提示。
func PowerSubPage(c *ui.Context, p SettingGroupProps) {
	powerOptionsCards(c, p)
	HintSetting(c, "省电选项保存在本机，修改后立即生效，无需重启。")
}

// powerOptionsCards 渲染省电选项卡片组。
func powerOptionsCards(c *ui.Context, p SettingGroupProps) {
	settingsSectionHeader(c, "省电选项")
	settingsCard(c, func() {
		settingsSwitchRow(c, p, keyPowerAnimation, "power-item-animation", "动画",
			"关闭界面动画以减少耗电", true)
		settingsCardDivider(c, 142)
		settingsSwitchRow(c, p, keyPowerStickers, "power-item-stickers", "贴纸",
			"停止播放动态贴纸", true)
		settingsCardDivider(c, 142)
		settingsSwitchRow(c, p, keyPowerEffects, "power-item-effects", "特效",
			"关闭消息发送特效", true)
	})
}
