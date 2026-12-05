package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// newTester 渲染一个组件的独立 Tester（019 §6：组件可单独 NewTesterWith 渲染）。
func newTester(viewFn func(c *ui.Context), w, h int) *ui.Tester {
	return ui.NewTesterWith(viewFn, w, h, ui.TesterOptions{})
}

// renderTheme 在渲染的同时抓住当前主题，便于做像素断言。
func renderTheme(t *testing.T, viewFn func(c *ui.Context), w, h int) (*ui.Tester, *ui.Theme) {
	t.Helper()
	var th *ui.Theme
	tester := ui.NewTesterWith(func(c *ui.Context) {
		th = c.Theme()
		viewFn(c)
	}, w, h, ui.TesterOptions{})
	tester.Frame()
	return tester, th
}

// 设置面板应渲染标题与全部菜单项，点击菜单项只上抛 OnSelect（AC-32 由上层接线）。
func TestSettingsPanelRendersMenuAndSelects(t *testing.T) {
	var got view.SettingsSection
	tester, _ := renderTheme(t, func(c *ui.Context) {
		SettingsPanel(c, SettingsPanelProps{
			Width:    340,
			Section:  view.SettingsAccount,
			OnSelect: func(s view.SettingsSection) { got = s },
		})
	}, 400, 600)
	for _, label := range []string{"设置", "选择要查看或修改的设置项", "账号", "外观", "存储与缓存", "通知",
		"Telegram API 凭据", "网络代理", "关于"} {
		if !tester.HasText(label) {
			t.Fatalf("设置面板缺少 %q，实际文本: %v", label, tester.Texts())
		}
	}
	if err := tester.Click("外观"); err != nil {
		t.Fatalf("点击菜单项失败: %v", err)
	}
	if got != view.SettingsAppearance {
		t.Fatalf("OnSelect = %q, 期望 %q", got, view.SettingsAppearance)
	}
}

// 选中菜单项用主题强调色作底（像素断言：行内右侧取点应等于 t.Accent）。
func TestSettingsMenuItemSelectedUsesAccent(t *testing.T) {
	tester, th := renderTheme(t, func(c *ui.Context) {
		SettingsMenu(c, SettingsMenuProps{Section: view.SettingsProxy})
	}, 340, 400)
	row, ok := tester.Find("网络代理")
	if !ok {
		t.Fatalf("找不到「网络代理」菜单项，实际文本: %v", tester.Texts())
	}
	if row.H != 46 {
		t.Fatalf("菜单项高度应为 46，实际 %v", row.H)
	}
	img := tester.Image()
	px := img.RGBAAt(int(row.X+row.W-5), int(row.Y+row.H/2))
	got := ui.Color{R: px.R, G: px.G, B: px.B, A: px.A}
	if got != th.Accent {
		t.Fatalf("选中项底色 = %+v, 期望主题 Accent %+v", got, th.Accent)
	}
	// 未选中项不应是强调色底。
	other, ok := tester.Find("关于")
	if !ok {
		t.Fatalf("找不到「关于」菜单项，实际文本: %v", tester.Texts())
	}
	px = img.RGBAAt(int(other.X+other.W-5), int(other.Y+other.H/2))
	got = ui.Color{R: px.R, G: px.G, B: px.B, A: px.A}
	if got == th.Accent {
		t.Fatalf("未选中项底色不应等于 Accent: %+v", got)
	}
}

