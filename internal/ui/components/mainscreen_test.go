package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// mainScreenHarness 持有 MainScreen 的跨帧指针，测试只注入合成状态与标签回调。
type mainScreenHarness struct {
	props MainScreenProps

	mode         LayoutMode
	stackContent bool
	stackShown   bool
	stackClosing bool
	closeFired   bool
	closingKind  string
	panelAnim    bool
	lastPanel    bool

	navigated []view.Screen
	sections  []view.SettingsSection
	closed    int
}

func newMainScreenHarness(state view.State, mode LayoutMode) *mainScreenHarness {
	h := &mainScreenHarness{mode: mode}
	label := func(s string) func(*ui.Context, float32) {
		return func(c *ui.Context, _ float32) { ui.Text(c, s) }
	}
	h.props = MainScreenProps{
		State:        state,
		Mode:         &h.mode,
		StackContent: &h.stackContent,
		StackShown:   &h.stackShown,
		StackClosing: &h.stackClosing,
		CloseFired:   &h.closeFired,
		ClosingKind:  &h.closingKind,
		PanelAnim:    &h.panelAnim,
		LastPanel:    &h.lastPanel,
		Handler: view.Callbacks{
			OnNavigateFn:        func(s view.Screen) { h.navigated = append(h.navigated, s) },
			OnSettingsSectionFn: func(s view.SettingsSection) { h.sections = append(h.sections, s) },
			OnCloseChatInfoFn:   func() { h.closed++ },
		},
		RenderChatPane:          label("chat-pane"),
		RenderContactsPane:      label("contacts-pane"),
		RenderSettingsPane:      label("settings-pane"),
		RenderContentColumn:     label("content-column"),
		RenderChatInfoColumn:    func(c *ui.Context) { ui.Text(c, "chat-info-column") },
		RenderChatInfoStackPage: func(c *ui.Context, _ float32) { ui.Text(c, "chat-info-stack") },
		RenderContentStackPage:  func(c *ui.Context, _ float32) { ui.Text(c, "content-stack") },
	}
	return h
}

func renderMainScreenHarness(h *mainScreenHarness, width, height int) *ui.Tester {
	tester := ui.NewTesterWith(func(c *ui.Context) {
		MainScreen(c, h.props)
	}, width, height, ui.TesterOptions{})
	tester.SetScale(1)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester
}

// TestMainScreenModes 覆盖五种布局模式、第二列三屏分发与覆盖页编排。
func TestMainScreenModes(t *testing.T) {
	cases := []struct {
		name      string
		width     int
		state     view.State
		mode      LayoutMode
		stack     bool
		want      []string
		notWant   []string
		wantReset bool
	}{
		{
			name: "four columns", width: 1200,
			state: view.State{Screen: view.ScreenMain, ChatInfoPanel: true}, mode: ModeFour,
			want: []string{"chat-pane", "content-column", "chat-info-column"}, wantReset: true,
		},
		{
			name: "three columns", width: 900,
			state: view.State{Screen: view.ScreenMain}, mode: ModeThree,
			want: []string{"chat-pane", "content-column"}, notWant: []string{"chat-info-column"}, wantReset: true,
		},
		{
			name: "list detail", width: 900,
			state: view.State{Screen: view.ScreenMain, ChatInfoPanel: true}, mode: ModeListDetail,
			want: []string{"chat-pane", "chat-info-stack"}, notWant: []string{"content-column"},
		},
		{
			name: "detail only", width: 600,
			state: view.State{Screen: view.ScreenMain, ChatInfoPanel: true}, mode: ModeDetail,
			want: []string{"chat-info-stack"}, notWant: []string{"chat-pane", "content-column"},
		},
		{
			name: "narrow list", width: 600,
			state: view.State{Screen: view.ScreenMain}, mode: ModeNarrow,
			want: []string{"chat-pane"}, notWant: []string{"content-stack"}, wantReset: true,
		},
		{
			name: "narrow content stack", width: 600,
			state: view.State{Screen: view.ScreenMain}, mode: ModeNarrow, stack: true,
			want: []string{"chat-pane", "content-stack"},
		},
		{
			name: "settings pane", width: 900,
			state: view.State{Screen: view.ScreenSettings}, mode: ModeThree,
			want: []string{"settings-pane", "content-column"}, notWant: []string{"chat-pane"}, wantReset: true,
		},
		{
			name: "contacts pane", width: 900,
			state: view.State{Screen: view.ScreenContacts}, mode: ModeThree,
			want: []string{"contacts-pane", "content-column"}, notWant: []string{"chat-pane"}, wantReset: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newMainScreenHarness(tc.state, tc.mode)
			h.stackContent = tc.stack
			h.stackShown = true
			h.stackClosing = true
			h.closeFired = true
			h.closingKind = "detail"
			tester := renderMainScreenHarness(h, tc.width, 800)
			for _, want := range tc.want {
				if !tester.HasText(want) {
					t.Fatalf("缺少 %q，实际文本: %v", want, tester.Texts())
				}
			}
			for _, notWant := range tc.notWant {
				if tester.HasText(notWant) {
					t.Fatalf("不应出现 %q，实际文本: %v", notWant, tester.Texts())
				}
			}
			if tc.wantReset {
				if h.stackShown || h.stackClosing || h.closeFired || h.closingKind != "" {
					t.Fatalf("无覆盖页时应复位动画状态: %+v", h)
				}
			}
		})
	}
}

