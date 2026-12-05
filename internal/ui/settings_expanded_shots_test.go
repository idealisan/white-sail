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

	"github.com/idealisan/white-sail/internal/view"
)

// expandCase 描述一个"需要点击展开"的交互：进入某子页 → 可选滚动 → 依次点击 labels → 截图。
type expandCase struct {
	group, sub, state string   // 分组目录 / 子页 id / 状态名（文件名后缀）
	scrollY           float32  // 点击前在内容区滚动的纵向距离（0 表示不滚）
	clicks            []string // 依次点击的无障碍 Label
	// 密码弹层追加态：填两个密码框并提交后截图（仅 setup-dialog / enable-dialog 用）。
	pwdInput, pwdInput2 string
	// seed 在打开子页前向 mock 状态注入账号级数据（会话列表等），截图仍走真实点击链路。
	seed func(s *view.State)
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
		// 通知：添加例外 → 选择对话弹层
		{group: "notifications", sub: "notify-type-private", state: "add-dialog", clicks: []string{"notify-entry-private-add-exception"}},
		{group: "notifications", sub: "notify-type-groups", state: "add-dialog", clicks: []string{"notify-entry-groups-add-exception"}},
		{group: "notifications", sub: "notify-type-channels", state: "add-dialog", clicks: []string{"notify-entry-channels-add-exception"}},
		// 通知：清除例外 → 确认框
		{group: "notifications", sub: "notify-type-private", state: "clear-confirm", clicks: []string{"notify-entry-private-clear-exceptions"}},
		// 隐私：会话列表（含其它设备）→ 终止该设备确认框
		{group: "privacy", sub: "privacy-sessions", state: "terminate-confirm",
			seed: func(s *view.State) {
				s.AccountSettings.Sessions = []view.SessionRow{
					{Hash: 1, Current: true, AppName: "白帆", Platform: "macOS", Location: "本地", IP: "127.0.0.1", Active: "2026-01-01 10:00"},
					{Hash: 2, AppName: "白帆", Platform: "iOS", Location: "上海", IP: "10.0.0.2", Active: "2026-01-01 09:30"},
					{Hash: 3, AppName: "白帆", Platform: "Windows", Location: "北京", IP: "10.0.0.3"},
				}
			},
			clicks: []string{"privacy-session-item-2"}},
		// 隐私：会话列表 → 终止其它全部会话确认框
		{group: "privacy", sub: "privacy-sessions", state: "terminate-all-confirm",
			seed: func(s *view.State) {
				s.AccountSettings.Sessions = []view.SessionRow{
					{Hash: 1, Current: true, AppName: "白帆", Platform: "macOS"},
					{Hash: 2, AppName: "白帆", Platform: "iOS"},
				}
			},
			clicks: []string{"privacy-sessions-terminate-all"}},
		// 隐私：云密码 → 设置密码弹层（+ 提交后管理页）
		{group: "privacy", sub: "privacy-cloud-password", state: "setup-dialog", clicks: []string{"privacy-cloud-setup"}, pwdInput: "cloud-input", pwdInput2: "cloud-password-new"},
		// 隐私：本地密码 → 启用密码弹层（+ 提交后管理页）
		{group: "privacy", sub: "privacy-local-passcode", state: "enable-dialog", clicks: []string{"privacy-local-enable"}, pwdInput: "local-create", pwdInput2: "local-check"},
		// 聊天：快捷键录制弹层
		{group: "chat", sub: "chat-shortcuts", state: "record-dialog", clicks: []string{"chat-shortcut-row-chat_shortcut_search"}},
		// 高级：清理缓存确认框（入口在页面下方，先滚动到可见）
		{group: "advanced", sub: "advanced-storage", state: "clear-confirm", scrollY: 600, clicks: []string{"advanced-storage-item-clear-button"}},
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
			// seed 直接改渲染用的视图快照（mock 数据），点击链路仍走真实组件。
			state := domApp.State()
			if cse.seed != nil {
				cse.seed(&state)
			}
			app := New(state, domApp)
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
		// 隐私：12 条可见范围规则 → 选择弹层（选代表几条）
		{group: "privacy", sub: "section", state: "rule-phone-dialog", clicks: []string{"privacy-item-phone"}},
		{group: "privacy", sub: "section", state: "rule-lastseen-dialog", clicks: []string{"privacy-item-last-seen"}},
		{group: "privacy", sub: "section", state: "rule-groups-dialog", scrollY: 700, clicks: []string{"privacy-item-groups"}},
		// 聊天：创建主题 / 聊天背景 → 暂不支持说明弹层
		{group: "chat", sub: "section", state: "create-theme-info", clicks: []string{"info-entry-chat-create-theme"}},
		{group: "chat", sub: "section", state: "background-info", clicks: []string{"info-entry-chat-background"}},
		// 高级：省电模式 → 说明弹层
		{group: "advanced", sub: "section", state: "power-info", scrollY: 900, clicks: []string{"info-entry-advanced-power-saving"}},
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