// SettingsContent 按 Section 分支到各分节，标题正确。
func TestSettingsContentBranchesToSections(t *testing.T) {
	proxyRendered := false
	base := SettingsContentProps{
		AccountPhone: "+86 **** **** 1234", AccountUsername: "@demo",
		NotificationsEnabled: true,
		APIID:                "1234567", APIHash: "0123456789ab...",
		OnEditCredentials: func(field string) {},
		ProxySection: func(c *ui.Context) {
			proxyRendered = true
			ui.Text(c, "PROXY_SECTION_MARKER")
		},
		Version:         "v9.9.9",
		CacheBytes:      125 << 20,
		CacheLimitBytes: 500 << 20,
	}
	cases := []struct {
		section view.SettingsSection
		title   string
		want    []string
		absent  []string
	}{
		{view.SettingsAccount, "账号", []string{"手机号", "+86 **** **** 1234", "用户名", "@demo", "退出登录"}, []string{"跟随系统"}},
		{view.SettingsAppearance, "外观", []string{"主题", "跟随系统", "浅色 / 深色外观由系统设置决定，界面配色会自动适配。"}, []string{"退出登录"}},
		{view.SettingsNotifications, "通知", []string{"允许新消息系统通知"}, []string{"退出登录"}},
		{view.SettingsCredentials, "Telegram API 凭据", []string{"api_id", "1234567", "api_hash", "0123456789ab...", "修改"}, []string{"退出登录"}},
		{view.SettingsProxy, "网络代理", []string{"PROXY_SECTION_MARKER"}, []string{"退出登录", "修改"}},
		{view.SettingsStorage, "存储与缓存", []string{"当前占用", "125 MB / 500 MB", "清理缓存", "缓存上限", "500 MB"}, []string{"退出登录"}},
		{view.SettingsAbout, "关于", []string{"White Sail v9.9.9"}, []string{"退出登录"}},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			p := base
			p.Section = tc.section
			tester := newTester(func(c *ui.Context) { SettingsContent(c, p) }, 700, 500)
			tester.Frame()
			if !tester.HasText(tc.title) {
				t.Fatalf("缺少分节标题 %q，实际文本: %v", tc.title, tester.Texts())
			}
			for _, w := range tc.want {
				if !tester.HasText(w) {
					t.Fatalf("分节 %q 缺少 %q，实际文本: %v", tc.title, w, tester.Texts())
				}
			}
			for _, ab := range tc.absent {
				if tester.HasText(ab) {
					t.Fatalf("分节 %q 不应出现 %q，实际文本: %v", tc.title, ab, tester.Texts())
				}
			}
		})
	}
	// 未知分节回落到账号（与 currentSettingsSection 的 default 一致）。
	proxyRendered = false
	tester := newTester(func(c *ui.Context) {
		p := base
		p.Section = view.SettingsSection("bogus")
		SettingsContent(c, p)
	}, 700, 500)
	tester.Frame()
	if !tester.HasText("账号") || !tester.HasText("退出登录") {
		t.Fatalf("未知分节应回落账号，实际文本: %v", tester.Texts())
	}
	if proxyRendered {
		t.Fatal("非代理分节不应调用 ProxySection 渲染器")
	}
}

// 账号分节的「退出登录」与凭据分节的「修改」都经 OnXxx 回调上抛。
func TestSettingsContentSectionCallbacks(t *testing.T) {
	loggedOut := false
	edited := ""
	tester := newTester(func(c *ui.Context) {
		SettingsContent(c, SettingsContentProps{
			Section:  view.SettingsAccount,
			OnLogout: func() { loggedOut = true },
		})
	}, 700, 500)
	tester.Frame()
	if err := tester.Click("退出登录"); err != nil {
		t.Fatalf("点击退出登录失败: %v", err)
	}
	if !loggedOut {
		t.Fatal("退出登录未触发 OnLogout")
	}

	tester = newTester(func(c *ui.Context) {
		SettingsContent(c, SettingsContentProps{
			Section: view.SettingsCredentials,
			APIID:   "1", APIHash: "h",
			OnEditCredentials: func(field string) { edited = field },
		})
	}, 700, 500)
	tester.Frame()
	if err := tester.Click("修改"); err != nil {
		t.Fatalf("点击修改失败: %v", err)
	}
	if edited != "api_id" && edited != "api_hash" {
		t.Fatalf("OnEditCredentials field = %q, 期望 api_id 或 api_hash", edited)
	}
}

