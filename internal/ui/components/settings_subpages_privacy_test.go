package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 隐私子页面测试：每个 id 渲染对应条目，且敏感输入不写入设置存储。
func privacySubPageTester(t *testing.T, id string, p SettingGroupProps) *navHost {
	t.Helper()
	return newNavHost(t, p, func(c *ui.Context, gp SettingGroupProps) {
		PrivacySubPage(c, id, gp)
	})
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
				"privacy-page-blocked-add", "privacy-blocked-list",
			},
			texts: []string{"添加屏蔽用户", "已屏蔽的用户", "解除屏蔽"},
		},
		{
			id: subPrivacyWebsites,
			labels: []string{
				"privacy-page-websites-disconnect-all", "privacy-websites-list",
			},
			texts: []string{"断开所有连接", "已登录的网站"},
		},
		{
			// 会话列表来自账号真实数据；空列表时只有本机行、刷新行与自动终止枚举。
			id: subPrivacySessions,
			labels: []string{
				"privacy-sessions-current", "privacy-sessions-refresh",
				"privacy-choice-sessions-auto-end",
			},
			texts: []string{"当前会话", "刷新会话列表", "不活跃则自动终止"},
		},
		{
			id: subPrivacyTTL,
			labels: []string{
				"privacy-choice-ttl-delete-time", "privacy-item-ttl-custom",
				"privacy-page-ttl-apply-existing",
			},
			texts: []string{"消息自动删除时间", "自定义时间", "应用到现有聊天"},
		},
		{
			id: subPrivacyPasskeys,
			labels: []string{
				"privacy-page-passkeys-create", "privacy-passkeys-list",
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
					t.Errorf("子页 %s 缺少 Label %q，实际文本: %v", tc.id, label, tester.Texts())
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

// 子页面中的操作入口点击后进入独立说明页（不再是只写标记值的死入口，也不再弹「知道了」）。
func TestPrivacySubPageEntriesWriteSetting(t *testing.T) {
	cases := []struct {
		id, label, dialogLabel string
	}{
		{subPrivacyBlocked, "privacy-page-blocked-add", "nav-text-body"},
		{subPrivacyWebsites, "privacy-page-websites-disconnect-all", "nav-text-body"},
		{subPrivacyTTL, "privacy-page-ttl-apply-existing", "nav-text-body"},
		{subPrivacyPasskeys, "privacy-page-passkeys-create", "nav-text-body"},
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
				t.Fatalf("点击 %s 应进入说明页（%s）", tc.label, tc.dialogLabel)
			}
		})
	}
}

// 会话子页的「不活跃则自动终止」：点开条目进入独立勾选页，点「1 周」写入设置值。
func TestPrivacySubPageChoiceWritesSetting(t *testing.T) {
	p, values := privacyTestProps()
	h := newNavHost(t, p, func(c *ui.Context, gp SettingGroupProps) { PrivacySubPage(c, subPrivacySessions, gp) })
	h.Frame()
	if err := h.Click("privacy-choice-sessions-auto-end"); err != nil {
		t.Fatalf("点开不活跃则自动终止失败: %v", err)
	}
	h.Frame()
	if err := h.Click("nav-choice-item-1w"); err != nil {
		t.Fatalf("选择页里点击 1 周失败: %v", err)
	}
	h.Frame()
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
	p, values := privacyTestProps()
	// 模拟 app 层：钥匙串写入成功后把启用标记写进设置，驱动页面切到管理态。
	p.OnSavePasscode = func(secret string) { values[keyPrivacyPasscode] = "on" }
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

// 会话列表：渲染网络层返回的真实会话，点击其它设备条目弹出确认层（不弹示例说明）。
func TestPrivacySessionsRenderRealList(t *testing.T) {
	p, _ := privacyTestProps()
	p.Account.Sessions = []view.SessionRow{
		{Hash: 7, Current: true, AppName: "白帆", Platform: "macOS", Location: "本地", Active: "2026-01-01 10:00"},
		{Hash: 11, AppName: "白帆", Platform: "iOS", Location: "上海", IP: "10.0.0.2"},
	}
	terminated := int64(-1)
	p.OnTerminateSession = func(hash int64) { terminated = hash }
	tester := privacySubPageTester(t, subPrivacySessions, p)
	tester.Frame()
	for _, label := range []string{"privacy-sessions-current", "privacy-session-item-11", "privacy-sessions-terminate-all"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("会话子页缺少 %q，实际: %v", label, tester.Texts())
		}
	}
	// 终止直接在行内执行，不弹危险确认（对照 Telegram Desktop 会话列表）。
	if err := tester.Click("privacy-session-terminate-11"); err != nil {
		t.Fatalf("点击终止其它设备会话失败: %v", err)
	}
	tester.Frame()
	if terminated != 11 {
		t.Fatalf("OnTerminateSession 收到 %d，期望 11", terminated)
	}
}

