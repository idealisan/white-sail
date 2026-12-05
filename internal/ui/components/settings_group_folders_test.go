package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 文件夹分组渲染完整的条目集合，每个控件都有可定位的无障碍 Label。
func TestFoldersGroupSectionRendersLabels(t *testing.T) {
	p, _ := newGroupPropsB(nil)
	tester := newTester(func(c *ui.Context) { FoldersGroupSection(c, p) }, 900, 3000)
	tester.Frame()
	labels := []string{
		"folders-detail-new-folder", "folders-detail-recommended",
		"folders-detail-list", "folders-input-new-name", "folders-choice-new-color",
		"folders-detail-included-chats", "folders-detail-excluded-chats",
		"folders-switch-tags-enabled-row", "folders-switch-tags-enabled",
		"folders-detail-manage-tags",
		"folders-choice-tab-bar-orientation-row", "folders-choice-tab-bar-orientation",
		"folders-choice-view-mode-row", "folders-choice-view-mode",
		"folders-detail-tab-order",
		"folders-switch-show-unread-count-row", "folders-switch-show-unread-count",
		"folders-switch-show-muted-row", "folders-switch-show-muted",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("缺少无障碍 Label %q", label)
		}
	}
	for _, text := range []string{"文件夹列表", "新建文件夹", "启用标签", "标签栏方向", "标签显示模式"} {
		if !tester.HasText(text) {
			t.Errorf("缺少文案 %q", text)
		}
	}
}

// 点击标签开关应把取反的布尔值写回对应 key。
func TestFoldersGroupSwitchClickSets(t *testing.T) {
	cases := []struct {
		label string
		key   string
		def   bool
		want  string
	}{
		{"folders-switch-tags-enabled", "folders_tags_enabled", false, "true"},
		{"folders-switch-show-unread-count", "folders_show_unread_count", true, "false"},
		{"folders-switch-show-muted", "folders_show_muted", true, "false"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			p, writes := newGroupPropsB(nil)
			tester := newTester(func(c *ui.Context) { FoldersGroupSection(c, p) }, 900, 3000)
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

// 点击视图模式/方向选项应写入持久化值（而非显示文案）。
func TestFoldersGroupChoiceClickSets(t *testing.T) {
	cases := []struct {
		segment  string
		key      string
		expected string
	}{
		{"仅文本", "folders_view_mode", "text"},
		{"水平", "folders_tab_bar_orientation", "horizontal"},
	}
	for _, tc := range cases {
		t.Run(tc.segment, func(t *testing.T) {
			p, writes := newGroupPropsB(nil)
			tester := newTester(func(c *ui.Context) { FoldersGroupSection(c, p) }, 900, 3000)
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