// TestMainScreenNavCallbacks 导航头像与导航项应回抛事件；窄屏切换导航会收起第三列。
func TestMainScreenNavCallbacks(t *testing.T) {
	h := newMainScreenHarness(view.State{Screen: view.ScreenMain}, ModeNarrow)
	h.stackContent = true
	tester := renderMainScreenHarness(h, 600, 800)

	if err := tester.Click("会话"); err != nil {
		t.Fatalf("点击会话失败: %v", err)
	}
	tester.Frame()
	if len(h.navigated) != 1 || h.navigated[0] != view.ScreenMain {
		t.Fatalf("OnNavigate = %v，期望 [main]", h.navigated)
	}
	if h.stackContent {
		t.Fatal("点击导航后应收起窄屏第三列")
	}

	if err := tester.Click("账户"); err != nil {
		t.Fatalf("点击账户失败: %v", err)
	}
	tester.Frame()
	if len(h.navigated) != 2 || h.navigated[1] != view.ScreenSettings {
		t.Fatalf("头像 OnNavigate = %v，期望追加 settings", h.navigated)
	}
	if len(h.sections) != 1 || h.sections[0] != view.SettingsAccount {
		t.Fatalf("OnSettingsSection = %v，期望 [account]", h.sections)
	}
}

// TestAccountInitial 覆盖显示名、用户名、手机号末位与默认「我」。
func TestAccountInitial(t *testing.T) {
	cases := []struct {
		name string
		acct view.Account
		want string
	}{
		{name: "display name", acct: view.Account{DisplayName: "  Alice "}, want: "A"},
		{name: "username", acct: view.Account{Username: " bob "}, want: "b"},
		{name: "phone last digit", acct: view.Account{Phone: "+86 **** **** 1234"}, want: "4"},
		{name: "phone without digit", acct: view.Account{Phone: "未知"}, want: "我"},
		{name: "empty", acct: view.Account{}, want: "我"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := accountInitial(tc.acct); got != tc.want {
				t.Fatalf("accountInitial(%+v) = %q，期望 %q", tc.acct, got, tc.want)
			}
		})
	}
}

// TestLayoutModes 覆盖 RawMode / CurrentMode 的阈值、迟滞与详情开关。
func TestLayoutModes(t *testing.T) {
	panel := view.State{Screen: view.ScreenMain, ChatInfoPanel: true}
	plain := view.State{Screen: view.ScreenMain}
	for _, tc := range []struct {
		w     float32
		state view.State
		want  LayoutMode
	}{
		{w: 1200, state: panel, want: ModeFour},
		{w: 900, state: panel, want: ModeListDetail},
		{w: 600, state: panel, want: ModeDetail},
		{w: 900, state: plain, want: ModeThree},
		{w: 600, state: plain, want: ModeNarrow},
		{w: 600, state: view.State{Screen: view.ScreenSettings, ChatInfoPanel: true}, want: ModeNarrow},
	} {
		if got := RawMode(tc.w, tc.state.ChatInfoPanel && tc.state.Screen == view.ScreenMain); got != tc.want {
			t.Fatalf("RawMode(%v, %+v) = %v，期望 %v", tc.w, tc.state, got, tc.want)
		}
	}

	if got := CurrentMode(900, plain, ModeThree); got != ModeThree {
		t.Fatalf("同模式应保持 ModeThree，实际 %v", got)
	}
	// 跨 tier 升档需越过 WideThree + HystDIP；未越过时保留原模式。
	if got := CurrentMode(WideThree+HystDIP-1, plain, ModeNarrow); got != ModeNarrow {
		t.Fatalf("未越过迟滞不应切到 ModeThree，实际 %v", got)
	}
	if got := CurrentMode(WideThree+HystDIP, plain, ModeNarrow); got != ModeThree {
		t.Fatalf("越过迟滞应切到 ModeThree，实际 %v", got)
	}
	if got := CurrentMode(WideFour-HystDIP+1, panel, ModeFour); got != ModeFour {
		t.Fatalf("四列降档未越过 WideFour-HystDIP 应保留，实际 %v", got)
	}
	if got := CurrentMode(WideFour-HystDIP, panel, ModeFour); got != ModeListDetail {
		t.Fatalf("四列降档越过 WideFour-HystDIP 应切到 ModeListDetail，实际 %v", got)
	}
	if got := CurrentMode(WideThree, plain, ModeFour); got != ModeThree {
		t.Fatalf("跨 tier 降档越过阈值应切到 ModeThree，实际 %v", got)
	}
	if got := CurrentMode(WideFour+HystDIP, panel, ModeListDetail); got != ModeFour {
		t.Fatalf("跨 tier 升档越过阈值应切到 ModeFour，实际 %v", got)
	}
	// 第四列开关是显式操作，不受宽度迟滞拦截（AC-37）：
	// 宽屏关闭应立即回到三列，迟滞区间内打开也应立即进入四列。
	if got := CurrentMode(1280, plain, ModeFour); got != ModeThree {
		t.Fatalf("宽屏关闭第四列应立即切到 ModeThree，实际 %v", got)
	}
	if got := CurrentMode(WideFour+3, panel, ModeThree); got != ModeFour {
		t.Fatalf("迟滞区间内打开第四列应立即切到 ModeFour，实际 %v", got)
	}
}