// 本地密码：创建成功后由回调写入钥匙串，不再写进设置存储。
func TestLocalPasscodeUsesKeychainCallback(t *testing.T) {
	p, values := privacyTestProps()
	saved := ""
	p.OnSavePasscode = func(secret string) { saved = secret }
	tester := privacySubPageTester(t, subPrivacyLocalPass, p)
	tester.Frame()
	if err := tester.Click("privacy-local-enable"); err != nil {
		t.Fatalf("点击启用入口失败: %v", err)
	}
	tester.Frame()
	tester.Click("pwd-input-local-create")
	tester.Type("abc123")
	tester.Click("pwd-input-local-check")
	tester.Type("abc123")
	tester.Frame()
	if err := tester.Click("pwd-submit"); err != nil {
		t.Fatalf("点击创建失败: %v", err)
	}
	tester.Frame()
	if saved != "abc123" {
		t.Fatalf("应把密码交给钥匙串回调，实际 %q", saved)
	}
	if v := values[keyPrivacyPasscode]; v != "" {
		t.Fatalf("密码不得写入设置存储，实际 %q", v)
	}
}

// 两步验证已启用时修改密码：弹层两栏「当前密码 + 新密码」，提交时两者分别交给回调。
func TestCloudPasswordChangeRequiresOldAndNew(t *testing.T) {
	p, _ := privacyTestProps()
	p.Account.CloudPassword = view.CloudPasswordView{Enabled: true, Hint: "老密码提示"}
	type call struct {
		newPwd, oldPwd string
	}
	var got call
	p.OnSetCloudPassword = func(newPassword, oldPassword, hint string) {
		got = call{newPwd: newPassword, oldPwd: oldPassword}
	}
	tester := privacySubPageTester(t, subPrivacyCloudPass, p)
	tester.Frame()
	if err := tester.Click("privacy-cloud-change"); err != nil {
		t.Fatalf("点击修改密码失败: %v", err)
	}
	tester.Frame()
	tester.Click("pwd-input-cloud-input")
	tester.Type("old-pass")
	tester.Click("pwd-input-cloud-password-new")
	tester.Type("new-pass")
	tester.Frame()
	if err := tester.Click("pwd-submit"); err != nil {
		t.Fatalf("提交修改密码失败: %v", err)
	}
	tester.Frame()
	if got.newPwd != "new-pass" || got.oldPwd != "old-pass" {
		t.Fatalf("回调收到 (new=%q, old=%q)，期望 (new-pass, old-pass)", got.newPwd, got.oldPwd)
	}
}

// 两步验证已启用时关闭：单栏输入当前密码，newPassword 传空表示关闭。
func TestCloudPasswordDisableSendsOldPassword(t *testing.T) {
	p, _ := privacyTestProps()
	p.Account.CloudPassword = view.CloudPasswordView{Enabled: true}
	type call struct {
		newPwd, oldPwd string
	}
	var got call
	p.OnSetCloudPassword = func(newPassword, oldPassword, hint string) {
		got = call{newPwd: newPassword, oldPwd: oldPassword}
	}
	tester := privacySubPageTester(t, subPrivacyCloudPass, p)
	tester.Frame()
	if err := tester.Click("cloud-disable"); err != nil {
		t.Fatalf("点击关闭两步验证失败: %v", err)
	}
	tester.Frame()
	tester.Click("pwd-input-cloud-input")
	tester.Type("old-pass")
	tester.Frame()
	if err := tester.Click("pwd-submit"); err != nil {
		t.Fatalf("提交关闭失败: %v", err)
	}
	tester.Frame()
	if got.newPwd != "" || got.oldPwd != "old-pass" {
		t.Fatalf("关闭回调收到 (new=%q, old=%q)，期望 (空, old-pass)", got.newPwd, got.oldPwd)
	}
}
