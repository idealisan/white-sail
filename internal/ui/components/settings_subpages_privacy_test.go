package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 隐私子页面测试：每个 id 渲染对应条目，且敏感输入不写入设置存储。
func privacySubPageTester(t *testing.T, id string, p SettingGroupProps) *ui.Tester {
	t.Helper()
	return newTester(func(c *ui.Context) {
		PrivacySubPage(c, id, p)
	}, 900, 2400)
}

// 每个叶子子页面都应渲染 docs/033 要求的核心条目（无障碍 Label）。
func TestPrivacySubPagesRenderItems(t *testing.T) {
	cases := []struct {
		id     string
		labels []string
		texts  []string
	}{
		{
			id: subPrivacyBlocked,
			labels: []string{
				"privacy-blocked-add", "privacy-blocked-list",
			},
			texts: []string{"添加屏蔽用户", "已屏蔽的用户", "解除屏蔽"},
		},
		{
			id: subPrivacyWebsites,
			labels: []string{
				"privacy-websites-disconnect-all", "privacy-websites-list",
			},
			texts: []string{"断开所有连接", "已登录的网站"},
		},
		{
			id: subPrivacySessions,
			labels: []string{
				"privacy-sessions-current", "privacy-sessions-terminate-all",
				"privacy-sessions-incomplete", "privacy-sessions-other",
				"privacy-choice-sessions-auto-end",
			},
			texts: []string{"当前会话", "终止其他所有会话", "未完成的登录", "其他会话", "不活跃则自动终止"},
		},
		{
			id: subPrivacyTTL,
			labels: []string{
				"privacy-choice-ttl-delete-time", "privacy-input-ttl-custom",
				"privacy-ttl-apply-existing",
			},
			texts: []string{"消息自动删除时间", "自定义时间", "应用到现有聊天"},
		},
		{
			id: subPrivacyPasskeys,
			labels: []string{
				"privacy-passkeys-create", "privacy-passkeys-list",
			},
			texts: []string{"创建 Passkey", "Passkey"},
		},
		{
			id: subPrivacyCloudPass,
			labels: []string{
				"privacy-cloud-start", "privacy-cloud-manage",
				"privacy-cloud-input", "privacy-cloud-password-new",
				"privacy-cloud-hint", "privacy-cloud-email",
				"privacy-cloud-email-confirm", "privacy-cloud-login-email",
			},
			texts: []string{"设置云密码", "管理云密码", "输入云密码", "新云密码", "密码提示", "邮箱", "邮箱确认", "登录邮箱"},
		},
		{
			id: subPrivacyLocalPass,
			labels: []string{
				"privacy-local-create", "privacy-local-check",
				"privacy-local-manage", "privacy-choice-local-lock-time",
			},
			texts: []string{"创建本地密码", "校验本地密码", "管理本地密码", "锁定超时"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p, _ := privacyTestProps()
			tester := privacySubPageTester(t, tc.id, p)
			tester.Frame()
			for _, label := range tc.labels {
				if _, ok := tester.Find(label); !ok {
					t.Errorf("子页 %s 缺少 Label %q，实际标签: %v", tc.id, label, tester.Texts())
				}
			}
			for _, text := range tc.texts {
				if !tester.HasText(text) {
					t.Errorf("子页 %s 缺少文案 %q，实际文本: %v", tc.id, text, tester.Texts())
				}
			}
		})
	}
}

// 子页面中的操作入口点击后应经 p.Set 记录一次访问（仅标记值）。
func TestPrivacySubPageEntriesWriteSetting(t *testing.T) {
	cases := []struct {
		id, label, key string
	}{
		{subPrivacyBlocked, "privacy-blocked-add", keyPrivacyBlocked},
		{subPrivacyWebsites, "privacy-websites-disconnect-all", keyPrivacyWebsites},
		{subPrivacySessions, "privacy-sessions-terminate-all", keyPrivacyTerminate},
		{subPrivacyTTL, "privacy-ttl-apply-existing", keyPrivacyApplyTTL},
		{subPrivacyPasskeys, "privacy-passkeys-create", keyPrivacyPasskeys},
		{subPrivacyCloudPass, "privacy-cloud-start", keyPrivacy2FA},
		{subPrivacyLocalPass, "privacy-local-manage", keyPrivacyPasscode},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p, values := privacyTestProps()
			tester := privacySubPageTester(t, tc.id, p)
			tester.Frame()
			if err := tester.Click(tc.label); err != nil {
				t.Fatalf("点击 %s 失败: %v", tc.label, err)
			}
			tester.Frame()
			if values[tc.key] != "opened" {
				t.Fatalf("%s = %q，期望 opened", tc.key, values[tc.key])
			}
		})
	}
}

// 会话子页的「不活跃则自动终止」是 4 项 Segmented，点击应写入设置值。
func TestPrivacySubPageChoiceWritesSetting(t *testing.T) {
	p, values := privacyTestProps()
	tester := privacySubPageTester(t, subPrivacySessions, p)
	tester.Frame()
	if err := tester.Click("1 周"); err != nil {
		t.Fatalf("点击 1 周失败: %v", err)
	}
	tester.Frame()
	if values[keyPrivacyAutoEnd] != "1w" {
		t.Fatalf("%s = %q，期望 1w", keyPrivacyAutoEnd, values[keyPrivacyAutoEnd])
	}
}

// 云密码与本地密码子页的密码/邮箱输入不得写入设置存储（安全敏感值只存局部状态）。
func TestPrivacySubPagesDoNotPersistSecrets(t *testing.T) {
	for _, id := range []string{subPrivacyCloudPass, subPrivacyLocalPass} {
		t.Run(id, func(t *testing.T) {
			p, values := privacyTestProps()
			tester := privacySubPageTester(t, id, p)
			tester.Frame()
			// 渲染一帧后，设置存储不应新增任何密码/邮箱相关 key。
			for k := range values {
				if k == "privacy_2fa" || k == "privacy_local_passcode" {
					t.Fatalf("子页 %s 不应主动写入 %q", id, k)
				}
			}
			if len(values) != 0 {
				t.Fatalf("子页 %s 渲染不应写入任何设置，实际: %v", id, values)
			}
		})
	}
}

// 未知 id 应渲染占位提示，不崩溃。
func TestPrivacySubPageUnknownID(t *testing.T) {
	p, _ := privacyTestProps()
	tester := privacySubPageTester(t, "privacy-unknown", p)
	tester.Frame()
	if !tester.HasText("隐私子页 privacy-unknown") {
		t.Fatalf("未知 id 应渲染占位提示，实际文本: %v", tester.Texts())
	}
}
