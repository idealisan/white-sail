package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 通知分组的组件测试：用内存快照模拟 Get/Set 与 OpenSubPage。
func notifyTestProps() (SettingGroupProps, map[string]string, *[]string) {
	values := map[string]string{}
	opened := &[]string{}
	return SettingGroupProps{
		Get: func(key, def string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return def
		},
		Set: func(key, value string) func() {
			values[key] = value
			return nil
		},
		Values: values,
		OpenSubPage: func(id string) {
			*opened = append(*opened, id)
		},
	}, values, opened
}

func newNotifyTester(p SettingGroupProps) *ui.Tester {
	return newTester(func(c *ui.Context) { NotificationsGroupSection(c, p) }, 900, 2400)
}

// 通知分组应渲染 docs/033 第①节的主要条目（带分组前缀 Label）。
func TestNotificationsGroupRendersItems(t *testing.T) {
	p, _, _ := notifyTestProps()
	tester := newNotifyTester(p)
	tester.Frame()
	labels := []string{
		"notify-switch-show-from",
		"notify-switch-desktop",
		"notify-switch-flash",
		"notify-switch-sound",
		"notify-slider-volume",
		"notify-switch-show-name",
		"notify-switch-show-text",
		"notify-entry-private",
		"notify-entry-groups",
		"notify-entry-channels",
		"notify-entry-reactions",
		"notify-switch-joined",
		"notify-switch-pinned",
		"notify-switch-calls",
		"notify-switch-badge-muted-chats",
		"notify-switch-badge-muted-folders",
		"notify-switch-badge-unread",
		"notify-switch-native",
		"notify-switch-skip-focus",
		"notify-choice-display",
		"notify-choice-position",
		"notify-slider-count",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("找不到条目 %q，实际标签: %v", label, tester.Texts())
		}
	}
	if !tester.HasText("桌面通知") || !tester.HasText("显示消息内容") {
		t.Fatalf("通知文案缺失，实际文本: %v", tester.Texts())
	}
	// 按类型卡片已改为入口，不应再渲染原先的内联子区块控件。
	for _, label := range []string{
		"notify-switch-private-enable", "notify-switch-groups-enable",
		"notify-switch-channels-enable", "notify-entry-private-exceptions",
		"notify-choice-react-messages", "notify-switch-react-sender",
	} {
		if _, ok := tester.Find(label); ok {
			t.Fatalf("不应在分组页内联渲染子区块控件 %q", label)
		}
	}
}

// 点击桌面通知开关应把新值写回 key。
func TestNotificationsGroupSwitchWritesSetting(t *testing.T) {
	p, values, _ := notifyTestProps()
	tester := newNotifyTester(p)
	tester.Frame()
	if got := values[keyNotifyDesktop]; got != "" {
		t.Fatalf("点击前不应有写入，实际 %q", got)
	}
	if err := tester.Click("notify-switch-desktop"); err != nil {
		t.Fatalf("点击桌面通知开关失败: %v", err)
	}
	tester.Frame()
	got, ok := values[keyNotifyDesktop]
	if !ok {
		t.Fatal("点击开关后未调用 p.Set")
	}
	if got != "false" {
		t.Fatalf("notify_desktop = %q，期望 false（默认 true，点击翻转）", got)
	}
}

// 点击「显示发送者姓名」开关应写入 notify_show_name。
func TestNotificationsGroupShowNameWritesSetting(t *testing.T) {
	p, values, _ := notifyTestProps()
	tester := newNotifyTester(p)
	tester.Frame()
	if err := tester.Click("notify-switch-show-name"); err != nil {
		t.Fatalf("点击显示姓名开关失败: %v", err)
	}
	tester.Frame()
	if values[keyNotifyShowName] != "false" {
		t.Fatalf("notify_show_name = %q，期望 false", values[keyNotifyShowName])
	}
}

// 点击按类型的四个入口应各自打开对应子页面（AC: 入口调用 OpenSubPage）。
func TestNotificationsGroupEntriesOpenSubPage(t *testing.T) {
	cases := []struct {
		label string
		id    string
	}{
		{"notify-entry-private", subNotifyTypePrivate},
		{"notify-entry-groups", subNotifyTypeGroups},
		{"notify-entry-channels", subNotifyTypeChannels},
		{"notify-entry-reactions", subNotifyReactions},
	}
	for _, tc := range cases {
		p, _, opened := notifyTestProps()
		tester := newNotifyTester(p)
		tester.Frame()
		if err := tester.Click(tc.label); err != nil {
			t.Fatalf("点击入口 %q 失败: %v", tc.label, err)
		}
		tester.Frame()
		if len(*opened) != 1 || (*opened)[0] != tc.id {
			t.Fatalf("点击 %q 后 OpenSubPage = %v，期望 [%s]", tc.label, *opened, tc.id)
		}
	}
}
