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
	for _, want := range []string{"会话图标", "联系人图标", "设置图标"} {
		icon, ok := tester.Find(want)
		if !ok {
			t.Fatalf("导航栏缺少 SVG 图标 %q: %v", want, tester.Texts())
		}
		if icon.X < 11 || icon.X > 13 {
			t.Fatalf("导航项应左对齐（图标左缘 12 DIP），%s 实际 %+v", want, icon)
		}
	}
}

// TestNavAvatarCentered 顶部头像应在 72×72 格内水平、垂直居中。
func TestNavAvatarCentered(t *testing.T) {
	tester := renderComponent(func(c *ui.Context) {
		NavAvatar(c, NavAvatarProps{Initial: "我"})
	}, false)
	avatar, ok := tester.Find("头像：我")
	if !ok {
		t.Fatalf("找不到头像: %v", tester.Texts())
	}
	if avatar.W < 39 || avatar.W > 41 || avatar.H < 39 || avatar.H > 41 {
		t.Fatalf("头像尺寸应为 40×40，实际 %+v", avatar)
	}
	if avatar.X < 15 || avatar.X > 17 || avatar.Y < 15 || avatar.Y > 17 {
		t.Fatalf("头像应位于 72×72 格中心 (16,16)，实际 %+v", avatar)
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
		NavItem(c, NavItemProps{Label: "会话", Icon: navChatSVG, Active: true, OnClick: func() { clicks++ }})
	}, false)
	if !tester.HasText("会话") {
		t.Fatalf("缺少导航项文本: %v", tester.Texts())
	}
	icon, ok := tester.Find("会话图标")
	if !ok {
		t.Fatalf("缺少导航项 SVG 图标: %v", tester.Texts())
	}
	if icon.W < 15 || icon.W > 17 || icon.H < 15 || icon.H > 17 {
		t.Fatalf("导航图标尺寸应为 16×16，实际 %+v", icon)
	}
	if icon.X < 11 || icon.X > 13 {
		t.Fatalf("导航项应左对齐，图标左缘应为 12 DIP，实际 %+v", icon)
	}
	if err := tester.Click("会话"); err != nil {
		t.Fatalf("点击失败: %v", err)
	}
	tester.Frame()
	if clicks != 1 {
		t.Fatalf("OnClick 应触发 1 次，实际 %d", clicks)
	}
}
