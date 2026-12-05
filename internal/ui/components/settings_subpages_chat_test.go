package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 键盘快捷键子页渲染搜索框、分组标题、代表性条目与重置按钮。
func TestChatShortcutsSubPageRendersEntries(t *testing.T) {
	p, _ := newGroupPropsB(nil)
	tester := newTester(func(c *ui.Context) { ChatShortcutsSubPage(c, p) }, 900, 1600)
	tester.Frame()

	// 搜索框与重置按钮都带 chat- 前缀 Label。
	for _, label := range []string{"chat-shortcuts-search", "chat-shortcuts-reset"} {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("缺少无障碍 Label %q", label)
		}
	}

	// 每个分组至少一个条目，整行 Label 带 chat- 前缀。
	for _, key := range []string{
		"chat_shortcut_close", "chat_shortcut_search",
		"chat_shortcut_prev_chat", "chat_shortcut_next_chat",
		"chat_shortcut_show_folders", "chat_shortcut_archive",
		"chat_shortcut_mark_read", "chat_shortcut_send_only",
		"chat_shortcut_ai_write", "chat_shortcut_record_voice",
		"chat_shortcut_fullscreen", "chat_shortcut_play_pause",
	} {
		if _, ok := tester.Find("chat-shortcut-row-" + key); !ok {
			t.Errorf("缺少快捷键条目 Label %q", key)
		}
	}

	// 分组标题与代表文案可见。
	for _, text := range []string{"常规", "聊天导航", "文件夹与归档", "消息操作", "媒体播放器", "搜索", "重置为默认值", "关闭窗口"} {
		if !tester.HasText(text) {
			t.Errorf("缺少文案 %q", text)
		}
	}
}

// 搜索过滤：输入分组名后只剩该组条目。
func TestChatShortcutsSubPageSearchFilters(t *testing.T) {
	p, _ := newGroupPropsB(nil)
	tester := newTester(func(c *ui.Context) { ChatShortcutsSubPage(c, p) }, 900, 1600)
	tester.Frame()

	search, ok := tester.Find("chat-shortcuts-search")
	if !ok {
		t.Fatal("找不到搜索框")
	}
	tester.ClickAt(search.X+search.W/2, search.Y+search.H/2)
	tester.Type("媒体播放器")
	tester.Frame()

	// 搜索词写入输入框后，非匹配条目应消失。
	if _, ok := tester.Find("chat-shortcut-row-chat_shortcut_close"); ok {
		t.Error("搜索媒体播放器后不应再显示常规分组的关闭窗口")
	}
	if _, ok := tester.Find("chat-shortcut-row-chat_shortcut_fullscreen"); !ok {
		t.Error("搜索媒体播放器后应显示全屏播放")
	}
}

// 重置按钮把全部快捷键写回默认组合键。
func TestChatShortcutsSubPageReset(t *testing.T) {
	p, writes := newGroupPropsB(map[string]string{
		"chat_shortcut_close": "Alt+Q",
	})
	tester := newTester(func(c *ui.Context) { ChatShortcutsSubPage(c, p) }, 900, 2200)
	tester.Frame()
	if err := tester.Click("chat-shortcuts-reset"); err != nil {
		t.Fatalf("点击重置按钮失败: %v", err)
	}
	if !hasWrite(*writes, "chat_shortcut_close", "Ctrl+W") {
		t.Fatalf("重置后关闭窗口应写回默认值 Ctrl+W，实际写入: %v", *writes)
	}
	if !hasWrite(*writes, "chat_shortcut_play_pause", "Space") {
		t.Fatalf("重置应覆盖全部条目，实际写入: %v", *writes)
	}
}

// 点击某一行的组合键位置进入录制页后，按下 Ctrl+K 应写回新的组合键并返回。
func TestChatShortcutsSubPageRerecord(t *testing.T) {
	p, writes := newGroupPropsB(nil)
	h := newNavHost(t, p, func(c *ui.Context, gp SettingGroupProps) { ChatShortcutsSubPage(c, gp) })
	// 点击组合键按钮（而非整行），进入录制页。
	if err := h.Click("chat-shortcut-combo-chat_shortcut_close"); err != nil {
		t.Fatalf("点击组合键按钮失败: %v", err)
	}
	h.Frame()
	if h.nav.Depth != 1 {
		t.Fatalf("点击组合键应进入录制页，实际深度 %d", h.nav.Depth)
	}
	// 按下 Ctrl+K，应写回该条目的存储键并返回分组主页。
	h.Key(ui.Ctrl, ui.KeyK)
	h.Frame()
	if !hasWrite(*writes, "chat_shortcut_close", "Ctrl+K") {
		t.Fatalf("重录后应写入 Ctrl+K，实际写入: %v", *writes)
	}
}

// 点击「键盘快捷键」入口应触发 OpenSubPage(subChatShortcuts)。
func TestChatGroupShortcutsEntryOpensSubPage(t *testing.T) {
	p, _ := newGroupPropsB(nil)
	var opened string
	p.OpenSubPage = func(id string) { opened = id }
	tester := newTester(func(c *ui.Context) { ChatGroupSection(c, p) }, 900, 3000)
	tester.Frame()

	if err := tester.Click("chat-detail-shortcuts"); err != nil {
		t.Fatalf("点击键盘快捷键入口失败: %v", err)
	}
	if opened != subChatShortcuts {
		t.Fatalf("应打开子页 %q，实际 %q", subChatShortcuts, opened)
	}
}

// 组合键格式化：修饰键顺序固定，无修饰键时只显示主键。
func TestChatComboFormat(t *testing.T) {
	cases := []struct {
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{ui.Ctrl, ui.KeyW, "Ctrl+W"},
		{ui.Ctrl | ui.Shift, ui.KeyF, "Ctrl+Shift+F"},
		{0, ui.KeyF11, "F11"},
		{ui.Alt, ui.KeyDown, "Alt+Down"},
		{ui.Super, ui.Key0, "Cmd+0"},
	}
	for _, tc := range cases {
		if got := chatCombo(tc.mods, tc.key); got != tc.want {
			t.Errorf("chatCombo(%d, %d) = %q, want %q", tc.mods, tc.key, got, tc.want)
		}
	}
}

// 搜索过滤不区分大小写，且匹配组合键字符串。
func TestFilterChatShortcuts(t *testing.T) {
	if got := len(filterChatShortcuts("")); got != len(chatShortcutDefs) {
		t.Fatalf("空搜索应返回全部条目，实际 %d", got)
	}
	got := filterChatShortcuts("ctrl+w")
	if len(got) != 1 || got[0].key != "chat_shortcut_close" {
		t.Fatalf("按组合键搜索应只命中关闭窗口，实际 %+v", got)
	}
	got = filterChatShortcuts("录制语音")
	if len(got) != 1 || got[0].key != "chat_shortcut_record_voice" {
		t.Fatalf("按名称搜索应只命中录制语音消息，实际 %+v", got)
	}
}
