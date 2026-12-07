package view

import "testing"

// TestCallbacksAdapter 验证 Callbacks 适配器：每个方法都转发到对应的 Fn，
// 未设置的 Fn 调用是安全空操作（AC: 上层只需实现关心的事件）。
func TestCallbacksAdapter(t *testing.T) {
	var got []string
	cb := Callbacks{
		OnSubmitCredentialsFn:    func(apiID, apiHash string) { got = append(got, "creds:"+apiID+","+apiHash) },
		OnCancelCredentialsFn:    func() { got = append(got, "cancelCreds") },
		OnRequestCodeFn:          func(phone string) { got = append(got, "code:"+phone) },
		OnVerifyCodeFn:           func(code string) { got = append(got, "verify:"+code) },
		OnSubmitPasswordFn:       func(password string) { got = append(got, "pw") },
		OnLoginBackFn:            func() { got = append(got, "back") },
		OnSelectChatFn:           func(id int64) { got = append(got, "chat") },
		OnSelectContactFn:        func(id int64) { got = append(got, "contact") },
		OnSettingsSectionFn:      func(section SettingsSection) { got = append(got, "section") },
		OnOpenChatInfoFn:         func() { got = append(got, "openInfo") },
		OnCloseChatInfoFn:        func() { got = append(got, "closeInfo") },
		OnSendTextFn:             func(chatID int64, text string) { got = append(got, "send") },
		OnLoadEarlierFn:          func(chatID int64) { got = append(got, "earlier") },
		OnLoadNewerFn:            func(chatID int64) { got = append(got, "newer") },
		OnSearchFn:               func(query string) { got = append(got, "search:"+query) },
		OnFilterFn:               func(filter ChatFilter) { got = append(got, "filter") },
		OnThemeChangedFn:         func(theme ThemeMode) { got = append(got, "theme") },
		OnNotificationsChangedFn: func(enabled bool) { got = append(got, "notif") },
		OnEditCredentialsFn:      func() { got = append(got, "editCreds") },
		OnSaveCredentialFn:       func(field, value string) { got = append(got, "saveCred:"+field) },
		OnLogoutFn:               func() { got = append(got, "logout") },
		OnNavigateFn:             func(screen Screen) { got = append(got, "nav") },
		OnProxyOpenFn:            func() { got = append(got, "proxyOpen") },
		OnProxyEnabledFn:         func(enabled bool) { got = append(got, "proxyEnabled") },
		OnProxySelectedFn:        func(id string) { got = append(got, "proxySel:"+id) },
		OnAddProxyFn:             func() { got = append(got, "proxyAdd") },
		OnEditProxyFn:            func(id string) { got = append(got, "proxyEdit:"+id) },
		OnDeleteProxyFn:          func(id string) { got = append(got, "proxyDel:"+id) },
		OnProxyCloseFn:           func() { got = append(got, "proxyClose") },
		OnProxyCancelEditFn:      func() { got = append(got, "proxyCancel") },
		OnSaveProxyFn:            func(id, proxyType, addr, port, user, pass string) { got = append(got, "proxySave:"+id) },
		OnTestProxyFn:            func(proxyType, addr, port, user, pass string) { got = append(got, "proxyTest") },
	}

	var h EventHandler = cb
	h.OnSubmitCredentials("1", "h")
	h.OnCancelCredentials()
	h.OnRequestCode("+861")
	h.OnVerifyCode("12345")
	h.OnSubmitPassword("secret")
	h.OnLoginBack()
	h.OnSelectChat(1)
	h.OnSelectContact(2)
	h.OnSettingsSection(SettingsAccount)
	h.OnOpenChatInfo()
	h.OnCloseChatInfo()
	h.OnSendText(1, "hi")
	h.OnLoadEarlier(1)
	h.OnLoadNewer(1)
	h.OnSearch("q")
	h.OnFilter(FilterAll)
	h.OnThemeChanged(ThemeDark)
	h.OnNotificationsChanged(true)
	h.OnEditCredentials()
	h.OnSaveCredential("api_hash", "x")
	h.OnLogout()
	h.OnNavigate(ScreenSettings)
	h.OnProxyOpen()
	h.OnProxyEnabled(true)
	h.OnProxySelected("p1")
	h.OnAddProxy()
	h.OnEditProxy("p1")
	h.OnDeleteProxy("p1")
	h.OnProxyClose()
	h.OnProxyCancelEdit()
	h.OnSaveProxy("p1", "socks5", "127.0.0.1", "1080", "u", "p")
	h.OnTestProxy("socks5", "127.0.0.1", "1080", "u", "p")

	if len(got) != 32 {
		t.Fatalf("应转发 32 个事件，实得 %d: %v", len(got), got)
	}
}

// TestCallbacksNilSafe 空 Callbacks 调用任何方法都不应 panic。
func TestCallbacksNilSafe(t *testing.T) {
	var cb Callbacks
	var h EventHandler = cb
	h.OnSubmitCredentials("1", "h")
	h.OnCancelCredentials()
	h.OnRequestCode("p")
	h.OnVerifyCode("c")
	h.OnSubmitPassword("p")
	h.OnLoginBack()
	h.OnSelectChat(1)
	h.OnSelectContact(1)
	h.OnSettingsSection(SettingsAccount)
	h.OnOpenChatInfo()
	h.OnCloseChatInfo()
	h.OnSendText(1, "t")
	h.OnLoadEarlier(1)
	h.OnLoadNewer(1)
	h.OnSearch("q")
	h.OnFilter(FilterAll)
	h.OnThemeChanged(ThemeLight)
	h.OnNotificationsChanged(false)
	h.OnEditCredentials()
	h.OnSaveCredential("f", "v")
	h.OnLogout()
	h.OnNavigate(ScreenMain)
	h.OnProxyOpen()
	h.OnProxyEnabled(false)
	h.OnProxySelected("")
	h.OnAddProxy()
	h.OnEditProxy("")
	h.OnDeleteProxy("")
	h.OnProxyClose()
	h.OnProxyCancelEdit()
	h.OnSaveProxy("", "", "", "", "", "")
	h.OnTestProxy("", "", "", "", "")
}
