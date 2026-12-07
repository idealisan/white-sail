package view

// Callbacks 是 EventHandler 的函数字段适配器：未设置的字段被忽略，
// 上层只需实现自己关心的事件。
type Callbacks struct {
	OnSubmitCredentialsFn    func(apiID, apiHash string)
	OnCancelCredentialsFn    func()
	OnRequestCodeFn          func(phone string)
	OnVerifyCodeFn           func(code string)
	OnSubmitPasswordFn       func(password string)
	OnLoginBackFn            func()
	OnSelectChatFn           func(id int64)
	OnSelectContactFn        func(id int64)
	OnSettingsSectionFn      func(section SettingsSection)
	OnOpenChatInfoFn         func()
	OnCloseChatInfoFn        func()
	OnSendTextFn             func(chatID int64, text string)
	OnLoadEarlierFn          func(chatID int64)
	OnLoadNewerFn            func(chatID int64)
	OnSearchFn               func(query string)
	OnFilterFn               func(filter ChatFilter)
	OnThemeChangedFn         func(theme ThemeMode)
	OnNotificationsChangedFn func(enabled bool)
	OnEditCredentialsFn      func()
	OnSaveCredentialFn       func(field, value string)
	OnLogoutFn               func()
	OnNavigateFn             func(screen Screen)
	OnProxyOpenFn            func()
	OnProxyEnabledFn         func(enabled bool)
	OnProxySelectedFn        func(id string)
	OnAddProxyFn             func()
	OnEditProxyFn            func(id string)
	OnDeleteProxyFn          func(id string)
	OnProxyCloseFn           func()
	OnProxyCancelEditFn      func()
	OnSaveProxyFn            func(id, proxyType, addr, port, user, pass string)
	OnTestProxyFn            func(proxyType, addr, port, user, pass string)
}

func (c Callbacks) OnSubmitCredentials(apiID, apiHash string) {
	if c.OnSubmitCredentialsFn != nil {
		c.OnSubmitCredentialsFn(apiID, apiHash)
	}
}
func (c Callbacks) OnCancelCredentials() {
	if c.OnCancelCredentialsFn != nil {
		c.OnCancelCredentialsFn()
	}
}
func (c Callbacks) OnRequestCode(phone string) {
	if c.OnRequestCodeFn != nil {
		c.OnRequestCodeFn(phone)
	}
}
func (c Callbacks) OnVerifyCode(code string) {
	if c.OnVerifyCodeFn != nil {
		c.OnVerifyCodeFn(code)
	}
}
func (c Callbacks) OnSubmitPassword(password string) {
	if c.OnSubmitPasswordFn != nil {
		c.OnSubmitPasswordFn(password)
	}
}
func (c Callbacks) OnLoginBack() {
	if c.OnLoginBackFn != nil {
		c.OnLoginBackFn()
	}
}
func (c Callbacks) OnSelectChat(id int64) {
	if c.OnSelectChatFn != nil {
		c.OnSelectChatFn(id)
	}
}
func (c Callbacks) OnSelectContact(id int64) {
	if c.OnSelectContactFn != nil {
		c.OnSelectContactFn(id)
	}
}
func (c Callbacks) OnSettingsSection(section SettingsSection) {
	if c.OnSettingsSectionFn != nil {
		c.OnSettingsSectionFn(section)
	}
}
func (c Callbacks) OnOpenChatInfo() {
	if c.OnOpenChatInfoFn != nil {
		c.OnOpenChatInfoFn()
	}
}
func (c Callbacks) OnCloseChatInfo() {
	if c.OnCloseChatInfoFn != nil {
		c.OnCloseChatInfoFn()
	}
}
func (c Callbacks) OnSendText(chatID int64, text string) {
	if c.OnSendTextFn != nil {
		c.OnSendTextFn(chatID, text)
	}
}
func (c Callbacks) OnLoadEarlier(chatID int64) {
	if c.OnLoadEarlierFn != nil {
		c.OnLoadEarlierFn(chatID)
	}
}
func (c Callbacks) OnLoadNewer(chatID int64) {
	if c.OnLoadNewerFn != nil {
		c.OnLoadNewerFn(chatID)
	}
}
func (c Callbacks) OnSearch(query string) {
	if c.OnSearchFn != nil {
		c.OnSearchFn(query)
	}
}
func (c Callbacks) OnFilter(filter ChatFilter) {
	if c.OnFilterFn != nil {
		c.OnFilterFn(filter)
	}
}
func (c Callbacks) OnThemeChanged(theme ThemeMode) {
	if c.OnThemeChangedFn != nil {
		c.OnThemeChangedFn(theme)
	}
}
func (c Callbacks) OnNotificationsChanged(enabled bool) {
	if c.OnNotificationsChangedFn != nil {
		c.OnNotificationsChangedFn(enabled)
	}
}
func (c Callbacks) OnEditCredentials() {
	if c.OnEditCredentialsFn != nil {
		c.OnEditCredentialsFn()
	}
}

func (c Callbacks) OnSaveCredential(field, value string) {
	if c.OnSaveCredentialFn != nil {
		c.OnSaveCredentialFn(field, value)
	}
}
func (c Callbacks) OnLogout() {
	if c.OnLogoutFn != nil {
		c.OnLogoutFn()
	}
}
func (c Callbacks) OnNavigate(screen Screen) {
	if c.OnNavigateFn != nil {
		c.OnNavigateFn(screen)
	}
}
func (c Callbacks) OnProxyOpen() {
	if c.OnProxyOpenFn != nil {
		c.OnProxyOpenFn()
	}
}
func (c Callbacks) OnProxyEnabled(enabled bool) {
	if c.OnProxyEnabledFn != nil {
		c.OnProxyEnabledFn(enabled)
	}
}
func (c Callbacks) OnProxySelected(id string) {
	if c.OnProxySelectedFn != nil {
		c.OnProxySelectedFn(id)
	}
}
func (c Callbacks) OnAddProxy() {
	if c.OnAddProxyFn != nil {
		c.OnAddProxyFn()
	}
}
func (c Callbacks) OnEditProxy(id string) {
	if c.OnEditProxyFn != nil {
		c.OnEditProxyFn(id)
	}
}
func (c Callbacks) OnDeleteProxy(id string) {
	if c.OnDeleteProxyFn != nil {
		c.OnDeleteProxyFn(id)
	}
}
func (c Callbacks) OnProxyClose() {
	if c.OnProxyCloseFn != nil {
		c.OnProxyCloseFn()
	}
}
func (c Callbacks) OnProxyCancelEdit() {
	if c.OnProxyCancelEditFn != nil {
		c.OnProxyCancelEditFn()
	}
}
func (c Callbacks) OnSaveProxy(id, proxyType, addr, port, user, pass string) {
	if c.OnSaveProxyFn != nil {
		c.OnSaveProxyFn(id, proxyType, addr, port, user, pass)
	}
}
func (c Callbacks) OnTestProxy(proxyType, addr, port, user, pass string) {
	if c.OnTestProxyFn != nil {
		c.OnTestProxyFn(proxyType, addr, port, user, pass)
	}
}
