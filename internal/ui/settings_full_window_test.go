package ui

// 整窗口设置页渲染走查（docs/031/032）：不再手拼 State，而是用 telegram mock
// 构造真实依赖，经 domain app 投影出 State，通过 OnSettingsSection handler 切换
// 菜单项，再渲染真实 App 的整窗口效果。这样截图里的 section/菜单/第三栏内容
// 全部来自真实链路，能暴露"切了菜单内容却没跟着切"一类问题。
// 运行：WS_SETTINGS_FULL=TMP/settings-full go test ./internal/ui -run TestSettingsFullWindow -count=1
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	domapp "github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/testutil"
)

// newSettingsMockApp 用合成依赖建立真实 app（mock 驱动）：store 放合成凭据，
// 不接触真实会话/消息。返回 domain app（带事件 handler）与 ui app。
func newSettingsMockApp(t *testing.T) (*domapp.App, *App) {
	t.Helper()
	st := &testutil.Store{SettingsValue: mockSettings()}
	ca := testutil.NewCache()
	cli := &testutil.Client{}
	return newMockApp(t, st, ca, cli)
}

func TestSettingsFullWindow(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}

	sections := []struct {
		name    string
		section SettingsSection
	}{
		{"account", SettingsAccount},
		{"appearance", SettingsAppearance},
		{"notifications", SettingsNotifications},
		{"privacy", SettingsPrivacy},
		{"chat", SettingsChat},
		{"folders", SettingsFolders},
		{"advanced", SettingsAdvanced},
		{"devices", SettingsDevices},
		{"power", SettingsPower},
		{"credentials", SettingsCredentials},
		{"proxy", SettingsProxy},
		{"about", SettingsAbout},
	}
	tiers := []struct {
		name string
		w, h int
	}{
		{"narrow-desktop", 900, 760},
		{"medium-desktop", 1280, 800},
		{"wide-desktop", 1800, 1000},
	}

	for _, tier := range tiers {
		// 按窗口宽度分目录，便于系统性查看。
		tierDir := filepath.Join(out, tier.name)
		if err := os.MkdirAll(tierDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, s := range sections {
			// 每个 section 用独立 mock app，经真实 handler 进入设置页并切换菜单，
			// 再投影出 State 后渲染。
			domApp, _ := newSettingsMockApp(t)
			domApp.OnNavigate(ScreenSettings)
			domApp.OnSettingsSection(s.section)
			app := New(domApp.State(), domApp)
			tester := ui.NewTesterWith(app.view, tier.w, tier.h, ui.TesterOptions{})
			tester.SetScale(2)
			tester.Frame()
			tester.Advance(400 * time.Millisecond)
			tester.Frame()
			path := filepath.Join(tierDir, "settings-"+s.name+".png")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tester.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
			t.Logf("wrote %s (%d DIP)", path, tier.w)
		}
	}

	// 凭据编辑弹层展开态（真实链路：切到凭据 section，点击 api_id 行）。
	domApp, _ := newSettingsMockApp(t)
	domApp.OnNavigate(ScreenSettings)
	domApp.OnSettingsSection(SettingsCredentials)
	app := New(domApp.State(), domApp)
	tester := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("detail-api_id"); err == nil {
		tester.Frame()
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		path := filepath.Join(out, "medium-desktop", "settings-credentials-modal.png")
		if f, err := os.Create(path); err == nil {
			png.Encode(f, tester.Image())
			f.Close()
			t.Logf("wrote %s", path)
		}
	}
}
