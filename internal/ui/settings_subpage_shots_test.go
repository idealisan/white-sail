package ui

// 设置叶子子页面整窗口渲染走查（docs/033）：遍历每个叶子节点，用真实 App
// 链路（New(state.SettingsSubPage=id) → view）渲染成 PNG，覆盖到路径树的叶子。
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
			st := State{
				Screen:          ScreenSettings,
				Theme:           ThemeLight,
				SettingsSection: SettingsAccount,
				SettingsSubPage: leaf.id,
				Version:         "v0.2.0",
			}
			app := New(st, Callbacks{})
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
