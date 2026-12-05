package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 通知分组的组件测试：用内存快照模拟 Get/Set，验证条目存在与写入。
func notifyTestProps() (SettingGroupProps, map[string]string) {
	values := map[string]string{}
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
	}, values
}

func newNotifyTester(p SettingGroupProps) *ui.Tester {
	return newTester(func(c *ui.Context) { NotificationsGroupSection(c, p) }, 900, 2400)
}

// 通知分组应渲染 docs/033 第①节的主要条目（带分组前缀 Label）。
func TestNotificationsGroupRendersItems(t *testing.T) {
	p, _ := notifyTestProps()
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
		"notify-switch-private",
		"notify-switch-groups",
		"notify-switch-channels",
		"notify-switch-reactions",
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
		"notify-choice-react-messages",
		"notify-choice-react-polls",
		"notify-switch-react-sender",
		"notify-switch-private-enable",
		"notify-switch-groups-enable",
		"notify-switch-channels-enable",
		"notify-entry-private-exceptions",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("找不到条目 %q，实际标签: %v", label, tester.Texts())
		}
	}
	if !tester.HasText("桌面通知") || !tester.HasText("显示消息内容") {
		t.Fatalf("通知文案缺失，实际文本: %v", tester.Texts())
	}
}

// 点击桌面通知开关应把新值写回 key。
func TestNotificationsGroupSwitchWritesSetting(t *testing.T) {
	p, values := notifyTestProps()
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
	p, values := notifyTestProps()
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

// 反应通知的可见范围选择应把约定字符串写入设置。
// 单独渲染该卡片避免多个「所有人」选项文本互相干扰；默认选中「联系人」，
// 点击「所有人」选项文本应切换到 all。
func TestNotificationsGroupChoiceWritesSetting(t *testing.T) {
	p, values := notifyTestProps()
	tester := newTester(func(c *ui.Context) { notifyReactionsCard(c, p) }, 900, 400)
	tester.Frame()
	if err := tester.Click("所有人"); err != nil {
		t.Fatalf("点击反应通知的「所有人」选项失败: %v", err)
	}
	tester.Frame()
	got, ok := values[keyNotifyReactMessages]
	if !ok {
		t.Fatal("点击选择后未调用 p.Set")
	}
	if got != "all" {
		t.Fatalf("notify_react_messages = %q，期望 all", got)
	}
}

// 入口行点击应记录访问（p.Set 被调用）。
func TestNotificationsGroupEntryWritesSetting(t *testing.T) {
	p, values := notifyTestProps()
	tester := newNotifyTester(p)
	tester.Frame()
	if err := tester.Click("notify-entry-private-exceptions"); err != nil {
		t.Fatalf("点击例外入口失败: %v", err)
	}
	tester.Frame()
	if values["notify_private_exceptions"] != "opened" {
		t.Fatalf("入口点击后值 = %q，期望 opened", values["notify_private_exceptions"])
	}
}
