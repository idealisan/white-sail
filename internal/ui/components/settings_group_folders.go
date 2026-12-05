package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// foldersOption 把文件夹视图设置的显示文案与持久化值配对。
type foldersOption struct {
	display string
	value   string
}

// foldersSwitchRow 渲染文件夹分组的开关条目。
// 控件 Label 带 folders-switch- 前缀，整行 Label 以 -row 结尾。
func foldersSwitchRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label(label).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// foldersChoiceRow 渲染文件夹分组的单选条目；存储的是选项的 value。
func foldersChoiceRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label string, options []foldersOption, def string) {
	if len(options) == 0 {
		return
	}
	selected := 0
	current := p.Get(key, def)
	for i, option := range options {
		if option.value == current {
			selected = i
			break
		}
	}
	displays := make([]string, 0, len(options))
	for _, option := range options {
		displays = append(displays, option.display)
	}
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if len(options) <= 4 {
				if ui.Segmented(c, &selected, displays...).Label(label).Changed() {
					p.Set(key, options[clampIndex(selected, len(options))].value)
				}
				return
			}
			cur := displays[clampIndex(selected, len(options))]
			if ui.Select(c, &cur, displays).Label(label).Changed() {
				for i, display := range displays {
					if display == cur {
						selected = i
						break
					}
				}
				p.Set(key, options[clampIndex(selected, len(options))].value)
			}
		},
	})
}

// foldersInputRow 渲染文件夹分组的文本输入条目。
func foldersInputRow(c *ui.Context, p SettingGroupProps, title, subtitle, key, label, placeholder, def string) {
	value := p.Get(key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label + "-row",
		Control: func(c *ui.Context) {
			if ui.TextInput(c, &value).Placeholder(placeholder).Width(150).Label(label).Changed() {
				p.Set(key, value)
			}
		},
	})
}

// foldersInfoRow 渲染无控件的展示/入口行（如新建文件夹入口）。
func foldersInfoRow(c *ui.Context, label, title, subtitle, trailing string) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: label, Trailing: trailing,
	})
}

// FoldersGroupSection 渲染「文件夹」分组（docs/033 第④节）。
// 包含文件夹列表展示、新建入口、标签开关与视图模式；子页面以同分组卡片区块呈现。
func FoldersGroupSection(c *ui.Context, p SettingGroupProps) {
	HintSetting(c, "文件夹按类别整理聊天，只有符合条件的对话才会显示在对应文件夹中。")

	// 文件夹列表展示与新建入口。
	settingsCard(c, func() {
		foldersInfoRow(c, "folders-detail-new-folder", "新建文件夹", "添加一个自定义文件夹", "+")
		settingsCardDivider(c, 142)
		foldersInfoRow(c, "folders-detail-recommended", "推荐文件夹", "使用预设的文件夹模板", "›")
	})

	// 文件夹列表内容：名称、颜色、包含的聊天；增删改以子页面入口呈现。
	settingsCard(c, func() {
		foldersInfoRow(c, "folders-detail-list", "文件夹列表", "管理已有文件夹", "›")
		settingsCardDivider(c, 142)
		foldersInputRow(c, p, "新文件夹名称", "新建文件夹时使用的名称", "folders_new_name",
			"folders-input-new-name", "输入文件夹名称", "")
		settingsCardDivider(c, 142)
		foldersChoiceRow(c, p, "新文件夹颜色", "新建文件夹的标记颜色", "folders_new_color",
			"folders-choice-new-color",
			[]foldersOption{{"蓝色", "blue"}, {"红色", "red"}, {"绿色", "green"}, {"紫色", "purple"}, {"橙色", "orange"}}, "blue")
		settingsCardDivider(c, 142)
		foldersInfoRow(c, "folders-detail-included-chats", "包含的聊天", "选择要加入文件夹的对话", "›")
		settingsCardDivider(c, 142)
		foldersInfoRow(c, "folders-detail-excluded-chats", "排除的聊天", "选择要从文件夹排除的对话", "›")
	})

	// 标签：开关与相关编辑入口。
	settingsCard(c, func() {
		foldersSwitchRow(c, p, "启用标签", "为聊天添加标签进行分类", "folders_tags_enabled",
			"folders-switch-tags-enabled", false)
		settingsCardDivider(c, 142)
		foldersInfoRow(c, "folders-detail-manage-tags", "管理标签", "编辑与整理已有标签", "›")
	})
	HintSetting(c, "标签功能仅在支持标签的账号下可用。")

	// 视图：标签栏方向与标签显示模式。
	settingsCard(c, func() {
		foldersChoiceRow(c, p, "标签栏方向", "文件夹标签栏的排列方向", "folders_tab_bar_orientation",
			"folders-choice-tab-bar-orientation",
			[]foldersOption{{"垂直", "vertical"}, {"水平", "horizontal"}}, "vertical")
		settingsCardDivider(c, 142)
		foldersChoiceRow(c, p, "标签显示模式", "标签栏中显示的内容", "folders_view_mode",
			"folders-choice-view-mode",
			[]foldersOption{{"默认", "default"}, {"仅文本", "text"}, {"文本加图标", "text_icon"}, {"仅图标", "icon"}}, "default")
	})

	// 二级内容：标签顺序与显示设置。
	settingsCard(c, func() {
		foldersInfoRow(c, "folders-detail-tab-order", "标签顺序", "调整文件夹标签的排列顺序", "›")
		settingsCardDivider(c, 142)
		foldersSwitchRow(c, p, "显示未读计数", "在标签上显示未读消息数", "folders_show_unread_count",
			"folders-switch-show-unread-count", true)
		settingsCardDivider(c, 142)
		foldersSwitchRow(c, p, "显示静音文件夹", "在标签栏显示已静音的文件夹", "folders_show_muted",
			"folders-switch-show-muted", true)
	})
}
