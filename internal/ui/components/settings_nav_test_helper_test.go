package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// navHost 是一个最小的设置导航宿主：模拟骨架把 p.Nav 传给叶子子页，
// 并在有压栈时渲染栈顶页面、把帧内变化回写到 p.Nav。
// 用于在组件测试里驱动真实的「点开 → 选择/返回」链路。
type navHost struct {
	*ui.Tester
	p   SettingGroupProps
	nav *SettingsNavState
}

// newNavHost 构造导航宿主：build 负责渲染分组主页或叶子子页正文，
// 收到的 SettingGroupProps 已绑定导航（其 Nav 指向宿主的栈）。
func newNavHost(t *testing.T, p SettingGroupProps, build func(c *ui.Context, p SettingGroupProps)) *navHost {
	t.Helper()
	nav := new(SettingsNavState)
	h := &navHost{p: settingGroupPropsWithNav(p, nav), nav: nav}
	h.Tester = newTester(func(c *ui.Context) {
		if nav.Depth > 0 {
			frame := nav.navTop()
			if state := settingsNavPageView(c, h.p, frame); state != nil {
				*nav = *state
			}
			return
		}
		build(c, h.p)
	}, 900, 1600)
	h.Frame()
	return h
}
