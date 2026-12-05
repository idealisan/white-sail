// Package components：设置条目组件（docs/032）。
//
// 这一层是「复合组件」：内部复用 mygo 的原子控件（Switch / Segmented /
// Checkbox / TextInput / Text），只负责把「标题 + 说明 + 控件」拼成统一
// 的设置行，保证行高、对齐、标签宽度一致。跨帧可变状态由上层经指针传入。
package components

import (
	"github.com/egoist/mygo/ui"
)

// settingItemLabelWidth 是设置条目左侧文字列的固定宽度（DIP）。
// 所有条目统一它，避免各 Section 出现 90 / 110 两种宽度导致的参差。
const settingItemLabelWidth = 150

// SettingItemProps 是通用设置条目（SettingItem）的 props。
type SettingItemProps struct {
	Title    string              // 主标题（必填）
	Subtitle string              // 灰色说明文字（可选）
	Label    string              // 无障碍名称（不显示）：整行的稳定定位标签
	Control  func(c *ui.Context) // 右侧控件（Switch / Segmented / …），可选
	Trailing string              // 右侧纯文字（如「修改 ›」），Control 为空时用
	OnClick  func()              // 整行点击（可选，如跳转子页）
}

// SettingItem 渲染一行统一的设置条目：左侧「标题（+ 副标题）」，右侧控件。
// 整行宽度 Fill 跟随父容器（父容器受 ContentColumn 的 min/max 约束）。
func SettingItem(c *ui.Context, p SettingItemProps) {
	t := c.Theme()
	row := ui.Row(c).Fill().MinHeight(56).Padding(10, 16).
		AlignItems(ui.Center).Gap(12)
	if p.Label != "" {
		row.Label(p.Label)
	}
	if p.OnClick != nil {
		row.Cursor(ui.CursorPointer)
	}
	row.Children(func() {
		// 左侧文字列：标题 + 可选副标题。
		ui.Column(c).Width(settingItemLabelWidth).Gap(3).Children(func() {
			ui.Text(c, p.Title).FontSize(14).TextColor(t.Text).
				MaxLines(1).Ellipsis("...")
			if p.Subtitle != "" {
				ui.Text(c, p.Subtitle).FontSize(11).TextColor(t.TextMuted).
					MaxLines(2).Ellipsis("...")
			}
		})
		// 右侧：控件或纯文字，右对齐并吃掉剩余空间。
		ui.Row(c).Fill().Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if p.Control != nil {
				p.Control(c)
			} else if p.Trailing != "" {
				ui.Text(c, p.Trailing).FontSize(13).TextColor(t.TextMuted).
					MaxLines(1).Ellipsis("...")
			}
		})
	})
	if p.OnClick != nil && row.Clicked() {
		p.OnClick()
	}
}

// SwitchSettingProps 是开关条目的 props。
type SwitchSettingProps struct {
	Title, Subtitle string
	Value           *bool
	OnChanged       func(on bool)
}

// SwitchSetting 开关条目：标题 + 说明 + mygo Switch。
// 控件值由上层经 Value 指针持有；Changed 在 build 阶段判定并上抛。
func SwitchSetting(c *ui.Context, p SwitchSettingProps) {
	if p.Value == nil {
		return
	}
	SettingItem(c, SettingItemProps{
		Title: p.Title, Subtitle: p.Subtitle, Label: "setting-item-" + p.Title,
		Control: func(c *ui.Context) {
			if ui.Switch(c, p.Value).Label("switch-"+p.Title).Changed() && p.OnChanged != nil {
				p.OnChanged(*p.Value)
			}
		},
	})
}

// ChoiceSettingProps 是多选一条目的 props。
type ChoiceSettingProps struct {
	Title, Subtitle string
	Options         []string
	Selected        *int
	OnChanged       func(index int)
}

// ChoiceSetting 多选一条目：标题 + 说明 + Segmented（选项 ≤ 4）或 Select。
func ChoiceSetting(c *ui.Context, p ChoiceSettingProps) {
	if p.Selected == nil || len(p.Options) == 0 {
		return
	}
	SettingItem(c, SettingItemProps{
		Title: p.Title, Subtitle: p.Subtitle, Label: "setting-item-" + p.Title,
		Control: func(c *ui.Context) {
			if len(p.Options) <= 4 {
				if ui.Segmented(c, p.Selected, p.Options...).Label("choice-"+p.Title).Changed() && p.OnChanged != nil {
					p.OnChanged(*p.Selected)
				}
				return
			}
			// 选项多时用 Select：把 *int（下标）映射到字符串。
			cur := p.Options[clampIndex(*p.Selected, len(p.Options))]
			if ui.Select(c, &cur, p.Options).Label("choice-" + p.Title).Changed() {
				for i, o := range p.Options {
					if o == cur {
						*p.Selected = i
						break
					}
				}
				if p.OnChanged != nil {
					p.OnChanged(*p.Selected)
				}
			}
		},
	})
}

