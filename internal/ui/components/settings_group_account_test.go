package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// newAccountProps 造一份可控的 SettingGroupProps：内存 map + Set 记录。
func newAccountProps(values map[string]string) (SettingGroupProps, *map[string]string) {
	if values == nil {
		values = make(map[string]string)
	}
	set := make(map[string]string)
	return SettingGroupProps{
		Get: func(key, def string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return def
		},
		Set: func(key, value string) func() {
			set[key] = value
			return nil
		},
		Values: values,
	}, &set
}

// 账号分组应渲染全部资料编辑条目与本机偏好条目。
func TestAccountGroupSectionRendersItems(t *testing.T) {
	p, _ := newAccountProps(nil)
	tester := newTester(func(c *ui.Context) {
		AccountGroupSection(c, p)
	}, 600, 700)
	tester.Frame()
	for _, label := range []string{
		"account-detail-name", "account-detail-username", "account-detail-phone",
		"account-detail-bio", "account-item-show-phone", "account-switch-show-phone",
	} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少条目 %q，实际文本: %v", label, tester.Texts())
		}
	}
	// 占位资料应可见。
	for _, text := range []string{"姓名", "用户名", "电话号码", "简介", accountPlaceholderName} {
		if !tester.HasText(text) {
			t.Fatalf("缺少文案 %q，实际文本: %v", text, tester.Texts())
		}
	}
}

// 默认隐藏手机号：未开启显示偏好时只显示尾四位。
func TestAccountGroupSectionMasksPhoneByDefault(t *testing.T) {
	p, _ := newAccountProps(map[string]string{
		accountKeyDisplayPhone: "+8613800001234",
	})
	tester := newTester(func(c *ui.Context) {
		AccountGroupSection(c, p)
	}, 600, 700)
	tester.Frame()
	if tester.HasText("+8613800001234") {
		t.Fatalf("默认不应显示完整手机号，实际文本: %v", tester.Texts())
	}
	if _, ok := tester.Find("account-value-phone"); !ok {
		t.Fatalf("缺少手机号值标签，实际文本: %v", tester.Texts())
	}
}

// 开启显示偏好后手机号完整展示；关闭偏好走 p.Set 持久化。
func TestAccountGroupSectionShowPhoneSet(t *testing.T) {
	values := map[string]string{accountKeyDisplayPhone: "+8613800001234"}
	p, set := newAccountProps(values)
	values[accountKeyShowPhone] = "true"
	tester := newTester(func(c *ui.Context) {
		AccountGroupSection(c, p)
	}, 600, 700)
	tester.Frame()
	if !tester.HasText("+8613800001234") {
		t.Fatalf("开启显示后应显示完整手机号，实际文本: %v", tester.Texts())
	}

	// 关闭开关：从 true 切到 false。
	if err := tester.Click("account-switch-show-phone"); err != nil {
		t.Fatalf("点击手机号显示开关失败: %v", err)
	}
	if got := (*set)[accountKeyShowPhone]; got != "false" {
		t.Fatalf("p.Set(%s) = %q，期望 false", accountKeyShowPhone, got)
	}
}

// 编辑姓名并保存：只上抛字段名，不把真实值写入设置 Extras。
func TestAccountGroupSectionEditNameSet(t *testing.T) {
	p, set := newAccountProps(nil)
	tester := newTester(func(c *ui.Context) {
		AccountGroupSection(c, p)
	}, 600, 700)
	tester.Frame()
	if err := tester.Click("account-detail-name"); err != nil {
		t.Fatalf("点击姓名详情行失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("editor-save-姓名"); !ok {
		t.Fatalf("编辑层缺少保存按钮，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("editor-save-姓名"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if got := (*set)[accountKeyEditField]; got != "name" {
		t.Fatalf("p.Set(%s) = %q，期望 name", accountKeyEditField, got)
	}
	// 隐私值不得写入任何设置 key。
	for k := range *set {
		if k == accountKeyDisplayName || k == "name" {
			t.Fatalf("真实姓名不应写入设置: key=%s", k)
		}
	}
}

// 关于分组应渲染三条只读信息，且由 p.Get 提供的值优先。
func TestAboutGroupSectionRendersInfo(t *testing.T) {
	p, set := newAccountProps(map[string]string{
		aboutKeyVersion: "v9.9.9",
	})
	tester := newTester(func(c *ui.Context) {
		AboutGroupSection(c, p)
	}, 600, 400)
	tester.Frame()
	for _, label := range []string{"about-row-version", "about-row-storage", "about-row-ui"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("缺少关于条目 %q，实际文本: %v", label, tester.Texts())
		}
	}
	if !tester.HasText("v9.9.9") {
		t.Fatalf("应显示注入的版本号，实际文本: %v", tester.Texts())
	}
	if len(*set) != 0 {
		t.Fatalf("关于分组不应写设置，实际写入: %v", *set)
	}
}
