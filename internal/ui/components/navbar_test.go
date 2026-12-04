package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// TestNavBarRenders 导航栏应渲染头像格与三个导航项，激活项为当前屏幕。
func TestNavBarRenders(t *testing.T) {
	tester := renderComponent(func(c *ui.Context) {
		NavBar(c, NavBarProps{
			AvatarColor: 0x4A90D9,
			Initial:     "我",
			Active:      view.ScreenContacts,
		})
	}, false)
	for _, want := range []string{"账户", "我", "会话", "联系人", "设置"} {
		if !tester.HasText(want) {
			t.Fatalf("导航栏缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// TestNavBarClick 点击导航项触发 OnNavigate（携带目标屏幕），点击头像格触发 OnAvatarClick。
func TestNavBarClick(t *testing.T) {
	var navTo view.Screen
	avatarClicks := 0
	tester := renderComponent(func(c *ui.Context) {
		NavBar(c, NavBarProps{
			Initial:       "我",
			Active:        view.ScreenMain,
			OnAvatarClick: func() { avatarClicks++ },
			OnNavigate:    func(s view.Screen) { navTo = s },
		})
	}, false)
	if err := tester.Click("设置"); err != nil {
		t.Fatalf("点击设置失败: %v", err)
	}
	tester.Frame()
	if navTo != view.ScreenSettings {
		t.Fatalf("OnNavigate 应收到 ScreenSettings，实际 %v", navTo)
	}
	if err := tester.Click("账户"); err != nil {
		t.Fatalf("点击头像格失败: %v", err)
	}
	tester.Frame()
	if avatarClicks != 1 {
		t.Fatalf("OnAvatarClick 应触发 1 次，实际 %d", avatarClicks)
	}
}

// TestNavItemAlone 单个导航格渲染与点击。
func TestNavItemAlone(t *testing.T) {
	clicks := 0
	tester := renderComponent(func(c *ui.Context) {
		NavItem(c, NavItemProps{Label: "会话", Active: true, OnClick: func() { clicks++ }})
	}, false)
	if !tester.HasText("会话") {
		t.Fatalf("缺少导航项文本: %v", tester.Texts())
	}
	if err := tester.Click("会话"); err != nil {
		t.Fatalf("点击失败: %v", err)
	}
	tester.Frame()
	if clicks != 1 {
		t.Fatalf("OnClick 应触发 1 次，实际 %d", clicks)
	}
}
