package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 省电模式分组：覆盖动画/贴纸/特效三个开关，点击后经 p.Set 回写。
func TestPowerGroupSectionRendersAndSets(t *testing.T) {
	p, _, records := newGroupProps()
	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		PowerGroupSection(c, p)
	}, p)

	wantLabels := []string{
		"power-item-animation", "power-item-animation",
		"power-item-stickers", "power-item-stickers",
		"power-item-effects", "power-item-effects",
	}
	for _, label := range wantLabels {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("省电模式分组缺少无障碍 Label %q", label)
		}
	}

	// 三个开关默认 true：逐一点击应变 false 并回写。
	for _, label := range []string{"power-item-animation-switch", "power-item-stickers-switch", "power-item-effects-switch"} {
		if err := tester.Click(label); err != nil {
			t.Fatalf("点击 %q 失败: %v", label, err)
		}
		tester.Frame()
	}

	want := []settingKV{
		{keyPowerAnimation, "false"},
		{keyPowerStickers, "false"},
		{keyPowerEffects, "false"},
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
