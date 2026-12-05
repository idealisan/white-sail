package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 设备与通话分组：覆盖 docs/033 第⑥节各类条目，开关/选择/入口点击后经 p.Set 回写。
func TestDevicesGroupSectionRendersAndSets(t *testing.T) {
	p, _, records := newGroupProps()
	openedAudio := false
	p.OnOpenAudioSettings = func() { openedAudio = true }
	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		DevicesGroupSection(c, p)
	}, p)

	wantLabels := []string{
		"devices-item-output", "devices-select-output",
		"devices-item-input", "devices-select-input",
		"devices-item-same-for-calls", "devices-switch-same-for-calls",
		"devices-item-camera", "devices-select-camera",
		"devices-item-accept-calls", "devices-switch-accept-calls",
		"devices-open-audio",
	}
	for _, label := range wantLabels {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("设备与通话分组缺少无障碍 Label %q", label)
		}
	}

	// 点击「通话使用相同设备」开关（默认 true → false），回写 devices_same_for_calls=false。
	if err := tester.Click("devices-switch-same-for-calls"); err != nil {
		t.Fatalf("点击通话设备复用开关失败: %v", err)
	}
	// 点击「在本设备接听通话」开关（默认 true → false）。
	if err := tester.Click("devices-switch-accept-calls"); err != nil {
		t.Fatalf("点击接听通话开关失败: %v", err)
	}
	// 点击「打开系统音频设置」入口，调用操作系统能力回调。
	if err := tester.Click("devices-open-audio"); err != nil {
		t.Fatalf("点击系统音频设置入口失败: %v", err)
	}
	tester.Frame()
	if !openedAudio {
		t.Fatalf("点击系统音频设置应调用 OnOpenAudioSettings")
	}

	want := []settingKV{
		{keyDevicesSameForCalls, "false"},
		{keyDevicesAcceptCalls, "false"},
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

// 关闭「通话使用相同设备」后，应额外渲染通话扬声器/麦克风选择项。
func TestDevicesGroupSectionCallDeviceRows(t *testing.T) {
	p, values, _ := newGroupProps()
	(*values)[keyDevicesSameForCalls] = "false"
	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		DevicesGroupSection(c, p)
	}, p)
	for _, label := range []string{"devices-select-call-output", "devices-select-call-input"} {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("关闭设备复用后应显示 %q", label)
		}
	}
}
