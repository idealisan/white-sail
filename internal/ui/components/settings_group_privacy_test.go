package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 隐私与安全分组的组件测试：用内存快照模拟 Get/Set，验证条目存在与写入。
func privacyTestProps() (SettingGroupProps, map[string]string) {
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
		Values:      values,
		OpenSubPage: func(string) {},
	}, values
}

func newPrivacyTester(p SettingGroupProps) *ui.Tester {
	return newTester(func(c *ui.Context) { PrivacyGroupSection(c, p) }, 900, 2600)
}

// 隐私与安全分组应渲染 docs/033 第②节的主要条目（带分组前缀 Label）。
// 安全区的 7 个叶子已改为子页面入口，不再内联渲染子区块。
func TestPrivacyGroupRendersItems(t *testing.T) {
	p, _ := privacyTestProps()
	tester := newPrivacyTester(p)
	tester.Frame()
	labels := []string{
		"privacy-entry-2fa",
		"privacy-entry-ttl",
		"privacy-entry-local-passcode",
		"privacy-entry-passkeys",
		"privacy-entry-login-email",
		"privacy-entry-blocked",
		"privacy-entry-websites",
		"privacy-entry-sessions",
		"privacy-choice-phone",
		"privacy-choice-last-seen",
		"privacy-choice-photo",
		"privacy-choice-forwards",
		"privacy-choice-calls",
		"privacy-choice-voices",
		"privacy-choice-new-chats",
		"privacy-choice-birthday",
		"privacy-choice-gifts",
		"privacy-choice-bio",
		"privacy-choice-saved-music",
		"privacy-choice-groups",
		"privacy-switch-unknown-mute",
		"privacy-entry-clear-payments",
		"privacy-input-file-extensions",
		"privacy-switch-top-peers",
		"privacy-choice-self-destruct",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("找不到条目 %q，实际标签: %v", label, tester.Texts())
		}
	}
	for _, text := range []string{"两步验证密码", "电话号码", "上次在线时间", "简介", "长期未登录则销毁账号"} {
		if !tester.HasText(text) {
			t.Fatalf("隐私文案缺失 %q，实际文本: %v", text, tester.Texts())
		}
	}
	// 子区块已迁出分组，分组内不应再出现内联的 TTL 选择项。
	if _, ok := tester.Find("privacy-choice-ttl-value"); ok {
		t.Fatal("分组内不应再内联渲染 TTL 子区块")
	}
}

// 点击「推荐最常联系人」开关应写入 privacy_top_peers。
func TestPrivacyGroupSwitchWritesSetting(t *testing.T) {
	p, values := privacyTestProps()
	tester := newPrivacyTester(p)
	tester.Frame()
	if err := tester.Click("privacy-switch-top-peers"); err != nil {
		t.Fatalf("点击最常联系人开关失败: %v", err)
	}
	tester.Frame()
	if values[keyPrivacyTopPeers] != "false" {
		t.Fatalf("privacy_top_peers = %q，期望 false（默认 true，点击翻转）", values[keyPrivacyTopPeers])
	}
}

// 电话号码可见性选择应把约定字符串写入 privacy_phone。
// 单独渲染该卡片避免多个「所有人」选项文本互相干扰；默认「联系人」，
// 点击「所有人」应切换到 all。
func TestPrivacyGroupChoiceWritesSetting(t *testing.T) {
	p, values := privacyTestProps()
	tester := newTester(func(c *ui.Context) {
		settingsCard(c, func() {
			privacyEnumItem(c, p, "privacy_phone", "电话号码", "谁可以看到我的手机号",
				"phone", "contacts", privacyVisibilityOptions())
		})
	}, 900, 300)
	tester.Frame()
	if err := tester.Click("所有人"); err != nil {
		t.Fatalf("点击电话号码的「所有人」选项失败: %v", err)
	}
	tester.Frame()
	got, ok := values["privacy_phone"]
	if !ok {
		t.Fatal("点击选择后未调用 p.Set")
	}
	if got != "all" {
		t.Fatalf("privacy_phone = %q，期望 all", got)
	}
}

// 安全区叶子入口点击应触发 p.OpenSubPage 并传入正确的 id。
func TestPrivacyGroupEntryOpensSubPage(t *testing.T) {
	cases := []struct {
		label, id string
	}{
		{"privacy-entry-2fa", subPrivacyCloudPass},
		{"privacy-entry-ttl", subPrivacyTTL},
		{"privacy-entry-local-passcode", subPrivacyLocalPass},
		{"privacy-entry-passkeys", subPrivacyPasskeys},
		{"privacy-entry-blocked", subPrivacyBlocked},
		{"privacy-entry-websites", subPrivacyWebsites},
		{"privacy-entry-sessions", subPrivacySessions},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			p, _ := privacyTestProps()
			var opened string
			p.OpenSubPage = func(id string) { opened = id }
			tester := newPrivacyTester(p)
			tester.Frame()
			if err := tester.Click(tc.label); err != nil {
				t.Fatalf("点击 %s 失败: %v", tc.label, err)
			}
			if opened != tc.id {
				t.Fatalf("OpenSubPage(%q)，期望 %q", opened, tc.id)
			}
		})
	}
}

// 登录邮箱仍是分组内本地条目：点击应写设置值，而非打开子页面。
func TestPrivacyLoginEmailEntryWritesSetting(t *testing.T) {
	p, values := privacyTestProps()
	p.OpenSubPage = func(id string) { t.Fatalf("登录邮箱不应打开子页面，却打开了 %q", id) }
	tester := newPrivacyTester(p)
	tester.Frame()
	if err := tester.Click("privacy-entry-login-email"); err != nil {
		t.Fatalf("点击登录邮箱入口失败: %v", err)
	}
	tester.Frame()
	if values[keyPrivacyLoginEmail] != "opened" {
		t.Fatalf("入口点击后值 = %q，期望 opened", values[keyPrivacyLoginEmail])
	}
}