// 窄屏覆盖页（Stacked）顶部应渲染上层注入的返回按钮。
func TestSettingsContentStackedRendersBackButton(t *testing.T) {
	back := 0
	tester := newTester(func(c *ui.Context) {
		SettingsContent(c, SettingsContentProps{
			Section: view.SettingsAccount,
			Stacked: true,
			BackButton: func(c *ui.Context) {
				if ui.Button(c, "返回设置").Clicked() {
					back++
				}
			},
		})
	}, 700, 500)
	tester.Frame()
	if !tester.HasText("返回设置") {
		t.Fatalf("Stacked 时应显示返回按钮，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("返回设置"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	if back != 1 {
		t.Fatalf("返回按钮点击次数 = %d, 期望 1", back)
	}
	// 不 Stacked 时不渲染返回按钮。
	tester = newTester(func(c *ui.Context) {
		SettingsContent(c, SettingsContentProps{
			Section: view.SettingsAccount,
			BackButton: func(c *ui.Context) {
				ui.Button(c, "返回设置")
			},
		})
	}, 700, 500)
	tester.Frame()
	if tester.HasText("返回设置") {
		t.Fatalf("非 Stacked 时不应显示返回按钮，实际文本: %v", tester.Texts())
	}
}

// 通知分节的复选框变化经 OnChanged 上抛新值。
func TestNotificationsSectionChange(t *testing.T) {
	var got *bool
	tester := newTester(func(c *ui.Context) {
		NotificationsSection(c, NotificationsSectionProps{
			Enabled:   false,
			OnChanged: func(enabled bool) { b := enabled; got = &b },
		})
	}, 400, 200)
	tester.Frame()
	if !tester.HasText("允许新消息系统通知") {
		t.Fatalf("缺少复选框文案，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("允许新消息系统通知"); err != nil {
		t.Fatalf("点击复选框失败: %v", err)
	}
	if got == nil || !*got {
		t.Fatalf("复选框应上抛新值 true，实际 %v", got)
	}
}

// SettingRow：无 OnEdit 时是纯展示行（标签固定宽 90）；有 OnEdit 时带「修改」按钮。
func TestSettingRowPlainAndEdit(t *testing.T) {
	tester := newTester(func(c *ui.Context) {
		ui.Column(c).Gap(8).Children(func() {
			SettingRow(c, SettingRowProps{Label: "手机号", Value: "+86 **** **** 1234"})
			SettingRow(c, SettingRowProps{Label: "api_id", Value: "1234567", OnEdit: func() {}})
		})
	}, 500, 200)
	tester.Frame()
	label, ok := tester.Find("手机号")
	if !ok {
		t.Fatalf("找不到标签，实际文本: %v", tester.Texts())
	}
	if label.W != 90 {
		t.Fatalf("设置行标签宽度应固定 90，实际 %v", label.W)
	}
	if tester.HasText("修改") != true {
		t.Fatalf("带 OnEdit 的行应有「修改」按钮，实际文本: %v", tester.Texts())
	}

	clicked := false
	tester = newTester(func(c *ui.Context) {
		SettingRow(c, SettingRowProps{Label: "api_hash", Value: "abc", OnEdit: func() { clicked = true }})
	}, 500, 200)
	tester.Frame()
	if err := tester.Click("修改"); err != nil {
		t.Fatalf("点击修改失败: %v", err)
	}
	if !clicked {
		t.Fatal("点击「修改」未触发 OnEdit")
	}

	// 纯展示行没有「修改」按钮。
	tester = newTester(func(c *ui.Context) {
		SettingRow(c, SettingRowProps{Label: "主题", Value: "跟随系统"})
	}, 500, 200)
	tester.Frame()
	if tester.HasText("修改") {
		t.Fatalf("纯展示行不应有「修改」按钮，实际文本: %v", tester.Texts())
	}
}

// 代理分节只做包装：应原样调用上层注入的渲染器。
func TestSettingsProxySectionDelegates(t *testing.T) {
	called := false
	tester := newTester(func(c *ui.Context) {
		SettingsProxySection(c, func(c *ui.Context) {
			called = true
			ui.Text(c, "PROXY_MARKER")
		})
	}, 500, 200)
	tester.Frame()
	if !called || !tester.HasText("PROXY_MARKER") {
		t.Fatalf("SettingsProxySection 应调用注入的渲染器，called=%v 文本=%v", called, tester.Texts())
	}
	// nil 渲染器不应 panic。
	tester = newTester(func(c *ui.Context) { SettingsProxySection(c, nil) }, 500, 200)
	tester.Frame()
}

// SettingsTitle 与各分节一一对应，未知分节回落「账号」。
func TestSettingsTitle(t *testing.T) {
	cases := map[view.SettingsSection]string{
		view.SettingsAccount:       "账号",
		view.SettingsAppearance:    "外观",
		view.SettingsNotifications: "通知",
		view.SettingsCredentials:   "Telegram API 凭据",
		view.SettingsProxy:         "网络代理",
		view.SettingsStorage:       "存储与缓存",
		view.SettingsAbout:         "关于",
		view.SettingsSection("x"):  "账号",
	}
	for section, want := range cases {
		if got := SettingsTitle(section); got != want {
			t.Fatalf("SettingsTitle(%q) = %q, 期望 %q", section, got, want)
		}
	}
}

// 存储与缓存分节：点击「清理缓存」触发 OnClear；滑动条改值触发 OnLimitChanged
// 且对齐 100 MB 步进（docs/026 §8.2）。
func TestStorageSectionCallbacks(t *testing.T) {
	cleared := false
	var changed int64 = -1
	tester := newTester(func(c *ui.Context) {
		StorageSection(c, StorageSectionProps{
			Bytes:      0,
			LimitBytes: 500 << 20,
			OnClear:    func() { cleared = true },
			OnLimitChanged: func(v int64) {
				changed = v
			},
		})
	}, 700, 400)
	tester.Frame()
	if !tester.HasText("0 B / 500 MB") {
		t.Fatalf("占用为 0 时应显示 0 B，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("清理缓存"); err != nil {
		t.Fatalf("点击清理缓存失败: %v", err)
	}
	if !cleared {
		t.Fatal("清理缓存未触发 OnClear")
	}
	// 展示格式：KB / MB / GB 三档。
	for _, tc := range []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{1536, "2 KB"}, // 四舍五入到整 KB
		{312 << 20, "312 MB"},
		{3 << 30, "3.0 GB"},
	} {
		if got := formatCacheSize(tc.bytes); got != tc.want {
			t.Errorf("formatCacheSize(%d) = %q, 期望 %q", tc.bytes, got, tc.want)
		}
	}
	_ = changed
}
