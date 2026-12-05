// 设置页共用条目骨架（iOS 风格）：入口行、选项行、开关行、文本行。
//
// 这些条目统一走子页面导航（settings_nav.go），不再弹对话框：
//   - settingsNavEntry   → 打开下一层列表 / 输入 / 说明页
//   - settingsChoiceRow  → 打开单选列表页，右侧显示当前值
//   - settingsMultiRow   → 打开多选列表页
//   - settingsPickerRow  → 打开对话选择页（大数据量，可搜索）
//   - settingsInputRow   → 打开单行输入页
//   - settingsInfoRow    → 打开只读说明页
//   - settingsRecordRow  → 打开快捷键录制页
package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// settingsNavEntry 渲染一个「进入下一层页面」的入口行。
// push 负责把目标页面压栈（通常直接用 st.navPushChoice / navPushText 等）。
func settingsNavEntry(c *ui.Context, st *SettingsNavState, label, title, subtitle, trailing string, push func()) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label,
		Trailing: settingsTrailingWithChevron(trailing),
		OnClick:  push,
	})
}

// settingsTrailingWithChevron 给右侧值补上「›」，空值只显示箭头。
func settingsTrailingWithChevron(trailing string) string {
	if trailing == "" {
		return "›"
	}
	if strings.HasSuffix(trailing, "›") {
		return trailing
	}
	return trailing + " ›"
}

// settingsChoiceRow 渲染枚举单选入口：点击进入独立勾选页。
// 当前值取 p.Get(key, def)，若 opts 里找不到则显示第一项。
func settingsChoiceRow(c *ui.Context, st *SettingsNavState, p SettingGroupProps, key, label, title, subtitle string, opts []settingsChoiceOption) {
	registerSettingsChoices(key, opts)
	cur := p.Get(key, "")
	shown := ""
	if len(opts) > 0 {
		shown = opts[0].Label
		for _, o := range opts {
			if o.Value == cur {
				shown = o.Label
				break
			}
		}
	}
	settingsNavEntry(c, st, label, title, subtitle, shown, func() { st.navPushChoice(title, key) })
}

// settingsChoiceRowWithDefault 同 settingsChoiceRow，但显式给出默认值。
func settingsChoiceRowWithDefault(c *ui.Context, st *SettingsNavState, p SettingGroupProps,
	key, label, title, subtitle, def string, opts []settingsChoiceOption) {
	registerSettingsChoices(key, opts)
	cur := p.Get(key, def)
	shown := ""
	if len(opts) > 0 {
		shown = opts[0].Label
		for _, o := range opts {
			if o.Value == cur {
				shown = o.Label
				break
			}
		}
	}
	settingsNavEntry(c, st, label, title, subtitle, shown, func() { st.navPushChoice(title, key) })
}

// settingsMultiRow 渲染多选入口：右侧显示已选数量。
func settingsMultiRow(c *ui.Context, st *SettingsNavState, p SettingGroupProps, key, label, title, subtitle string, opts []settingsMultiOption) {
	registerSettingsMulti(key, opts)
	chosen := make(map[string]bool, len(opts))
	n := 0
	for _, o := range opts {
		if groupBool(p, settingsMultiKey(key, o.Value), false) {
			chosen[o.Value] = true
			n++
		}
	}
	trailing := "未选择"
	if n > 0 {
		trailing = "已选 " + strconv.Itoa(n)
	}
	settingsNavEntry(c, st, label, title, subtitle, trailing, func() { st.navPushMulti(title, key) })
}

// settingsPickerRow 渲染对话选择入口：右侧显示已选对话数量。
func settingsPickerRow(c *ui.Context, st *SettingsNavState, p SettingGroupProps, key, label, title, subtitle string) {
	n := len(settingsPickerSelection(p.Get(key, "")))
	trailing := ""
	if n > 0 {
		trailing = "已选 " + strconv.Itoa(n)
	}
	settingsNavEntry(c, st, label, title, subtitle, trailing, func() { st.navPushPicker(title, key) })
}

// settingsInputRow 渲染单行输入入口：右侧显示当前值（空值显示「未设置」）。
func settingsInputRow(c *ui.Context, st *SettingsNavState, p SettingGroupProps, key, label, title, subtitle, placeholder string) {
	value := strings.TrimSpace(p.Get(key, ""))
	trailing := value
	if trailing == "" {
		trailing = placeholder
	}
	settingsNavEntry(c, st, label, title, subtitle, trailing, func() { st.navPushInput(title, key) })
}

// settingsInfoRow 渲染只读说明入口：点击进入说明页（不再弹「知道了」）。
func settingsInfoRow(c *ui.Context, st *SettingsNavState, label, title, subtitle, body string) {
	settingsNavEntry(c, st, label, title, subtitle, "", func() { st.navPushText(title, body) })
}

// settingsSwitchRow 渲染开关行：开关立即写入设置。
func settingsSwitchRow(c *ui.Context, p SettingGroupProps, key, label, title, subtitle string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label(label + "-switch").Changed() {
				p.Set(key, boolString(value))
			}
		},
	})
}

// boolString 把布尔值转成设置存储用的字符串。
func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// settingsNav 返回本次渲染可用的导航状态；测试中未绑定导航时返回一个临时对象，
// 保证入口行仍然可以安全渲染（压栈不会写回，等价于不可用）。
func settingsNav(p SettingGroupProps) *SettingsNavState {
	if p.Nav != nil {
		return p.Nav
	}
	return new(SettingsNavState)
}

// settingsNavLocal 是页面内部的 ui.Local 副本：以当前导航状态为初值，
// 帧内的压栈 / 返回只改副本，渲染结束后由骨架写回 p.Nav，避免多帧互相覆盖。
func settingsNavLocal(root ui.Element, key string, p SettingGroupProps) *SettingsNavState {
	seed := SettingsNavState{}
	if p.Nav != nil {
		seed = *p.Nav
	}
	return ui.Local(root, key, func() SettingsNavState { return seed })
}

// settingsNavPageView 按栈顶页面类型分发渲染。
// 返回当前层的 SettingsNavState 指针，供骨架把帧内变更（压栈 / 返回）写回上层。
func settingsNavPageView(c *ui.Context, p SettingGroupProps, frame SettingsNavFrame) *SettingsNavState {
	switch frame.Kind {
	case navKindChoice:
		return settingsNavChoicePage(c, p, frame.Value)
	case navKindMulti:
		return settingsNavMultiPage(c, p, frame.Value)
	case navKindPicker:
		return settingsNavPickerPage(c, p, frame.Value)
	case navKindInput:
		return settingsNavInputPage(c, p, frame.Value)
	case navKindText:
		return settingsNavTextPage(c, p, frame.Value)
	case navKindShortcut:
		return settingsNavShortcutPage(c, p, frame.Value)
	default:
		return nil
	}
}

// RenderSettingsNavPage 渲染导航栈顶页面并把帧内变更写回 nav。
// 供 UI 外壳（App）与截图测试在子页面场景下直接驱动，保持与组件测试一致的链路。
func RenderSettingsNavPage(c *ui.Context, p SettingGroupProps, nav *SettingsNavState) {
	if nav == nil || nav.Depth <= 0 {
		return
	}
	if state := settingsNavPageView(c, p, nav.navTop()); state != nil {
		*nav = *state
	}
}
