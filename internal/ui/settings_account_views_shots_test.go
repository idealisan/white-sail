package ui

// 账号级设置（真实数据驱动）的展开态截图：会话列表与本地密码管理页。
// 这些页面依赖账号数据（会话来自网络层），所以直接在组件层用真实 State +
// 真实回调 + 真实点击链路渲染，不硬拼内部状态。
// 运行：WS_SETTINGS_FULL=<dir> go test ./internal/ui -run TestSettingsAccountViewShots -count=1
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
	"github.com/idealisan/white-sail/internal/view"
)

func TestSettingsAccountViewShots(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}
	const tier = "medium-desktop"
	dir := filepath.Join(out, tier, "privacy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	save := func(name string, tester *ui.Tester) {
		path := filepath.Join(dir, name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tester.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		t.Logf("wrote %s", path)
	}

	// 会话列表：本机 + 两台其它设备，点击其中一台弹终止确认框。
	sessions := []view.SessionRow{
		{Hash: 1, Current: true, AppName: "白帆", Platform: "macOS", Location: "本地", IP: "127.0.0.1", Active: "2026-01-01 10:00"},
		{Hash: 2, AppName: "白帆", Platform: "iOS", Location: "上海", IP: "10.0.0.2", Active: "2026-01-01 09:30"},
		{Hash: 3, AppName: "白帆", Platform: "Windows", Location: "北京", IP: "10.0.0.3", Active: "2026-01-01 08:10"},
	}
	var terminated int64 = -1
	newTester := func(build func(c *ui.Context)) *ui.Tester {
		return ui.NewTesterWith(build, 1280, 800, ui.TesterOptions{})
	}
	tester := newTester(func(c *ui.Context) {
		components.ContentColumn(c, components.ContentColumnProps{Label: "content-column", Build: func(c *ui.Context) {
			components.PrivacySubPage(c, "privacy-sessions", components.SettingGroupProps{
				Get:                func(_, def string) string { return def },
				Set:                func(string, string) func() { return nil },
				Account:            view.AccountSettingsView{Sessions: sessions},
				OnTerminateSession: func(hash int64) { terminated = hash },
				OnSessionsRefresh:  func() {},
			})
		}})
	})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	save("privacy-sessions-list", tester)
	// 终止其它设备会话：行内按钮直接执行（不弹危险确认框），截取执行后的列表。
	if err := tester.Click("privacy-session-terminate-2"); err != nil {
		t.Fatalf("点击终止会话失败: %v", err)
	}
	tester.Frame()
	tester.Advance(150 * time.Millisecond)
	tester.Frame()
	save("privacy-sessions-after-terminate", tester)
	if terminated != 2 {
		t.Fatalf("终止应回调 hash=2，实际 %d", terminated)
	}

	// 本地密码管理页：启用态 + 锁定超时选择页（iOS 风格独立勾选页）。
	values := map[string]string{"privacy_local_passcode": "on"}
	nav := new(components.SettingsNavState)
	tester = newTester(func(c *ui.Context) {
		components.ContentColumn(c, components.ContentColumnProps{Label: "content-column", Build: func(c *ui.Context) {
			gp := components.SettingGroupProps{
				Get: func(key, def string) string {
					if v, ok := values[key]; ok {
						return v
					}
					return def
				},
				Set: func(key, value string) func() { values[key] = value; return nil },
				Nav: nav,
			}
			if nav.Depth > 0 {
				components.RenderSettingsNavPage(c, gp, nav)
				return
			}
			components.PrivacySubPage(c, "privacy-local-passcode", gp)
		}})
	})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("privacy-choice-local-lock-time"); err != nil {
		t.Fatalf("打开锁定超时选择页失败: %v", err)
	}
	tester.Frame()
	tester.Advance(150 * time.Millisecond)
	tester.Frame()
	save("privacy-local-passcode-lock-time-choice", tester)
}
