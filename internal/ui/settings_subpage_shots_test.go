package ui

// 设置叶子子页面整窗口渲染走查（docs/033）：遍历每个叶子节点，用 telegram mock
// 构造真实依赖，经 domain app 投影出 State，再通过真实 handler 链路
// （OnSettingsSection 切所属分组 → OnOpenSettingsSubPage 打开子页）渲染成 PNG。
// 这样菜单高亮与第三栏子页内容都来自真实事件驱动的 State，能暴露"子页内容却
// 高亮错菜单"一类问题。
// 输出按宽度/分组分目录：<out>/<宽度>/<分组>/<叶子>.png
// 运行：WS_SETTINGS_FULL=<dir> go test ./internal/ui -run TestSettingsSubPageShots -count=1
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSubPageShots(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}

	// 分组目录 → 所属设置 section（子页菜单应高亮该分组，而非固定账号）。
	groupSection := map[string]SettingsSection{
		"notifications": SettingsNotifications,
		"privacy":       SettingsPrivacy,
		"chat":          SettingsChat,
		"advanced":      SettingsAdvanced,
	}
	// 叶子节点：分组目录 / 子页 id / 显示名。
	leaves := []struct {
		group, id, name string
	}{
		{"notifications", "notify-type-private", "private"},
		{"notifications", "notify-type-groups", "groups"},
		{"notifications", "notify-type-channels", "channels"},
		{"notifications", "notify-reactions", "reactions"},
		{"privacy", "privacy-blocked", "blocked"},
		{"privacy", "privacy-websites", "websites"},
		{"privacy", "privacy-sessions", "sessions"},
		{"privacy", "privacy-ttl", "ttl"},
		{"privacy", "privacy-passkeys", "passkeys"},
		{"privacy", "privacy-cloud-password", "cloud-password"},
		{"privacy", "privacy-local-passcode", "local-passcode"},
		{"chat", "chat-shortcuts", "shortcuts"},
		{"advanced", "advanced-storage", "storage"},
		{"advanced", "advanced-experimental", "experimental"},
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
		for _, leaf := range leaves {
			// 真实 handler 链路：进入设置页 → 切到所属分组 → 打开子页。
			domApp, _ := newSettingsMockApp(t)
			domApp.OnNavigate(ScreenSettings)
			domApp.OnSettingsSection(groupSection[leaf.group])
			domApp.OnOpenSettingsSubPage(leaf.id)
			app := New(domApp.State(), domApp)
			tester := ui.NewTesterWith(app.view, tier.w, tier.h, ui.TesterOptions{})
			tester.SetScale(2)
			tester.Frame()
			tester.Advance(400 * time.Millisecond)
			tester.Frame()

			dir := filepath.Join(out, tier.name, leaf.group)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, leaf.name+".png")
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
	}
}
