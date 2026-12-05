package components

// 设置页布局断言（docs/031/032）：通过无障碍 Label 在运行时取真实矩形，
// 覆盖窄 / 中 / 极宽三档桌面窗口，验证内容列宽度约束与居中。
import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// renderSettingsLayout 渲染设置页 showcase，返回 tester。
func renderSettingsLayout(t *testing.T, w int) *ui.Tester {
	t.Helper()
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { SettingsShowcase(c) })
	}, w, 900, ui.TesterOptions{})
	tester.Frame()
	return tester
}

func centerX(r ui.Rect) float32 { return r.X + r.W/2 }

// TestContentColumnBounds 三档窗口下内容列应满足 [min,max] 并水平居中。
func TestContentColumnBounds(t *testing.T) {
	for _, tier := range desktopTiers {
		t.Run(tier.name, func(t *testing.T) {
			tester := renderSettingsLayout(t, tier.w)
			col, ok := tester.Find("content-column")
			if !ok {
				t.Fatalf("找不到 content-column Label，实际标签: %v", tester.Texts())
			}
			// 宽度约束：非 stacked 不超过 max。
			if col.W > float32(contentColumnMaxWidth)+0.5 {
				t.Fatalf("内容列宽度 %.1f 超过上限 %d", col.W, contentColumnMaxWidth)
			}
			// 水平居中：内容列中心应贴近窗口中心。
			if diff := centerX(col) - float32(tier.w)/2; diff < -1 || diff > 1 {
				t.Fatalf("内容列未居中: cx=%.1f, 窗口中心=%.1f, 差=%.1f",
					centerX(col), float32(tier.w)/2, diff)
			}
		})
	}
}

// TestSettingItemsLabeled 所有设置条目/控件都有可定位的无障碍 Label。
func TestSettingItemsLabeled(t *testing.T) {
	tester := renderSettingsLayout(t, 1400)
	want := []string{
		"content-column", "settings-card",
		"setting-item-系统通知", "switch-系统通知",
		"setting-item-主题模式", "choice-主题模式",
		"setting-item-消息字体", "choice-消息字体",
		"setting-item-通知内容", "checkbox-通知内容-消息预览",
		"setting-item-API ID", "input-API ID",
	}
	for _, label := range want {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("缺少无障碍 Label %q", label)
		}
	}
}