// MultiChoiceSettingProps 是多选多条目的 props。
type MultiChoiceSettingProps struct {
	Title, Subtitle string
	Options         []string
	Values          []bool
	OnChanged       func(index int, checked bool)
}

// MultiChoiceSetting 多选多条目：标题 + 说明 + 一组 Checkbox。
// Values 长度需与 Options 一致；变化经 OnChanged 上抛。
func MultiChoiceSetting(c *ui.Context, p MultiChoiceSettingProps) {
	SettingItem(c, SettingItemProps{
		Title: p.Title, Subtitle: p.Subtitle, Label: "setting-item-" + p.Title,
		Control: func(c *ui.Context) {
			ui.Row(c).Gap(14).Wrap().Children(func() {
				for i, opt := range p.Options {
					if i >= len(p.Values) {
						break
					}
					i := i
					if ui.Checkbox(c, &p.Values[i], opt).Label("checkbox-"+p.Title+"-"+opt).Changed() && p.OnChanged != nil {
						p.OnChanged(i, p.Values[i])
					}
				}
			})
		},
	})
}

// InputSettingProps 是文本输入条目的 props。
type InputSettingProps struct {
	Title, Subtitle string
	Value           *string
	Placeholder     string
	OnChanged       func(value string)
}

// InputSetting 文本输入条目：标题 + 说明 + TextInput。
func InputSetting(c *ui.Context, p InputSettingProps) {
	if p.Value == nil {
		return
	}
	SettingItem(c, SettingItemProps{
		Title: p.Title, Subtitle: p.Subtitle, Label: "setting-item-" + p.Title,
		Control: func(c *ui.Context) {
			if ui.TextInput(c, p.Value).Placeholder(p.Placeholder).Width(220).Label("input-"+p.Title).Changed() && p.OnChanged != nil {
				p.OnChanged(*p.Value)
			}
		},
	})
}

// DetailSettingProps 是「详情编辑」条目（iOS 风格）的 props。
type DetailSettingProps struct {
	Title, Subtitle string
	Value           string
	ValueLabel      string             // 无障碍名称：右侧当前值的文本
	ValueMaxRunes   int                // 值显示的最大字符数（超出首尾保留、中间省略）；0 用默认
	Placeholder     string             // 编辑框占位提示
	SaveTitle       string             // 编辑层标题（默认「编辑<标题>」）
	OnSave          func(value string) // 保存回调（可选；先只走 UI，不接真实数据）
	// Validate 可选：返回非空字符串表示校验失败，弹层不关闭并显示该错误（审计报告 C2）。
	Validate func(value string) string
}

// credentialEditorState 是 DetailSetting 跨帧持有的局部状态（用 ui.Local 绑定到行元素）。
type credentialEditorState struct {
	Open  bool
	Value string
	Error string
}

