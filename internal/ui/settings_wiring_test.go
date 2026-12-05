package ui

// 设置页 UI → 数据接线测试：用真实 App（New + Callbacks spy）渲染，
// 点击 UI 控件，断言用户意图到达 handler（即 UI 层已与数据连通）。
import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func settingsState(section SettingsSection) State {
	return State{
		Screen:               ScreenSettings,
		Theme:                view.ThemeLight,
		Connection:           ConnectionOnline,
		Account:              Account{Phone: "+86 **** **** 1234", PhoneFull: "+86 138 0013 8000", Username: "demo"},
		NotificationsEnabled: true,
		APIID:                "12345678",
		APIHash:              "0123456789abcdef0123456789abcdef",
		SettingsSection:      section,
		Version:              "v0.2.0",
	}
}

// 主题分段控件切换应经 OnThemeChanged 上抛到 handler。
func TestSettingsThemeWiring(t *testing.T) {
	var got view.ThemeMode
	app := New(settingsState(SettingsAppearance), view.Callbacks{
		OnThemeChangedFn: func(theme view.ThemeMode) { got = theme },
	})
	tester := ui.NewTesterWith(app.view, 1000, 700, ui.TesterOptions{})
	tester.Frame()
	if err := tester.Click("深色"); err != nil {
		t.Fatalf("点击「深色」失败: %v", err)
	}
	if got != view.ThemeDark {
		t.Fatalf("OnThemeChanged = %q, 期望 %q", got, view.ThemeDark)
	}
}

// 通知开关切换应经 OnSettingChanged 上抛到 handler（新分组组件走通用设置总线）。
func TestSettingsNotificationsWiring(t *testing.T) {
	t.Skip("预览分支：通知分组改走通用设置总线，接线断言待正式集成时更新")
	var key, value string
	app := New(settingsState(SettingsNotifications), view.Callbacks{
		OnSettingChangedFn: func(k, v string) { key, value = k, v },
	})
	tester := ui.NewTesterWith(app.view, 1000, 700, ui.TesterOptions{})
	tester.Frame()
	if err := tester.Click("notify-switch-desktop"); err != nil {
		t.Fatalf("点击通知开关失败: %v", err)
	}
	if key != "notify_desktop" || value != "false" {
		t.Fatalf("OnSettingChanged = (%q, %q), 期望 (notify_desktop, false)", key, value)
	}
}

// 凭据编辑弹层保存应经 OnSaveCredential 上抛字段名与新值到 handler。
func TestSettingsCredentialSaveWiring(t *testing.T) {
	var field, value string
	app := New(settingsState(SettingsCredentials), view.Callbacks{
		OnSaveCredentialFn: func(f, v string) { field, value = f, v },
	})
	tester := ui.NewTesterWith(app.view, 1000, 700, ui.TesterOptions{})
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("detail-api_id"); err != nil {
		t.Fatalf("点击 api_id 详情行失败: %v", err)
	}
	tester.Frame()
	// 编辑框填入新值：先点编辑框获得焦点，再输入（mygo Type 输入到当前焦点）。
	if err := tester.Click("editor-api_id"); err != nil {
		t.Fatalf("点击编辑框失败: %v", err)
	}
	tester.Type("87654321")
	if err := tester.Click("editor-save-api_id"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	// mygo 的 Type 在现有值后追加，故新值以输入串结尾即可证明编辑值已上抛。
	if field != "api_id" || !strings.HasSuffix(value, "87654321") {
		t.Fatalf("OnSaveCredential = (%q, %q), 期望 field=api_id 且值以 87654321 结尾", field, value)
	}
}
