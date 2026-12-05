package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 子页面测试：通知子页面组件按 id 渲染对应条目，控件 Label 带 notify- 前缀。
func notifySubPageTester(t *testing.T, id string, p SettingGroupProps) *ui.Tester {
	t.Helper()
	return newTester(func(c *ui.Context) { NotificationsSubPage(c, id, p) }, 900, 1200)
}

// 三种对话类型页各自渲染启用/声音/提示音/每对话音量/例外条目。
func TestNotifyTypeSubPagesRenderItems(t *testing.T) {
	for _, spec := range notifyTypeSpecs {
		p, _, _ := notifyTestProps()
		tester := notifySubPageTester(t, spec.id, p)
		tester.Frame()
		labels := []string{
			"notify-item-" + spec.name + "-enable",
			"notify-switch-" + spec.name + "-enable",
			"notify-switch-" + spec.name + "-sound",
			"notify-choice-" + spec.name + "-tone",
			"notify-switch-" + spec.name + "-per-chat-volume",
			"notify-entry-" + spec.name + "-add-exception",
			"notify-entry-" + spec.name + "-clear-exceptions",
		}
		for _, label := range labels {
			if _, ok := tester.Find(label); !ok {
				t.Fatalf("子页 %s 找不到条目 %q，实际标签: %v", spec.id, label, tester.Texts())
			}
		}
		if !tester.HasText(spec.title + "启用通知") || !tester.HasText("添加例外") || !tester.HasText("清除所有例外") {
			t.Fatalf("子页 %s 文案缺失，实际文本: %v", spec.id, tester.Texts())
		}
	}
}

// 三个类型页互不串扰：私聊页不应出现群组页的控件。
func TestNotifyTypeSubPagesAreIndependent(t *testing.T) {
	p, _, _ := notifyTestProps()
	tester := notifySubPageTester(t, subNotifyTypePrivate, p)
	tester.Frame()
	if _, ok := tester.Find("notify-switch-groups-sound"); ok {
		t.Fatal("私聊通知页不应渲染群组通知的控件")
	}
}

// 类型页的开关与例外入口经 SettingGroupProps 写设置。
func TestNotifyTypeSubPageWritesSettings(t *testing.T) {
	p, values, _ := notifyTestProps()
	tester := notifySubPageTester(t, subNotifyTypePrivate, p)
	tester.Frame()
	if err := tester.Click("notify-switch-private-enable"); err != nil {
		t.Fatalf("点击启用通知开关失败: %v", err)
	}
	tester.Frame()
	if values["notify_private_enable"] != "false" {
		t.Fatalf("notify_private_enable = %q，期望 false", values["notify_private_enable"])
	}
	if err := tester.Click("notify-entry-private-add-exception"); err != nil {
		t.Fatalf("点击添加例外入口失败: %v", err)
	}
	tester.Frame()
	if values["notify_private_add_exception"] != "opened" {
		t.Fatalf("notify_private_add_exception = %q，期望 opened", values["notify_private_add_exception"])
	}
}

// 反应通知子页渲染消息反应/投票表决/显示发送者条目。
func TestNotifyReactionsSubPageRendersItems(t *testing.T) {
	p, _, _ := notifyTestProps()
	tester := notifySubPageTester(t, subNotifyReactions, p)
	tester.Frame()
	labels := []string{
		"notify-choice-react-messages",
		"notify-choice-react-polls",
		"notify-switch-react-sender",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("反应通知子页找不到条目 %q，实际标签: %v", label, tester.Texts())
		}
	}
	if !tester.HasText("消息反应") || !tester.HasText("投票表决") || !tester.HasText("显示发送者") {
		t.Fatalf("反应通知子页文案缺失，实际文本: %v", tester.Texts())
	}
}

// 反应通知子页的选择写入约定字符串。
func TestNotifyReactionsSubPageChoiceWritesSetting(t *testing.T) {
	p, values, _ := notifyTestProps()
	tester := notifySubPageTester(t, subNotifyReactions, p)
	tester.Frame()
	if err := tester.Click("所有人"); err != nil {
		t.Fatalf("点击「所有人」选项失败: %v", err)
	}
	tester.Frame()
	if values[keyNotifyReactMessages] != "all" {
		t.Fatalf("notify_react_messages = %q，期望 all", values[keyNotifyReactMessages])
	}
}
