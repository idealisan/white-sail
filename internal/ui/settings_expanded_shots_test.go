package ui

// 设置叶子子页交互展开态截图（docs/033）：很多操作要点击后才出现弹层/确认框/管理页，
// 这里对每个带"二次 UI"的叶子，用 mock app 走真实点击链路并把展开后的界面渲染成 PNG，
// 便于目视检查弹层、确认框、管理页是否完整。
// 输出：<out>/<宽度>/<分组>/<叶子>-<态>.png
// 运行：WS_SETTINGS_FULL=<dir> go test ./internal/ui -run TestSettingsSubPageExpandedShots -count=1
import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// expandCase 描述一个"需要点击展开"的交互：进入某子页 → 可选滚动 → 依次点击 labels → 截图。
type expandCase struct {
	group, sub, state string   // 分组目录 / 子页 id / 状态名（文件名后缀）
	scrollY           float32  // 点击前在内容区滚动的纵向距离（0 表示不滚）
	clicks            []string // 依次点击的无障碍 Label
	// 密码弹层追加态：填两个密码框并提交后截图（仅 setup-dialog / enable-dialog 用）。
	pwdInput, pwdInput2 string
}

func TestSettingsSubPageExpandedShots(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}

	groupSection := map[string]SettingsSection{
		"notifications": SettingsNotifications,
		"privacy":       SettingsPrivacy,
		"chat":          SettingsChat,
		"advanced":      SettingsAdvanced,
	}

	cases := []expandCase{
		// 通知：添加例外 → 独立对话选择页（可搜索 + 多选）
		{group: "notifications", sub: "notify-type-private", state: "add-picker", clicks: []string{"notify-entry-private-add-exception"}},
		{group: "notifications", sub: "notify-type-groups", state: "add-picker", clicks: []string{"notify-entry-groups-add-exception"}},
		{group: "notifications", sub: "notify-type-channels", state: "add-picker", clicks: []string{"notify-entry-channels-add-exception"}},
		// 隐私：云密码 → 设置密码弹层（+ 提交后管理页）
		{group: "privacy", sub: "privacy-cloud-password", state: "setup-dialog", clicks: []string{"privacy-cloud-setup"}, pwdInput: "cloud-input", pwdInput2: "cloud-password-new"},
		// 隐私：本地密码 → 启用密码弹层（+ 提交后管理页）
		{group: "privacy", sub: "privacy-local-passcode", state: "enable-dialog", clicks: []string{"privacy-local-enable"}, pwdInput: "local-create", pwdInput2: "local-check"},
		// 隐私：不活跃则自动终止 → 独立勾选页
		{group: "privacy", sub: "privacy-sessions", state: "auto-end-choice", clicks: []string{"privacy-choice-sessions-auto-end"}},
		// 隐私：屏蔽用户页的「添加」→ 说明页
		{group: "privacy", sub: "privacy-blocked", state: "add-info", clicks: []string{"privacy-page-blocked-add"}},
		// 聊天：快捷键 → 录制页
		{group: "chat", sub: "chat-shortcuts", state: "record-page", clicks: []string{"chat-shortcut-combo-chat_shortcut_search"}},
		// 高级：清理类别 → 多选页；清理缓存 → 直接执行
		{group: "advanced", sub: "advanced-storage", state: "clear-multi", scrollY: 600, clicks: []string{"advanced-storage-item-clear"}},
		{group: "advanced", sub: "advanced-storage", state: "clear-done", scrollY: 600, clicks: []string{"advanced-storage-clear"}},
		// 高级：省电模式 → 独立叶子页（直接列开关）
		{group: "advanced", sub: "advanced-power", state: "options", clicks: nil},
	}

	for _, tier := range []struct {
		name string
		w, h int
	}{{"medium-desktop", 1280, 800}} {
		for _, cse := range cases {
			domApp, _ := newSettingsMockApp(t)
			domApp.OnNavigate(ScreenSettings)
			domApp.OnSettingsSection(groupSection[cse.group])
			domApp.OnOpenSettingsSubPage(cse.sub)
			app := New(domApp.State(), domApp)
			tester := ui.NewTesterWith(app.view, tier.w, tier.h, ui.TesterOptions{})
			tester.SetScale(2)
			tester.Frame()
			tester.Advance(200 * time.Millisecond)
			tester.Frame()

			// 需要时先滚动内容区，让下方入口进入可见范围（右栏约 x=1000）。
			if cse.scrollY > 0 {
				tester.Scroll(float32(tier.w)*0.8, float32(tier.h)*0.6, 0, cse.scrollY)
				tester.Frame()
			}

			ok := true
			for _, label := range cse.clicks {
				if err := tester.Click(label); err != nil {
					t.Logf("警告: %s/%s 点击 %q 失败: %v", cse.group, cse.sub, label, err)
					ok = false
					break
				}
				tester.Frame()
				tester.Advance(150 * time.Millisecond)
				tester.Frame()
			}
			if !ok {
				continue
			}
			dir := filepath.Join(out, tier.name, cse.group)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			// 写一张截图：<子页>-<状态>.png
			writeShot := func(state string) {
				path := filepath.Join(dir, cse.sub+"-"+state+".png")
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

			// 先写"弹层打开"这一态。
			writeShot(cse.state)

			// 密码弹层：填入一致的两次密码并提交，再写提交后的管理页。
			if cse.state == "setup-dialog" || cse.state == "enable-dialog" {
				tester.Click("pwd-input-" + cse.pwdInput)
				tester.Type("demo-pass")
				tester.Click("pwd-input-" + cse.pwdInput2)
				tester.Type("demo-pass")
				tester.Frame()
				if err := tester.Click("pwd-submit"); err == nil {
					tester.Frame()
					tester.Advance(150 * time.Millisecond)
					tester.Frame()
					writeShot(cse.state + "-manage")
				}
			}
		}
	}
}

