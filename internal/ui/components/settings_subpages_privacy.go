package components

import "github.com/egoist/mygo/ui"

// PrivacySubPage 隐私子页面（②-a 屏蔽用户、②-b 网站、②-c 会话、②-d TTL、
// ②-e Passkeys、②-f 云密码、②-g 本地密码）。
func PrivacySubPage(c *ui.Context, id string, p SettingGroupProps) {
	settingsCard(c, func() { HintSetting(c, "隐私子页 "+id+"（实现中）") })
}
