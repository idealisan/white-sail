package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// newGroupPropsB 构造内存中的 SettingGroupProps，记录所有 Set 调用供断言。
func newGroupPropsB(values map[string]string) (SettingGroupProps, *[]struct{ key, value string }) {
	if values == nil {
		values = map[string]string{}
	}
	var writes []struct{ key, value string }
	return SettingGroupProps{
		Get: func(key, def string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return def
		},
		Set: func(key, value string) func() {
			writes = append(writes, struct{ key, value string }{key, value})
			values[key] = value
			return nil
		},
		Values: values,
	}, &writes
}

// hasWrite 判断 writes 中是否包含指定的 key/value 写入。
func hasWrite(writes []struct{ key, value string }, key, value string) bool {
	for _, w := range writes {
		if w.key == key && w.value == value {
			return true
		}
	}
	return false
}

// 聊天分组渲染完整的条目集合，每个控件都有可定位的无障碍 Label。
func TestChatGroupSectionRendersLabels(t *testing.T) {
	p, _ := newGroupPropsB(nil)
	tester := newTester(func(c *ui.Context) { ChatGroupSection(c, p) }, 900, 3000)
	tester.Frame()
	labels := []string{
		"chat-choice-theme-mode-row", "chat-choice-theme-mode",
		"chat-choice-accent-color-row", "chat-choice-accent-color",
		"chat-switch-follow-system-accent-row", "chat-switch-follow-system-accent",
		"chat-switch-peer-name-colors-row", "chat-switch-peer-name-colors",
		"chat-switch-auto-night-row", "chat-switch-auto-night",
		"chat-choice-font-family-row", "chat-choice-font-family",
		"chat-choice-font-size-row", "chat-choice-font-size",
		"chat-switch-tile-wallpaper-row", "chat-switch-tile-wallpaper",
		"chat-switch-adaptive-wide-row", "chat-switch-adaptive-wide",
		"chat-choice-quick-dialog-action-row", "chat-choice-quick-dialog-action",
		"chat-switch-large-emoji-row", "chat-switch-large-emoji",
		"chat-switch-replace-smileys-row", "chat-switch-replace-smileys",
		"chat-switch-suggest-emoji-row", "chat-switch-suggest-emoji",
		"chat-switch-suggest-animated-emoji-row", "chat-switch-suggest-animated-emoji",
		"chat-switch-suggest-stickers-by-emoji-row", "chat-switch-suggest-stickers-by-emoji",
		"chat-switch-loop-animated-stickers-row", "chat-switch-loop-animated-stickers",
		"chat-choice-send-with-enter-row", "chat-choice-send-with-enter",
		"chat-switch-quick-reaction-row", "chat-switch-quick-reaction",
		"chat-switch-corner-reply-row", "chat-switch-corner-reply",
		"chat-switch-corner-reaction-row", "chat-switch-corner-reaction",
		"chat-switch-swipe-next-channel-row", "chat-switch-swipe-next-channel",
		"chat-switch-disable-content-filter-row", "chat-switch-disable-content-filter",
		"chat-detail-shortcuts", "info-entry-chat-archive",
		"chat-switch-support-send-and-switch-row", "chat-switch-support-send-and-switch",
		"chat-choice-support-load-range-row", "chat-choice-support-load-range",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("缺少无障碍 Label %q", label)
		}
	}
	for _, text := range []string{"主题模式", "强调色", "字体", "自动夜间模式", "使用大表情", "发送消息的方式", "快捷反应", "归档设置"} {
		if !tester.HasText(text) {
			t.Errorf("缺少文案 %q", text)
		}
	}
}

// 点击开关后应把取反的布尔值写回对应 key。
func TestChatGroupSwitchClickSets(t *testing.T) {
	cases := []struct {
		label string
		key   string
		def   bool
		want  string
	}{
		{"chat-switch-large-emoji", "chat_large_emoji", true, "false"},
		{"chat-switch-auto-night", "chat_auto_night", false, "true"},
		{"chat-switch-disable-content-filter", "chat_disable_content_filter", false, "true"},
		{"chat-switch-quick-reaction", "chat_quick_reaction", true, "false"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			p, writes := newGroupPropsB(nil)
			tester := newTester(func(c *ui.Context) { ChatGroupSection(c, p) }, 900, 3000)
			tester.Frame()
			if err := tester.Click(tc.label); err != nil {
				t.Fatalf("点击 %s 失败: %v", tc.label, err)
			}
			if !hasWrite(*writes, tc.key, tc.want) {
				t.Fatalf("点击 %s 应写入 %s=%s，实际写入: %v", tc.label, tc.key, tc.want, *writes)
			}
		})
	}
}

// 点击单选控件应写入选中项的持久化值（而非显示文案）。
func TestChatGroupChoiceClickSets(t *testing.T) {
	cases := []struct {
		segment  string
		key      string
		expected string
	}{
		{"Ctrl+Enter", "chat_send_with_enter", "ctrl_enter"},
		{"深色", "chat_theme_mode", "dark"},
	}
	for _, tc := range cases {
		t.Run(tc.segment, func(t *testing.T) {
			p, writes := newGroupPropsB(nil)
			tester := newTester(func(c *ui.Context) { ChatGroupSection(c, p) }, 900, 3000)
			tester.Frame()
			if err := tester.Click(tc.segment); err != nil {
				t.Fatalf("点击选项 %s 失败: %v", tc.segment, err)
			}
			if !hasWrite(*writes, tc.key, tc.expected) {
				t.Fatalf("点击 %s 应写入 %s=%s，实际写入: %v", tc.segment, tc.key, tc.expected, *writes)
			}
		})
	}
}

// 预置的布尔值决定初始显示；再次点击写回相反值。
func TestChatGroupBoolReadsInitialValue(t *testing.T) {
	p, writes := newGroupPropsB(map[string]string{"chat_large_emoji": "false"})
	tester := newTester(func(c *ui.Context) { ChatGroupSection(c, p) }, 900, 3000)
	tester.Frame()
	if err := tester.Click("chat-switch-large-emoji"); err != nil {
		t.Fatalf("点击开关失败: %v", err)
	}
	if !hasWrite(*writes, "chat_large_emoji", "true") {
		t.Fatalf("初始 false 时点击应写回 true，实际写入: %v", *writes)
	}
}
