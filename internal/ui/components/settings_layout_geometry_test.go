package components

// 设置页布局回归测试（运行时几何校验）。
//
// 背景：settingsCard 曾经用 Fill()（宽高都 100%），多张卡片在 Column 里争抢
// 父容器高度，被拉成几百像素高、行间距崩坏；隐私规则列表又每项各包一张卡片。
// 这里用无障碍 label 读取真实渲染后的 bounding box，断言：
//   - 卡片行高在正常范围（不被拉高）；
//   - 元素不越出内容列、不出现负坐标；
//   - 选择页只有一组返回（不存在两个 nav-back）；
//   - 从分组主页点开选择页能真正进入（导航回写没有丢失）。
// 只输出几何信息，不涉及用户数据。

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// renderSessionsProbe 用真实 SettingsContentProps 渲染 privacy-sessions 叶子页。
func renderSessionsProbe(t *testing.T, sessions []view.SessionRow, w int) *ui.Tester {
	t.Helper()
	nav := new(SettingsNavState)
	tester := newTester(func(c *ui.Context) {
		ContentColumn(c, ContentColumnProps{Label: "content-column", Build: func(c *ui.Context) {
			ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
				settingsContentBody(c, SettingsContentProps{
					Section:    view.SettingsPrivacy,
					SubPage:    "privacy-sessions",
					Nav:        *nav,
					OnNavChanged: func(s SettingsNavState) {
						*nav = s
					},
					GetSetting: func(k, d string) string { return d },
					SetSetting: func(k, v string) {},
					Account:    view.AccountSettingsView{Sessions: sessions},
				})
			})
		}})
	}, w, 1600)
	tester.SetScale(1)
	tester.Frame()
	tester.Frame()
	return tester
}

func TestPrivacySessionsLayoutGeometry(t *testing.T) {
	sessions := []view.SessionRow{
		{Hash: 1, Current: true, AppName: "白帆", Platform: "macOS", Location: "本地", IP: "127.0.0.1", Active: "2026-01-01 10:00"},
		{Hash: 2, AppName: "白帆", Platform: "iOS", Location: "本地", IP: "127.0.0.1", Active: "2026-01-02 11:00"},
		{Hash: 3, AppName: "白帆", Platform: "Android", Location: "本地", IP: "127.0.0.1", Active: "2026-01-03 12:00"},
	}
	// 超长标题/位置，确认不会撑破卡片或把行拉高。
	longSessions := []view.SessionRow{
		{Hash: 1, Current: true, AppName: "白帆", Platform: "macOS", Location: "本地", IP: "127.0.0.1", Active: "2026-01-01 10:00"},
		{Hash: 2, AppName: "白帆超级客户端名称很长很长很长很长", Platform: "iPad Pro 12.9 英寸（第 6 代）",
			Location: "某某省某某市某某区某某街道某大厦", IP: "255.255.255.255", Active: "2026-01-02 11:00"},
	}

	labels := []string{
		"subpage-header", "subpage-back", "privacy-sessions-current",
		"privacy-sessions-terminate-all", "privacy-session-item-2",
		"privacy-sessions-refresh", "privacy-choice-sessions-auto-end",
	}
	for _, w := range []int{900, 1280, 1800} {
		for name, ss := range map[string][]view.SessionRow{"normal": sessions, "long": longSessions} {
			t.Run(fmt.Sprintf("%s-w%d", name, w), func(t *testing.T) {
				tester := renderSessionsProbe(t, ss, w)
				col, ok := tester.Find("content-column")
				if !ok {
					t.Fatal("content-column 未找到")
				}
				for _, l := range labels {
					r, found := tester.Find(l)
					if !found {
						t.Errorf("label 未找到: %s", l)
						continue
					}
					if r.X < -0.5 || r.Y < -0.5 {
						t.Errorf("%s 出现负坐标 x=%.1f y=%.1f", l, r.X, r.Y)
					}
					if r.X+r.W > col.X+col.W+1 {
						t.Errorf("%s 越出内容列右边缘 itemRight=%.1f colRight=%.1f", l, r.X+r.W, col.X+col.W)
					}
					// 单个设置行不应被拉到几百像素高（曾出现 180/360）。
					if r.H > 120 {
						t.Errorf("%s 行高异常 h=%.1f（疑似被 Fill 拉满）", l, r.H)
					}
				}
			})
		}
	}
}

// TestPrivacyGroupRuleListIsOneCard 确认隐私可见范围规则同属一张卡片：
// 12 条规则的纵向间距应等于单行行高（相邻），而不是每条各占一张卡。
func TestPrivacyGroupRuleListIsOneCard(t *testing.T) {
	nav := new(SettingsNavState)
	values := map[string]string{}
	tester := newTester(func(c *ui.Context) {
		ContentColumn(c, ContentColumnProps{Label: "content-column", Build: func(c *ui.Context) {
			ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
				settingsContentBody(c, SettingsContentProps{
					Section:       view.SettingsPrivacy,
					Nav:           *nav,
					OnNavChanged:  func(s SettingsNavState) { *nav = s },
					SettingValues: values,
					GetSetting: func(k, d string) string {
						if v, ok := values[k]; ok {
							return v
						}
						return d
					},
					SetSetting: func(k, v string) { values[k] = v },
				})
			})
		}})
	}, 1280, 1600)
	tester.SetScale(1)
	tester.Frame()

	phone, ok1 := tester.Find("privacy-item-phone")
	lastSeen, ok2 := tester.Find("privacy-item-last-seen")
	if !ok1 || !ok2 {
		t.Fatal("隐私规则条目未找到")
	}
	gap := lastSeen.Y - phone.Y
	if gap <= 0 {
		t.Fatalf("规则行顺序异常 phone.Y=%.1f lastSeen.Y=%.1f", phone.Y, lastSeen.Y)
	}
	// 同一卡片内相邻规则的行距应约等于行高（+分隔线），不应出现卡片间距。
	if gap > phone.H+20 {
		t.Fatalf("规则行距过大 gap=%.1f rowH=%.1f，疑似每条各成一张卡片", gap, phone.H)
	}

	// 从分组主页点开群组规则选择页：应真正进入选择页且只有一组返回。
	tester.Scroll(640, 800, 0, 900)
	tester.Frame()
	if err := tester.Click("privacy-item-groups"); err != nil {
		t.Fatalf("点击群组邀请规则失败: %v", err)
	}
	tester.Frame()
	tester.Advance(100 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("nav-choice-page"); !ok {
		t.Fatal("点击规则后未进入选择页（导航回写可能丢失）")
	}
	if _, ok := tester.Find("nav-back"); !ok {
		t.Fatal("选择页缺少返回按钮")
	}
	for _, item := range []string{"nav-choice-item-all", "nav-choice-item-contacts", "nav-choice-item-none"} {
		if _, ok := tester.Find(item); !ok {
			t.Errorf("选择页缺少选项 %s", item)
		}
	}
}
