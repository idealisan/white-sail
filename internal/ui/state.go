// Package ui 用 mygo 原生 ui 包渲染 White Sail 的界面。
//
// 视图契约（State / 枚举 / EventHandler / Callbacks）定义在中立的
// internal/view 包中，本文件用类型别名原样导出，保持旧调用方不变；
// 这样 view 包零框架依赖，GUI（本包）与 TUI 可以共用同一套契约。
package ui

import "github.com/idealisan/white-sail/internal/view"

// 类型别名：ui.* 与 view.* 完全等价。
type (
	Screen          = view.Screen
	LoginStep       = view.LoginStep
	ThemeMode       = view.ThemeMode
	ConnectionState = view.ConnectionState
	ChatFilter      = view.ChatFilter
	SettingsSection = view.SettingsSection
	MessageStatus   = view.MessageStatus
	Account         = view.Account
	ChatRow         = view.ChatRow
	ContactRow      = view.ContactRow
	MessageRow      = view.MessageRow
	CodeDelivery    = view.CodeDelivery
	ProxyRow        = view.ProxyRow
	ProxyEdit       = view.ProxyEdit
	ProxyTestStatus = view.ProxyTestStatus
	ProxyTestResult = view.ProxyTestResult
	State           = view.State
	EventHandler    = view.EventHandler
	Callbacks       = view.Callbacks
)

const (
	ScreenCredentials = view.ScreenCredentials
	ScreenLogin       = view.ScreenLogin
	ScreenMain        = view.ScreenMain
	ScreenSettings    = view.ScreenSettings
	ScreenContacts    = view.ScreenContacts

	LoginPhone     = view.LoginPhone
	LoginCode      = view.LoginCode
	LoginTwoFactor = view.LoginTwoFactor

	ThemeLight  = view.ThemeLight
	ThemeDark   = view.ThemeDark
	ThemeSystem = view.ThemeSystem

	ConnectionConnecting = view.ConnectionConnecting
	ConnectionOnline     = view.ConnectionOnline
	ConnectionOffline    = view.ConnectionOffline

	FilterAll    = view.FilterAll
	FilterUnread = view.FilterUnread
	FilterGroups = view.FilterGroups

	SettingsAccount       = view.SettingsAccount
	SettingsAppearance    = view.SettingsAppearance
	SettingsNotifications = view.SettingsNotifications
	SettingsCredentials   = view.SettingsCredentials
	SettingsProxy         = view.SettingsProxy
	SettingsAbout         = view.SettingsAbout
	SettingsPrivacy       = view.SettingsPrivacy
	SettingsChat          = view.SettingsChat
	SettingsFolders       = view.SettingsFolders
	SettingsAdvanced      = view.SettingsAdvanced
	SettingsDevices       = view.SettingsDevices
	SettingsPower         = view.SettingsPower

	MessageSending = view.MessageSending
	MessageSent    = view.MessageSent
	MessageRead    = view.MessageRead
	MessageFailed  = view.MessageFailed

	CodeDeliveryUnknown    = view.CodeDeliveryUnknown
	CodeDeliveryApp        = view.CodeDeliveryApp
	CodeDeliverySMS        = view.CodeDeliverySMS
	CodeDeliveryCall       = view.CodeDeliveryCall
	CodeDeliveryFlashCall  = view.CodeDeliveryFlashCall
	CodeDeliveryMissedCall = view.CodeDeliveryMissedCall
	CodeDeliveryEmail      = view.CodeDeliveryEmail
	CodeDeliveryFragment   = view.CodeDeliveryFragment
	CodeDeliveryFirebase   = view.CodeDeliveryFirebase
	CodeDeliverySMSWord    = view.CodeDeliverySMSWord
	CodeDeliverySMSPhrase  = view.CodeDeliverySMSPhrase

	ProxyTestIdle    = view.ProxyTestIdle
	ProxyTestRunning = view.ProxyTestRunning
	ProxyTestOK      = view.ProxyTestOK
	ProxyTestFail    = view.ProxyTestFail
)
