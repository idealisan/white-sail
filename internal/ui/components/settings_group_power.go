package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 「省电模式」分组的扩展设置 key（docs/033 主页条目、docs/034 命名规范）。
const (
	keyPowerAnimation = "power_animation"
	keyPowerStickers  = "power_stickers"
	keyPowerEffects   = "power_effects"
)

// powerSwitchRow 渲染「省电模式」分组内的开关条目，Label 统一用 power- 前缀定位。
func powerSwitchRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "power-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("power-switch-" + slug).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// PowerGroupSection 渲染「省电模式」分组（docs/033 主页省电条目）。
// 省电模式通过关闭动画、贴纸与特效来降低耗电，全部为本地应用级设置。
func PowerGroupSection(c *ui.Context, p SettingGroupProps) {
	settingsSectionHeader(c, "省电模式")
	settingsCard(c, func() {
		powerSwitchRow(c, p, keyPowerAnimation, "动画",
			"关闭界面动画以减少耗电", "animation", true)
		settingsCardDivider(c, 142)
		powerSwitchRow(c, p, keyPowerStickers, "贴纸",
			"停止播放动态贴纸", "stickers", true)
		settingsCardDivider(c, 142)
		powerSwitchRow(c, p, keyPowerEffects, "特效",
			"关闭消息发送特效", "effects", true)
	})

	HintSetting(c, "开启省电模式可降低电量消耗，部分视觉效果将不再播放。")
}