// DetailSetting 渲染 iOS/iPadOS 风格的「› 箭头行」：整行可点，点击后弹出 Modal
// 悬浮层编辑，层内有 TextInput + 取消/保存。不在设置页放「修改」按钮。
//
// 局部状态用 ui.Local 绑定到行元素，随元素跨帧存在、元素移除时自动清理。
func DetailSetting(c *ui.Context, p DetailSettingProps) {
	t := c.Theme()
	row := ui.Box(c).Fill().MinHeight(56).Padding(10, 16).Cursor(ui.CursorPointer).
		AlignItems(ui.Center).Label("detail-" + p.Title)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	st := ui.Local(row, "detail-editor", func() credentialEditorState {
		return credentialEditorState{Value: p.Value}
	})

	row.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Width(settingItemLabelWidth).Gap(3).Children(func() {
				ui.Text(c, p.Title).FontSize(14).TextColor(t.Text).MaxLines(1).Ellipsis("...")
				if p.Subtitle != "" {
					ui.Text(c, p.Subtitle).FontSize(11).TextColor(t.TextMuted).MaxLines(2).Ellipsis("...")
				}
			})
			ui.Row(c).Fill().Justify(ui.End).AlignItems(ui.Center).Children(func() {
				label := p.ValueLabel
				if label == "" {
					label = "value-" + p.Title
				}
				// 值文本不加 Label（Label 会替换显示文本）；用 Box.Label 定位。
				// 长值（如 api_hash）首尾保留、中间省略，避免窄屏撑破布局。
				maxRunes := p.ValueMaxRunes
				if maxRunes <= 0 {
					maxRunes = 20
				}
				ui.Box(c).Label(label).Children(func() {
					ui.Text(c, middleEllipsis(p.Value, maxRunes)).FontSize(13).
						TextColor(t.TextMuted).MaxLines(1).Ellipsis("...")
				})
				ui.Text(c, "›").FontSize(18).TextColor(t.TextMuted)
			})
		})
	})
	if row.Clicked() {
		st.Open = true
		st.Value = p.Value
	}

	// 编辑悬浮层：Modal 自带遮罩与居中；绑在行元素上的状态跨帧保持。
	title := p.SaveTitle
	if title == "" {
		title = "编辑" + p.Title
	}
	// Modal 自带白色圆角面板（t.Background + Radius + Shadow + Padding），
	// 不要在里面再套一层带背景/圆角的容器，否则会出现「外白内灰」两层。
	ui.Modal(c, &st.Open, func() {
		ui.Column(c).Width(320).Gap(14).Children(func() {
			ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.TextInput(c, &st.Value).Placeholder(p.Placeholder).Label("editor-" + p.Title)
			if st.Error != "" {
				ui.Text(c, st.Error).FontSize(12).TextColor(t.Danger).Label("editor-error-" + p.Title)
			}
			ui.Row(c).Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "取消").Label("editor-cancel-" + p.Title).Clicked() {
					st.Open = false
					st.Error = ""
				}
				if ui.Button(c, "保存").Label("editor-save-" + p.Title).Clicked() {
					// 校验通过才关闭并保存；失败留在弹层内显示错误，避免静默失败。
					if p.Validate != nil {
						if msg := p.Validate(st.Value); msg != "" {
							st.Error = msg
							return
						}
					}
					st.Error = ""
					st.Open = false
					if p.OnSave != nil {
						p.OnSave(st.Value)
					}
				}
			})
		})
	})
}

// HintSetting 渲染纯提示文本条目（整行灰色小字）。
func HintSetting(c *ui.Context, text string) {
	t := c.Theme()
	ui.Row(c).Fill().Padding(4, 16).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(t.TextMuted).MaxLines(0)
	})
}

// SettingsShowcase 把 5 种设置条目集中渲染，用于 UI 走查（docs/032）。
// 全部用局部合成状态，只验证视觉效果，不接任何真实数据。
func SettingsShowcase(c *ui.Context) {
	notify := true
	theme := 2
	multi := []bool{true, false, true}
	apiID := "1234567"

	ContentColumn(c, ContentColumnProps{Label: "content-column", Build: func(c *ui.Context) {
		ui.Column(c).Fill().Padding(28, 32).Gap(16).Children(func() {
			ui.Text(c, "设置条目一览（UI 走查）").FontSize(24).FontWeight(600).
				TextColor(c.Theme().Text)

			settingsCard(c, func() {
				SwitchSetting(c, SwitchSettingProps{
					Title: "系统通知", Subtitle: "接收新消息的桌面提醒", Value: &notify,
				})
				settingsCardDivider(c, 142)
				ChoiceSetting(c, ChoiceSettingProps{
					Title: "主题模式", Subtitle: "选项少 → Segmented",
					Options: []string{"浅色", "深色", "跟随系统"}, Selected: &theme,
				})
				settingsCardDivider(c, 142)
				ChoiceSetting(c, ChoiceSettingProps{
					Title: "消息字体", Subtitle: "选项多 → Select",
					Options: []string{"12", "13", "14", "15", "16", "17", "18"}, Selected: &theme,
				})
			})

			settingsCard(c, func() {
				MultiChoiceSetting(c, MultiChoiceSettingProps{
					Title: "通知内容", Subtitle: "多选多 → Checkbox 组",
					Options: []string{"消息预览", "发送者", "群名称"}, Values: multi,
				})
				settingsCardDivider(c, 142)
				InputSetting(c, InputSettingProps{
					Title: "API ID", Subtitle: "文本输入", Value: &apiID,
					Placeholder: "输入 api_id",
				})
			})

			HintSetting(c, "提示文本：修改凭据后需要重新启动应用。")
		})
	}})
}

// middleEllipsis 在值过长时保留首尾、中间用三个点省略，避免长串（如 api_hash）
// 在窄屏把整行撑破。max 为期望的最大字符数（含省略号）。
func middleEllipsis(s string, max int) string {
	r := []rune(s)
	if len(r) <= max || max < 5 {
		return s
	}
	const ellipsis = "..."
	head := (max - len(ellipsis) + 1) / 2
	tail := max - len(ellipsis) - head
	return string(r[:head]) + ellipsis + string(r[len(r)-tail:])
}

func clampIndex(i, n int) int {
	if n <= 0 {
		return 0
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}
