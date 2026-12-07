package view

// AuthEvents 是登录 / 凭据域的事件接口（docs/035 v2 A4）。
type AuthEvents interface {
	OnSubmitCredentials(apiID, apiHash string)
	OnCancelCredentials()
	OnRequestCode(phone string)
	OnVerifyCode(code string)
	OnSubmitPassword(password string)
	OnLoginBack()
	OnEditCredentials()
	// OnSaveCredential 就地保存单个凭据字段（field 为 api_id / api_hash），
	// 供设置页的编辑弹层使用（docs/032）。
	OnSaveCredential(field, value string)
	OnLogout()
}

// ChatEvents 是会话 / 消息域的事件接口（docs/035 v2 A4）。
type ChatEvents interface {
	OnSelectChat(id int64)
	OnSelectContact(id int64)
	OnSendText(chatID int64, text string)
	OnLoadEarlier(chatID int64)
	OnLoadNewer(chatID int64)
	OnSearch(query string)
	OnFilter(filter ChatFilter)
	OnOpenChatInfo()
	OnCloseChatInfo()
}

// SettingsEvents 是设置域的事件接口（docs/035 v2 A4）。
type SettingsEvents interface {
	OnThemeChanged(theme ThemeMode)
	OnNotificationsChanged(enabled bool)
	OnSettingsSection(section SettingsSection)
}

// ProxyEvents 是代理 / 导航域的事件接口（docs/035 v2 A4）。
type ProxyEvents interface {
	OnNavigate(screen Screen)
	OnProxyOpen()
	OnProxyEnabled(enabled bool)
	OnProxySelected(id string)
	OnAddProxy()
	OnEditProxy(id string)
	OnDeleteProxy(id string)
	OnProxyClose()
	OnProxyCancelEdit()
	// OnSaveProxy 的 pass 来自视图本地草稿，上层应写入 SQLite 且绝不入日志。
	OnSaveProxy(id, proxyType, addr, port, user, pass string)
	// OnTestProxy 用表单草稿中的代理测试到 Telegram 服务器的连通性（015 AC-52）。
	// pass 同样只来自视图本地草稿，绝不入 State 结果字段与日志。
	OnTestProxy(proxyType, addr, port, user, pass string)
}

// EventHandler 接收视图抛出的用户意图。上层 app 实现此接口，
// 在回调里操作 Telegram / SQLite，然后调用 Renderer.SetState 刷新界面。
// EventHandler 是四个域事件接口的组合，向后兼容：已实现 EventHandler 的类型
// 无需改动，逐个域接口可供上层按需依赖（docs/035 v2 A4）。
type EventHandler interface {
	AuthEvents
	ChatEvents
	SettingsEvents
	ProxyEvents
}