// TestStackAnimationHelpers 覆盖覆盖页关闭请求、复位与滑入/滑出分支。
func TestStackAnimationHelpers(t *testing.T) {
	h := newMainScreenHarness(view.State{}, ModeNarrow)
	requestStackClose("detail", h.props)
	if !h.stackClosing || h.closingKind != "detail" {
		t.Fatalf("requestStackClose 未置位: %+v", h)
	}
	// 已在关闭中时忽略后续请求。
	requestStackClose("content", h.props)
	if h.closingKind != "detail" {
		t.Fatalf("关闭中不应改写 closingKind，实际 %q", h.closingKind)
	}
	resetStackAnim(h.props)
	if h.stackShown || h.stackClosing || h.closeFired || h.closingKind != "" {
		t.Fatalf("resetStackAnim 未复位: %+v", h)
	}

	t.Run("slide in", func(t *testing.T) {
		h := newMainScreenHarness(view.State{}, ModeNarrow)
		tester := ui.NewTesterWith(func(c *ui.Context) {
			page := ui.Box(c).Width(300).Height(200)
			renderStackSlide(page, 300, h.props)
		}, 400, 300, ui.TesterOptions{})
		tester.Frame()
		tester.Frame()
		if !h.stackShown {
			t.Fatal("首次滑入应标记 stackShown")
		}
	})

	for _, tc := range []struct {
		name string
		kind string
	}{
		{name: "close detail", kind: "detail"},
		{name: "close content", kind: "content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newMainScreenHarness(view.State{}, ModeNarrow)
			h.stackShown = true
			h.stackClosing = true
			h.stackContent = true
			h.closingKind = tc.kind
			tester := ui.NewTesterWith(func(c *ui.Context) {
				page := ui.Box(c).Width(300).Height(200)
				renderStackSlide(page, 300, h.props)
			}, 400, 300, ui.TesterOptions{})
			tester.Frame()
			tester.Frame()
			if !h.closeFired {
				t.Fatal("滑出到位后应标记 closeFired")
			}
			if tc.kind == "detail" && h.closed != 1 {
				t.Fatalf("detail 关闭应回抛 OnCloseChatInfo，实际 %d", h.closed)
			}
			if tc.kind == "content" && h.stackContent {
				t.Fatal("content 关闭后应收起第三列")
			}
		})
	}

	t.Run("already fired", func(t *testing.T) {
		h := newMainScreenHarness(view.State{}, ModeNarrow)
		h.stackShown = true
		h.stackClosing = true
		h.closeFired = true
		h.closingKind = "detail"
		tester := ui.NewTesterWith(func(c *ui.Context) {
			page := ui.Box(c).Width(300).Height(200)
			renderStackSlide(page, 300, h.props)
		}, 400, 300, ui.TesterOptions{})
		tester.Frame()
		if h.closed != 0 {
			t.Fatalf("closeFired 后不应重复回抛，实际 %d", h.closed)
		}
	})
}

// TestContentStackPage 覆盖窄屏第三列覆盖页正文、滑入回调与 ESC 返回。
func TestContentStackPage(t *testing.T) {
	back, slides := 0, 0
	tester := renderComponent(func(c *ui.Context) {
		ContentStackPage(c, ContentStackPageProps{
			PageW: 300,
			StackSlide: func(page ui.Element, _ float32) {
				slides++
				page.Transform(ui.Translation(0, 0))
			},
			OnBack: func() { back++ },
			Body:   func(c *ui.Context) { ui.Text(c, "stack-body") },
		})
	}, false)
	if slides == 0 {
		t.Fatal("覆盖页应调用 StackSlide")
	}
	if !tester.HasText("stack-body") {
		t.Fatalf("覆盖页缺少正文: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if back != 1 {
		t.Fatalf("ESC 应触发 OnBack 一次，实际 %d", back)
	}
}
