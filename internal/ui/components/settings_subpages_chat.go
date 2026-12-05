package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// chatShortcutDef 描述一个可重录的快捷键条目。
// key 是 SQLite 扩展设置的存储键（docs/034：小写下划线、chat_ 前缀）。
type chatShortcutDef struct {
	group string // 分组名
	title string // 条目名称
	key   string // 存储键
	def   string // 默认组合键
}

// chatShortcutDefs 是 docs/033 ③-a 的代表性快捷键列表。
// 每个分组列出若干常用项，覆盖常规、导航、文件夹、消息、编辑器、音视频与播放器。
var chatShortcutDefs = []chatShortcutDef{
	{"常规", "关闭窗口", "chat_shortcut_close", chatCombo(ui.Ctrl, ui.KeyW)},
	{"常规", "锁定界面", "chat_shortcut_lock", chatCombo(ui.Ctrl, ui.KeyL)},
	{"常规", "最小化窗口", "chat_shortcut_minimize", chatCombo(ui.Ctrl, ui.KeyM)},
	{"常规", "搜索", "chat_shortcut_search", chatCombo(ui.Ctrl, ui.KeyF)},

	{"聊天导航", "上一个聊天", "chat_shortcut_prev_chat", chatCombo(ui.Alt, ui.KeyUp)},
	{"聊天导航", "下一个聊天", "chat_shortcut_next_chat", chatCombo(ui.Alt, ui.KeyDown)},
	{"聊天导航", "第一个聊天", "chat_shortcut_first_chat", chatCombo(ui.Alt, ui.KeyHome)},
	{"聊天导航", "最后一个聊天", "chat_shortcut_last_chat", chatCombo(ui.Alt, ui.KeyEnd)},
	{"聊天导航", "跳到自己的聊天", "chat_shortcut_saved_messages", chatCombo(ui.Ctrl, ui.Key0)},

	{"文件夹与归档", "显示文件夹", "chat_shortcut_show_folders", chatCombo(ui.Ctrl|ui.Shift, ui.KeyF)},
	{"文件夹与归档", "上一个文件夹", "chat_shortcut_prev_folder", chatCombo(ui.Ctrl|ui.Shift, ui.KeyUp)},
	{"文件夹与归档", "下一个文件夹", "chat_shortcut_next_folder", chatCombo(ui.Ctrl|ui.Shift, ui.KeyDown)},
	{"文件夹与归档", "归档对话", "chat_shortcut_archive", chatCombo(ui.Ctrl, ui.KeyE)},

	{"消息操作", "标记已读", "chat_shortcut_mark_read", chatCombo(ui.Ctrl|ui.Shift, ui.KeyR)},
	{"消息操作", "定时发送", "chat_shortcut_schedule", chatCombo(ui.Ctrl|ui.Shift, ui.KeyS)},
	{"消息操作", "仅发送", "chat_shortcut_send_only", chatCombo(ui.Ctrl, ui.KeyEnter)},
	{"消息操作", "静音发送", "chat_shortcut_send_silent", chatCombo(ui.Ctrl|ui.Shift, ui.KeyM)},

	{"AI 与编辑器", "AI 撰写", "chat_shortcut_ai_write", chatCombo(ui.Ctrl|ui.Shift, ui.KeyI)},
	{"AI 与编辑器", "富文本格式", "chat_shortcut_rich_text", chatCombo(ui.Ctrl|ui.Shift, ui.KeyB)},
	{"AI 与编辑器", "链接预览", "chat_shortcut_link_preview", chatCombo(ui.Ctrl|ui.Shift, ui.KeyL)},

	{"语音与视频", "录制语音消息", "chat_shortcut_record_voice", chatCombo(ui.Ctrl|ui.Shift, ui.KeyV)},
	{"语音与视频", "录制视频消息", "chat_shortcut_record_video", chatCombo(ui.Ctrl|ui.Shift, ui.KeyN)},

	{"媒体播放器", "全屏播放", "chat_shortcut_fullscreen", chatCombo(0, ui.KeyF11)},
	{"媒体播放器", "播放或暂停", "chat_shortcut_play_pause", chatCombo(0, ui.KeySpace)},
	{"媒体播放器", "上一个媒体", "chat_shortcut_prev_media", chatCombo(ui.Ctrl, ui.KeyLeft)},
	{"媒体播放器", "下一个媒体", "chat_shortcut_next_media", chatCombo(ui.Ctrl, ui.KeyRight)},
}

// chatShortcutsState 是子页跨帧持有的局部状态。
// query 为搜索词，recording 为正在重录的存储键，recordingOpen 控制录制弹层。
type chatShortcutsState struct {
	query         string
	recording     string
	recordingOpen bool
}

