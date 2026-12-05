package ui

// 设置子页面导航端到端测试（docs/033）：点击分组入口应通过 OnOpenSettingsSubPage
// 上抛叶子 id；回写 state 后第三栏渲染对应子页面；点返回清空 subpage 回分组主页。
import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func TestSettingsSubPageNavigation(t *testing.T) {
	var opened string
	app := New(State{Screen: ScreenSettings, SettingsSection: SettingsPrivacy}, view.Callbacks{
		OnOpenSettingsSubPageFn: func(id string) { opened = id },
	})
	tester := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{})
	tester.Frame()

	if err := tester.Click("privacy-entry-blocked"); err != nil {
		t.Fatalf("点击屏蔽用户入口失败: %v", err)
	}
	if opened != "privacy-blocked" {
		t.Fatalf("OnOpenSettingsSubPage = %q, 期望 privacy-blocked", opened)
	}

	// 模拟真实 app：回写 state.SettingsSubPage 后重新渲染。
	st := app.State()
	st.SettingsSubPage = "privacy-blocked"
	app.SetState(st)
	tester.Frame()
	if _, ok := tester.Find("subpage-back"); !ok {
		t.Fatal("子页面应显示返回箭头")
	}

	closed := false
	st2 := app.State()
	app2 := New(st2, view.Callbacks{
		OnCloseSettingsSubPageFn: func() { closed = true },
	})
	tt2 := ui.NewTesterWith(app2.view, 1280, 800, ui.TesterOptions{})
	tt2.Frame()
	if err := tt2.Click("subpage-back"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	if !closed {
		t.Fatal("点击返回未触发 OnCloseSettingsSubPage")
	}
}
