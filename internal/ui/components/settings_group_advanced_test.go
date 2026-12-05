package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// settingKV 记录一次设置回写，供组件测试断言 key/value。
type settingKV struct {
	key   string
	value string
}

// newGroupProps 构造一组基于内存 map 的 SettingGroupProps：
// Get 从 map 读，Set 回写 map 并记录调用，模拟 app 的设置总线（docs/034）。
func newGroupProps() (SettingGroupProps, *map[string]string, *[]settingKV) {
	values := map[string]string{}
	var records []settingKV
	p := SettingGroupProps{
		Get: func(key, def string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return def
		},
		Set: func(key, value string) func() {
			records = append(records, settingKV{key, value})
			values[key] = value
			return nil
		},
		Values: values,
	}
	return p, &values, &records
}

// renderGroup 用一个足够高的窗口渲染分组组件，保证所有条目都在可视区域内可被点击。
func renderGroup(t *testing.T, build func(c *ui.Context, p SettingGroupProps), p SettingGroupProps) *ui.Tester {
	t.Helper()
	tester := newTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { build(c, p) })
	}, 700, 4000)
	tester.Frame()
	return tester
}

// 高级分组：覆盖 docs/033 第⑤节各类条目，开关/入口点击后经 p.Set 回写。
func TestAdvancedGroupSectionRendersAndSets(t *testing.T) {
	p, _, records := newGroupProps()
	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		AdvancedGroupSection(c, p)
	}, p)

	// 每类区块至少验证一个条目的无障碍 Label。
	wantLabels := []string{
		"advanced-item-auto-update", "advanced-switch-auto-update",
		"advanced-item-beta", "advanced-switch-beta",
		"advanced-entry-check-now",
		"advanced-item-download-path", "advanced-input-download-path",
		"advanced-item-ask-path",
		"advanced-entry-storage",
		"advanced-switch-auto-private", "advanced-switch-auto-groups", "advanced-switch-auto-channels",
		"advanced-item-title-chat", "advanced-switch-title-chat",
		"advanced-switch-native-frame",
		"advanced-switch-tray", "advanced-switch-taskbar", "advanced-switch-mono-tray",
		"advanced-switch-start-boot", "advanced-switch-start-min", "advanced-switch-restore-win",
		"advanced-switch-hw-accel", "advanced-switch-opengl",
		"advanced-entry-power-saving",
		"advanced-item-spellcheck", "advanced-choice-spellcheck",
		"advanced-switch-spell-download", "advanced-switch-screen-reader",
		"advanced-entry-experimental", "advanced-entry-export-data",
	}
	for _, label := range wantLabels {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("高级分组缺少无障碍 Label %q", label)
		}
	}

	// 点击托盘开关（默认 true → false），应回写 advanced_tray_icon=false。
	if err := tester.Click("advanced-switch-tray"); err != nil {
		t.Fatalf("点击托盘开关失败: %v", err)
	}
	// 点击 Beta 通道开关（默认 false → true），应回写 advanced_beta_channel=true。
	if err := tester.Click("advanced-switch-beta"); err != nil {
		t.Fatalf("点击 Beta 通道开关失败: %v", err)
	}
	// 点击实验性功能入口，应回写标记值。
	if err := tester.Click("advanced-entry-experimental"); err != nil {
		t.Fatalf("点击实验性功能入口失败: %v", err)
	}

	want := []settingKV{
		{keyAdvancedTrayIcon, "false"},
		{keyAdvancedBetaChannel, "true"},
		{keyAdvancedExperimental, "opened"},
	}
	if len(*records) != len(want) {
		t.Fatalf("p.Set 调用次数 = %d, 期望 %d, 实际: %+v", len(*records), len(want), *records)
	}
	for i, w := range want {
		if (*records)[i] != w {
			t.Errorf("第 %d 次回写 = %+v, 期望 %+v", i, (*records)[i], w)
		}
	}
}

// 高级分组应正确读回已存值：值为 false 的开关下一帧渲染为关闭，点击后重新变 true。
func TestAdvancedGroupSectionReadsStoredValues(t *testing.T) {
	p, values, records := newGroupProps()
	(*values)[keyAdvancedAutoCheckUpdates] = "false"
	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		AdvancedGroupSection(c, p)
	}, p)

	// 已存 false：点击开关应变 true 并回写。
	if err := tester.Click("advanced-switch-auto-update"); err != nil {
		t.Fatalf("点击自动检查更新开关失败: %v", err)
	}
	found := false
	for _, r := range *records {
		if r.key == keyAdvancedAutoCheckUpdates && r.value == "true" {
			found = true
		}
	}
	if !found {
		t.Fatalf("已存 false 的开关点击后应回写 true，实际: %+v", *records)
	}
}