// ChatShortcutsSubPage 聊天子页面（③-a 键盘快捷键）。
// 搜索框过滤条目；每组条目可点击重录；底部按钮重置为默认值。
func ChatShortcutsSubPage(c *ui.Context, p SettingGroupProps) {
	root := ui.Box(c).Label("chat-shortcuts-root")
	st := ui.Local(root, "chat-shortcuts-state", func() chatShortcutsState { return chatShortcutsState{} })
	if st == nil {
		return
	}
	root.Children(func() {
		// 搜索框：按条目名称、分组名或当前组合键过滤。
		ui.Row(c).Fill().Padding(10, 16).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "搜索").FontSize(13).TextColor(c.Theme().Text)
			ui.TextInput(c, &st.query).Placeholder("输入快捷键名称或分组").Width(260).
				Label("chat-shortcuts-search")
		})
		HintSetting(c, "点击条目后按下新的按键即可重新录制；重置会恢复全部默认值。")

		// 按分组渲染可重录的条目。
		visible := filterChatShortcuts(st.query)
		for _, group := range chatShortcutGroups() {
			items := make([]chatShortcutDef, 0, len(visible))
			for _, def := range visible {
				if def.group == group {
					items = append(items, def)
				}
			}
			if len(items) == 0 {
				continue
			}
			ui.Text(c, group).FontSize(13).FontWeight(600).TextColor(c.Theme().TextMuted).
				Padding(6, 16, 0, 16).Label("chat-shortcuts-group-" + group)
			settingsCard(c, func() {
				for i, def := range items {
					if i > 0 {
						settingsCardDivider(c, settingItemLabelWidth)
					}
					def := def
					combo := p.Get(def.key, def.def)
					SettingItem(c, SettingItemProps{
						Title:    def.title,
						Label:    "chat-shortcut-row-" + def.key,
						Trailing: combo + "  ›",
						OnClick: func() {
							st.recording = def.key
							st.recordingOpen = true
						},
					})
				}
			})
		}
		if len(visible) == 0 {
			HintSetting(c, "没有匹配的快捷键。")
		}

		// 重置为默认值：逐项写回默认组合键。
		reset := ui.Button(c, "重置为默认值").Label("chat-shortcuts-reset")
		if reset.Clicked() {
			for _, def := range chatShortcutDefs {
				p.Set(def.key, def.def)
			}
		}

		// 录制弹层：扫描候选组合，捕获用户刚按下的键。
		ui.Modal(c, &st.recordingOpen, func() {
			ui.Column(c).Width(320).Gap(14).Children(func() {
				ui.Text(c, "录制快捷键").FontSize(18).FontWeight(600).TextColor(c.Theme().Text)
				if target := findChatShortcut(st.recording); target != nil {
					ui.Text(c, target.title).FontSize(13).TextColor(c.Theme().TextMuted)
				}
				ui.Text(c, "请按下新的组合键，按 Esc 取消。").FontSize(12).TextColor(c.Theme().TextMuted)
				recordChatShortcut(c, p, st)
				if ui.Button(c, "取消").Label("chat-shortcuts-record-cancel").Clicked() {
					st.recordingOpen = false
					st.recording = ""
				}
			})
		})
	})
}

// recordChatShortcut 在录制弹层内检测按下的键并写入设置。
// mygo 的 Shortcut 需要逐组合注册，这里遍历常用按键与修饰键组合。
func recordChatShortcut(c *ui.Context, p SettingGroupProps, st *chatShortcutsState) {
	for _, mods := range chatRecordMods {
		for _, key := range chatRecordKeys {
			if !c.Shortcut(mods, key) {
				continue
			}
			if st.recording != "" {
				p.Set(st.recording, chatCombo(mods, key))
			}
			st.recordingOpen = false
			st.recording = ""
			return
		}
	}
}

// filterChatShortcuts 按搜索词过滤快捷键条目，匹配名称、分组或组合键。
func filterChatShortcuts(query string) []chatShortcutDef {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return chatShortcutDefs
	}
	out := make([]chatShortcutDef, 0, len(chatShortcutDefs))
	for _, def := range chatShortcutDefs {
		if strings.Contains(strings.ToLower(def.title), q) ||
			strings.Contains(strings.ToLower(def.group), q) ||
			strings.Contains(strings.ToLower(def.def), q) {
			out = append(out, def)
		}
	}
	return out
}

// chatShortcutGroups 按定义顺序返回不重复的分组名。
func chatShortcutGroups() []string {
	groups := make([]string, 0, 8)
	seen := map[string]bool{}
	for _, def := range chatShortcutDefs {
		if !seen[def.group] {
			seen[def.group] = true
			groups = append(groups, def.group)
		}
	}
	return groups
}

// findChatShortcut 按存储键查找定义。
func findChatShortcut(key string) *chatShortcutDef {
	for i := range chatShortcutDefs {
		if chatShortcutDefs[i].key == key {
			return &chatShortcutDefs[i]
		}
	}
	return nil
}

// chatRecordMods 是录制时支持的修饰键组合；0 表示无修饰键。
var chatRecordMods = []ui.Modifiers{
	0, ui.Shift, ui.Ctrl, ui.Alt, ui.Super,
	ui.Ctrl | ui.Shift, ui.Ctrl | ui.Alt, ui.Ctrl | ui.Super,
	ui.Alt | ui.Shift, ui.Super | ui.Shift,
}

// chatRecordKeys 是录制时支持的按键；Esc 留给弹层取消，不参与录制。
var chatRecordKeys = []ui.Key{
	ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI,
	ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM, ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR,
	ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ,
	ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9,
	ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
	ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12,
	ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd,
	ui.KeyEnter, ui.KeySpace, ui.KeyTab, ui.KeyBackspace, ui.KeyDelete,
}

// chatCombo 生成规范化的组合键字符串，如 "Ctrl+Shift+F"。
func chatCombo(mods ui.Modifiers, key ui.Key) string {
	parts := make([]string, 0, 4)
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Super != 0 {
		parts = append(parts, "Cmd")
	}
	name := chatKeyName(key)
	if name == "" {
		return ""
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// chatKeyName 把 mygo 的按键枚举转成可显示的短名称。
func chatKeyName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return "F" + strconv.Itoa(int(key-ui.KeyF1)+1)
	}
	switch key {
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyEnter:
		return "Enter"
	case ui.KeySpace:
		return "Space"
	case ui.KeyTab:
		return "Tab"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyEscape:
		return "Esc"
	}
	return ""
}
