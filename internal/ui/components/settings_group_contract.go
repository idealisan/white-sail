// 设置分组组件契约（docs/034）。
//
// 每个 docs/033 分组由一个独立团队实现，团队只改自己的 settings_group_<name>.go
// 文件，通过 SettingGroupProps 读写设置，不碰 store / state / app 代码。
//
// 通用键值命名规范（团队在自己的文件里定义常量）：
//   - 布尔值存字符串 "true"/"false"，用 strconv.ParseBool 读取
//   - 枚举值存约定字符串（如 "all"/"contacts"/"none"）
//   - key 用小写下划线，前缀分组名，如 notify_desktop_sound、privacy_phone
//   - 含用户隐私的值（如密码）不得写入
package components

import "github.com/idealisan/white-sail/internal/view"

// SettingGroupProps 传给每个分组组件的统一参数。
type SettingGroupProps struct {
	// Get 读取设置值，key 不存在时返回 defaultValue。
	Get func(key, defaultValue string) string
	// Set 写入设置值（持久化到 SQLite 并刷新 UI）。
	Set func(key, value string) func()
	// Values 是当前全部扩展设置的快照（只读，用于一次渲染多处取值）。
	Values map[string]string
	// OpenSubPage 打开叶子子页面（docs/033），由团队组件的入口条目调用。
	OpenSubPage func(id string)
	// Nav 是叶子子页内部的导航状态（iOS 风格 Drill-down）。入口行通过它压栈
	// 打开更深一层的列表 / 输入 / 说明页，外层在帧结束后写回。
	Nav *SettingsNavState

	// 账号级设置（真实接入网络层 / 操作系统层）。
	Account view.AccountSettingsView

	OnPrivacyLevel       func(key, level string)
	OnPrivacyRefresh     func()
	OnSessionsRefresh    func()
	OnTerminateSession   func(hash int64)
	OnSetCloudPassword   func(newPassword, oldPassword, hint string)
	OnSetSensitive       func(enabled bool)
	OnSavePasscode       func(secret string)
	OnVerifyPasscode     func(secret string) bool
	OnDisablePasscode    func()
	OnOpenAudioSettings  func()
	OnOpenNotifySettings func()
	OnTestNotification   func()
	OnOpenDownloadPath   func(path string)
}

// settingGroupProps 把 SettingsContentProps 的转换适配为分组组件契约。
// Set 返回 func() 是为了兼容 mygo 组件在 build 阶段调用后无需额外返回值的习惯；
// 团队可直接调用 Set(key, value) 而忽略返回值。
func settingGroupProps(p SettingsContentProps) SettingGroupProps {
	return settingGroupPropsFrom(p, &p.Nav)
}

// settingGroupPropsWithNav 绑定本次渲染的导航状态：叶子子页里的入口行通过
// Nav 压栈打开下一层页面，由外层在帧结束后写回。
func settingGroupPropsWithNav(p SettingGroupProps, nav *SettingsNavState) SettingGroupProps {
	next := p
	next.Nav = nav
	return next
}

// settingGroupPropsFrom 把 SettingsContentProps 与导航状态组装成分组组件参数。
func settingGroupPropsFrom(p SettingsContentProps, nav *SettingsNavState) SettingGroupProps {
	get := p.GetSetting
	if get == nil {
		get = func(key, def string) string {
			if v, ok := p.SettingValues[key]; ok {
				return v
			}
			return def
		}
	}
	set := p.SetSetting
	if set == nil {
		set = func(string, string) {}
	}
	openSub := p.OpenSubPage
	if openSub == nil {
		openSub = func(string) {}
	}
	return SettingGroupProps{
		Get:         get,
		Set:         func(k, v string) func() { set(k, v); return nil },
		Values:      p.SettingValues,
		OpenSubPage: openSub,
		Nav:         nav,

		Account:              p.Account,
		OnPrivacyLevel:       p.OnPrivacyLevel,
		OnPrivacyRefresh:     p.OnPrivacyRefresh,
		OnSessionsRefresh:    p.OnSessionsRefresh,
		OnTerminateSession:   p.OnTerminateSession,
		OnSetCloudPassword:   p.OnSetCloudPassword,
		OnSetSensitive:       p.OnSetSensitive,
		OnSavePasscode:       p.OnSavePasscode,
		OnVerifyPasscode:     p.OnVerifyPasscode,
		OnDisablePasscode:    p.OnDisablePasscode,
		OnOpenAudioSettings:  p.OnOpenAudioSettings,
		OnOpenNotifySettings: p.OnOpenNotifySettings,
		OnTestNotification:   p.OnTestNotification,
		OnOpenDownloadPath:   p.OnOpenDownloadPath,
	}
}

// groupBool 读取布尔设置，默认 defaultVal。
func groupBool(p SettingGroupProps, key string, defaultVal bool) bool {
	v := p.Get(key, "")
	if v == "" {
		return defaultVal
	}
	return v == "true"
}