// TestSettingsSectionExpandedShots 渲染一级分组里"点击后才出现"的弹层/说明层：
// 隐私规则选择弹层、聊天/设备/高级的暂不支持说明弹层等。
func TestSettingsSectionExpandedShots(t *testing.T) {
	out := os.Getenv("WS_SETTINGS_FULL")
	if out == "" {
		t.Skip("WS_SETTINGS_FULL 未设置")
	}
	sectionOf := map[string]SettingsSection{
		"privacy":  SettingsPrivacy,
		"chat":     SettingsChat,
		"devices":  SettingsDevices,
		"advanced": SettingsAdvanced,
	}
	cases := []expandCase{
		// 隐私：12 条可见范围规则 → 独立勾选页（选代表几条）
		{group: "privacy", sub: "section", state: "rule-phone-choice", clicks: []string{"privacy-item-phone"}},
		{group: "privacy", sub: "section", state: "rule-lastseen-choice", clicks: []string{"privacy-item-last-seen"}},
		{group: "privacy", sub: "section", state: "rule-groups-choice", scrollY: 700, clicks: []string{"privacy-item-groups"}},
		// 聊天：创建主题 / 聊天背景 → 独立说明页
		{group: "chat", sub: "section", state: "create-theme-info", clicks: []string{"chat-create-theme"}},
		{group: "chat", sub: "section", state: "background-info", clicks: []string{"chat-background"}},
		// 高级：即时检查 → 说明页；省电模式 → 独立叶子页
		{group: "advanced", sub: "section", state: "check-now-info", clicks: []string{"advanced-check-now"}},
		{group: "advanced", sub: "section", state: "power-options", scrollY: 900, clicks: []string{"advanced-power-saving"}},
	}

	tier := struct {
		name string
		w, h int
	}{"medium-desktop", 1280, 800}
	for _, cse := range cases {
		domApp, _ := newSettingsMockApp(t)
		domApp.OnNavigate(ScreenSettings)
		domApp.OnSettingsSection(sectionOf[cse.group])
		app := New(domApp.State(), domApp)
		tester := ui.NewTesterWith(app.view, tier.w, tier.h, ui.TesterOptions{})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(200 * time.Millisecond)
		tester.Frame()

		if cse.scrollY > 0 {
			tester.Scroll(float32(tier.w)*0.8, float32(tier.h)*0.6, 0, cse.scrollY)
			tester.Frame()
		}
		ok := true
		for _, label := range cse.clicks {
			if err := tester.Click(label); err != nil {
				t.Logf("警告: %s/%s 点击 %q 失败: %v", cse.group, cse.sub, label, err)
				ok = false
				break
			}
			tester.Frame()
			tester.Advance(150 * time.Millisecond)
			tester.Frame()
		}
		if !ok {
			continue
		}

		dir := filepath.Join(out, tier.name, cse.group)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "section-"+cse.state+".png")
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
