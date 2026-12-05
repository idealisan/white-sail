package ui

// 整窗口设置页渲染走查（docs/031/032）：用真实 App 渲染链路（New(state) → view），
// 填入模拟数据，把设置页各分节在三档桌面窗口下渲染成 PNG。
// 不是单独控件，而是 code base 实际跑出来的整个窗口效果。
// 运行：WS_SETTINGS_FULL=TMP/settings-full go test ./internal/ui -run TestSettingsFullWindow -count=1
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsFullWindow(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}

	// 模拟数据：与 code base 的 State 结构一致，全为合成数据。
	base := State{
		Screen:               ScreenSettings,
		Theme:                ThemeLight,
		Connection:           ConnectionOnline,
		Account:              Account{Phone: "+86 **** **** 1234", PhoneFull: "+86 138 0013 8000", Username: "whitesail_demo", DisplayName: "白帆演示", AvatarColor: 0x4A90D9},
		NotificationsEnabled: true,
		APIID:                "12345678",
		APIHash:              "0123456789abcdef0123456789abcdef",
		Version:              "v0.2.0",
		ProxyEnabled:         true,
		Proxies: []ProxyRow{
			{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", Selected: true},
			{ID: "p2", Type: "http", Addr: "10.0.0.8", Port: "7890"},
		},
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
			st := base
			st.SettingsSection = s.section
			app := New(st, Callbacks{})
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

	// 凭据编辑弹层展开态（真实 App 链路，点击 api_id 箭头行）。
	st := base
	st.SettingsSection = SettingsCredentials
	app := New(st, Callbacks{})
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
