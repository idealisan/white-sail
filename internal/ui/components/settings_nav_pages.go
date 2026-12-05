// 设置页各种「点开选择」页面的分发：单选、多选、对话选择、单行输入、说明、
// 快捷键录制。全部以独立页面呈现（iOS 风格 Drill-down），不再是弹框。
//
// 页面参数约定（SettingsNavFrame.Value）：
//   - choice：设置键；选项由调用方预先登记在 settingsChoiceRegistry 中
//   - multi：设置键；选项由调用方预先登记在 settingsMultiRegistry 中
//   - picker：设置键（写入逗号分隔的 chat id）
//   - input：设置键；标题即输入框说明
//   - text：说明正文
//   - shortcut：快捷键存储键
package components

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// settingsChoiceOption 是单选页里的一个选项。
type settingsChoiceOption struct {
	Value string
	Label string
	Note  string // 副标题（可选）
}

// settingsMultiOption 是多选页里的一个选项。
type settingsMultiOption struct {
	Value string
	Label string
	Note  string
}

// 选项登记表：键为设置键。分组组件在渲染入口行时登记，选择页渲染时读取。
// 用包级表而非 props 传递，是因为选择页只需知道「这个键有哪些可选值」。
var (
	settingsChoiceRegistry = map[string][]settingsChoiceOption{}
	settingsMultiRegistry  = map[string][]settingsMultiOption{}
)

// registerSettingsChoices 登记单选页选项（每次渲染刷新，条目数量固定）。
func registerSettingsChoices(key string, opts []settingsChoiceOption) {
	settingsChoiceRegistry[key] = opts
}

// registerSettingsMulti 登记多选页选项。
func registerSettingsMulti(key string, opts []settingsMultiOption) {
	settingsMultiRegistry[key] = opts
}

// settingsNavChoicePage 渲染单选列表页：点选即写回并返回上一页。
func settingsNavChoicePage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	root := ui.Column(c).FillWidth().Label("nav-choice-page")
	st := settingsNavLocal(root, "nav-choice", p)
	if st == nil {
		return nil
	}
	page := st.navTop()
	opts := settingsChoiceRegistry[value]
	current := p.Get(value, "")
	root.Children(func() {
		settingsNavPageFrame(c, page.Title, "", func() { st.navPop() }, nil, func() {
			if len(opts) == 0 {
				settingsCard(c, func() { HintSetting(c, "该设置暂无可选值。") })
				return
			}
			settingsCard(c, func() {
				for i, opt := range opts {
					if i > 0 {
						settingsCardDivider(c, settingItemLabelWidth)
					}
					opt := opt
					settingsNavCheckRow(c, "nav-choice-item-"+opt.Value, opt.Label, opt.Note, "",
						opt.Value == current, func() {
							p.Set(value, opt.Value)
							if st.OnChoice != nil {
								st.OnChoice(value, opt.Value)
							}
							st.navPop()
						})
				}
			})
			settingsUnderHeaderHint(c)
		})
	})
	return st
}

// settingsNavMultiPage 渲染多选列表页：勾选立即写回，右上角「完成」返回。
// 多选项的存储：每个值对应一个开关键 "<key>::<value>"，值为 "true"/"false"。
func settingsNavMultiPage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	root := ui.Column(c).FillWidth().Label("nav-multi-page")
	st := settingsNavLocal(root, "nav-multi", p)
	if st == nil {
		return nil
	}
	page := st.navTop()
	opts := settingsMultiRegistry[value]
	root.Children(func() {
		settingsNavPageFrame(c, page.Title, "完成", func() { st.navPop() }, func() { st.navPop() }, func() {
			if len(opts) == 0 {
				settingsCard(c, func() { HintSetting(c, "该设置暂无可选项。") })
				return
			}
			settingsCard(c, func() {
				for i, opt := range opts {
					if i > 0 {
						settingsCardDivider(c, settingItemLabelWidth)
					}
					opt := opt
					key := settingsMultiKey(value, opt.Value)
					on := groupBool(p, key, false)
					settingsNavCheckRow(c, "nav-multi-item-"+opt.Value, opt.Label, opt.Note, "", on,
						func() {
							if on {
								p.Set(key, "false")
								return
							}
							p.Set(key, "true")
						})
				}
			})
			settingsUnderHeaderHint(c)
		})
	})
	return st
}

// settingsMultiKey 返回多选值对应的设置键。
func settingsMultiKey(key, value string) string {
	return key + "::" + value
}

// settingsNavInputPage 渲染单行输入页：顶部「‹ 返回 | 标题 | 保存」，
// 下面是说明文字 + 一个占满宽度的输入框（iOS 设置里编辑单项的形态）。
func settingsNavInputPage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	root := ui.Column(c).FillWidth().Label("nav-input-page")
	st := settingsNavLocal(root, "nav-input", p)
	stv := ui.Local(root, "nav-input-value", func() string { return "" })
	if st == nil || stv == nil {
		return nil
	}
	page := st.navTop()
	save := func() {
		p.Set(value, *stv)
		st.navPop()
	}
	root.Children(func() {
		settingsNavPageFrame(c, page.Title, "保存", func() { st.navPop() }, save, func() {
			settingsCard(c, func() {
				ui.Column(c).Gap(8).Padding(10, 0).Children(func() {
					ui.TextInput(c, stv).Placeholder("输入" + page.Title).
						FillWidth().MinHeight(38).Label("nav-input-field")
				})
			})
			HintSetting(c, "修改会立即保存到本机设置。")
		})
	})
	return st
}

// settingsNavTextPage 渲染说明页：标题 + 长说明 + 返回。用于本客户端暂不具备
// 平台/服务端能力的功能，代替「知道了」之类的提示弹层。
func settingsNavTextPage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	root := ui.Column(c).FillWidth().Label("nav-text-page")
	st := settingsNavLocal(root, "nav-text", p)
	if st == nil {
		return nil
	}
	page := st.navTop()
	root.Children(func() {
		settingsNavPageFrame(c, page.Title, "", func() { st.navPop() }, nil, func() {
			settingsCard(c, func() {
				body := value
				if strings.TrimSpace(body) == "" {
					body = "该功能在本客户端暂未接入。"
				}
				ui.Text(c, body).FontSize(13).TextColor(c.Theme().TextMuted).
					MaxLines(0).Padding(12, 0).Label("nav-text-body")
			})
			settingsUnderHeaderHint(c)
		})
	})
	return st
}

// settingsChoiceOptions 把 (label,value) 对转为单选选项列表，保持调用顺序。
func settingsChoiceOptions(pairs []struct{ Label, Value string }) []settingsChoiceOption {
	out := make([]settingsChoiceOption, 0, len(pairs))
	for _, pair := range pairs {
		out = append(out, settingsChoiceOption{Label: pair.Label, Value: pair.Value})
	}
	return out
}

// sortedMultiValues 把当前生效的多选值按字典序排序（用于展示）。
func sortedMultiValues(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for v, on := range m {
		if on {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}
