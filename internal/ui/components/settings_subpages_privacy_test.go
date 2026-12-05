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
				"info-entry-privacy-page-blocked-add", "privacy-blocked-list",
			},
			texts: []string{"添加屏蔽用户", "已屏蔽的用户", "解除屏蔽"},
		},
		{
			id: subPrivacyWebsites,
			labels: []string{
				"info-entry-privacy-page-websites-disconnect-all", "privacy-websites-list",
			},
			texts: []string{"断开所有连接", "已登录的网站"},
		},
		{
			id: subPrivacySessions,
			labels: []string{
				"info-entry-privacy-page-sessions-current", "info-entry-privacy-page-sessions-terminate-all",
				"info-entry-privacy-page-sessions-incomplete", "info-entry-privacy-page-sessions-other",
				"privacy-choice-sessions-auto-end",
			},
			texts: []string{"当前会话", "终止其他所有会话", "未完成的登录", "其他会话", "不活跃则自动终止"},
		},
		{
			id: subPrivacyTTL,
			labels: []string{
				"privacy-choice-ttl-delete-time", "privacy-input-ttl-custom",
				"info-entry-privacy-page-ttl-apply-existing",
			},
			texts: []string{"消息自动删除时间", "自定义时间", "应用到现有聊天"},
		},
		{
			id: subPrivacyPasskeys,
			labels: []string{
				"info-entry-privacy-page-passkeys-create", "privacy-passkeys-list",
			},
			texts: []string{"创建 Passkey", "Passkey"},
		},
		{
			// 云密码首屏是一行「设置两步验证」入口，点击才弹密码层。
			id:     subPrivacyCloudPass,
			labels: []string{"privacy-cloud-setup"},
			texts:  []string{"设置两步验证"},
		},
		{
			// 本地密码首屏是一行「启用本地密码锁」入口，点击才弹密码层。
			id:     subPrivacyLocalPass,
			labels: []string{"privacy-local-enable"},
			texts:  []string{"启用本地密码锁"},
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

// 子页面中的操作入口点击后应弹出说明/确认/选择弹层（不再是只写标记值的死入口）。
func TestPrivacySubPageEntriesWriteSetting(t *testing.T) {
	cases := []struct {
		id, label, dialogLabel string
	}{
		{subPrivacyBlocked, "info-entry-privacy-page-blocked-add", "info-ok"},
		{subPrivacyWebsites, "info-entry-privacy-page-websites-disconnect-all", "info-ok"},
		{subPrivacySessions, "info-entry-privacy-page-sessions-terminate-all", "info-ok"},
		{subPrivacyTTL, "info-entry-privacy-page-ttl-apply-existing", "info-ok"},
		{subPrivacyPasskeys, "info-entry-privacy-page-passkeys-create", "info-ok"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p, _ := privacyTestProps()
			tester := privacySubPageTester(t, tc.id, p)
			tester.Frame()
			if err := tester.Click(tc.label); err != nil {
				t.Fatalf("点击 %s 失败: %v", tc.label, err)
			}
			tester.Frame()
			if _, ok := tester.Find(tc.dialogLabel); !ok {
				t.Fatalf("点击 %s 应弹出弹层（%s）", tc.label, tc.dialogLabel)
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

// 本地密码：点入口行弹出密码层，两次输入不一致应报错且弹层不关闭。
func TestLocalPasscodeDialogMismatch(t *testing.T) {
	p, _ := privacyTestProps()
	tester := privacySubPageTester(t, subPrivacyLocalPass, p)
	tester.Frame()
	if err := tester.Click("privacy-local-enable"); err != nil {
		t.Fatalf("点击启用入口失败: %v", err)
	}
	tester.Frame()
	tester.Click("pwd-input-local-create")
	tester.Type("abc")
	tester.Click("pwd-input-local-check")
	tester.Type("xyz")
	tester.Frame()
	if err := tester.Click("pwd-submit"); err != nil {
		t.Fatalf("点击创建失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("pwd-error"); !ok {
		t.Fatalf("两次密码不一致应显示错误")
	}
}

// 本地密码：弹层两次输入一致 → 关闭弹层并进入管理页（出现修改密码入口）。
func TestLocalPasscodeDialogCreates(t *testing.T) {
	p, _ := privacyTestProps()
	tester := privacySubPageTester(t, subPrivacyLocalPass, p)
	tester.Frame()
	if err := tester.Click("privacy-local-enable"); err != nil {
		t.Fatalf("点击启用入口失败: %v", err)
	}
	tester.Frame()
	tester.Click("pwd-input-local-create")
	tester.Type("abc")
	tester.Click("pwd-input-local-check")
	tester.Type("abc")
	tester.Frame()
	if err := tester.Click("pwd-submit"); err != nil {
		t.Fatalf("点击创建失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("privacy-local-change"); !ok {
		t.Fatalf("创建成功应进入管理页（含修改密码入口）")
	}
	if _, ok := tester.Find("privacy-input-local-check"); ok {
		t.Fatalf("创建成功后弹层应关闭")
	}
}
