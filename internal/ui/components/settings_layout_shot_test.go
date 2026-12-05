package components

// 设置页布局改造的模拟渲染走查（docs/031、032）：全部用合成数据，
// 只渲染 UI，不接任何真实数据。覆盖窄/中/极宽三档桌面窗口。
// 输出到 WS_SETTINGS_SHOT 目录。
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func shotOut(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("WS_SETTINGS_SHOT"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "TMP", "settings-layout-shots")
}

func renderShot(t *testing.T, name string, w, h int, build func(c *ui.Context)) {
	t.Helper()
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { build(c) })
	}, w, h, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	dir := shotOut(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tester.Image()); err != nil {
		t.Fatalf("保存 %s 失败: %v", path, err)
	}
	t.Logf("wrote %s (%d DIP)", path, w)
}

// 三档桌面窗口：窄 / 中 / 极宽（docs/031 AC）。
type windowTier struct {
	name string
	w    int
}

var desktopTiers = []windowTier{
	{"narrow", 620}, // 窄桌面（≈最小 third column）
	{"medium", 900}, // 中等桌面
	{"wide", 1400},  // 极宽桌面
}

// TestSettingsLayoutShots 三档窗口 ×（条目一览 + 各设置分节）的模拟渲染截图。
func TestSettingsLayoutShots(t *testing.T) {
	base := SettingsContentProps{
		AccountPhone: "+86 **** **** 1234", AccountPhoneFull: "+86 138 0013 8000",
		AccountUsername: "@demo", NotificationsEnabled: true,
		APIID: "1234567", APIHash: "0123456789abcdef0123456789abcdef",
		Version: "v0.2.0",
	}
	sections := []struct {
		name    string
		section view.SettingsSection
	}{
		{"account", view.SettingsAccount},
		{"appearance", view.SettingsAppearance},
		{"notifications", view.SettingsNotifications},
		{"credentials", view.SettingsCredentials},
		{"about", view.SettingsAbout},
	}

	for _, tier := range desktopTiers {
		// 条目一览（5 种控件集中展示）。
		renderShot(t, "showcase-"+tier.name, tier.w, 900, func(c *ui.Context) {
			SettingsShowcase(c)
		})
		// 各设置分节。
		for _, s := range sections {
			p := base
			p.Section = s.section
			name, section := s.name, s.section
			renderShot(t, "settings-"+name+"-"+tier.name, tier.w, 900, func(c *ui.Context) {
				SettingsContent(c, p)
			})
			_ = section
		}
	}

	// stacked 覆盖页（窄屏）单独一张。
	renderShot(t, "settings-stacked", 620, 900, func(c *ui.Context) {
		p := base
		p.Section = view.SettingsNotifications
		p.Stacked = true
		SettingsContent(c, p)
	})
}

// TestSettingsDetailModalShot 渲染凭据编辑悬浮层展开后的效果（点 api_id 箭头行）。
func TestSettingsDetailModalShot(t *testing.T) {
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			SettingsContent(c, SettingsContentProps{
				Section: view.SettingsCredentials,
				APIID:   "1234567", APIHash: "0123456789abcdef0123456789abcdef",
			})
		})
	}, 900, 900, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	if err := tester.Click("detail-api_id"); err != nil {
		t.Fatalf("点击 api_id 详情行失败: %v", err)
	}
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	dir := shotOut(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "settings-credential-modal.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tester.Image()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}
