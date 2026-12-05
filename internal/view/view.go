// Package view 定义 GUI 与 TUI 共用的中立视图契约：纯数据 State、
// EventHandler 与 Renderer 接口，不含任何 GUI / TUI 框架依赖（AC-14、AC-15）。
//
// app 层只依赖本包；mygo 实现（internal/ui）与 Bubble Tea 实现（internal/tui）
// 各自实现 Renderer，把用户意图通过 EventHandler 回抛给 app。
package view

// Renderer 是视图渲染器的统一契约。
// SetState 可被任意 goroutine 调用，实现方负责把状态切回自己的渲染线程并触发重绘。
type Renderer interface {
	SetState(State)
	Close()
}

// Screen 是顶层界面，覆盖首次引导、登录、主窗口与设置页。
type Screen string

const (
	ScreenCredentials Screen = "credentials" // 首次启动自备凭据引导
	ScreenLogin       Screen = "login"       // 登录流程（手机号 / 验证码 / 2FA）
	ScreenMain        Screen = "main"        // 三栏主窗口
	ScreenSettings    Screen = "settings"    // 设置页，替换右侧消息区
	ScreenContacts    Screen = "contacts"    // 联系人页，替换右侧消息区
)

// LoginStep 是登录流程的子状态，各步都在同一窗口内切换。
type LoginStep string

const (
	LoginPhone     LoginStep = "phone"
	LoginCode      LoginStep = "code"
	LoginTwoFactor LoginStep = "2fa"
)

// CodeDelivery 表示服务端实际下发登录验证码的渠道（009）。
type CodeDelivery string

const (
	CodeDeliveryUnknown    CodeDelivery = "unknown"
	CodeDeliveryApp        CodeDelivery = "app"         // 其他已登录的 Telegram 客户端
	CodeDeliverySMS        CodeDelivery = "sms"         // 短信
	CodeDeliveryCall       CodeDelivery = "call"        // 语音电话
	CodeDeliveryFlashCall  CodeDelivery = "flash_call"  // 自动挂断来电
	CodeDeliveryMissedCall CodeDelivery = "missed_call" // 未接来电
	CodeDeliveryEmail      CodeDelivery = "email"       // 登录邮箱
	CodeDeliveryFragment   CodeDelivery = "fragment"    // Fragment 平台
	CodeDeliveryFirebase   CodeDelivery = "firebase"    // Firebase SMS
	CodeDeliverySMSWord    CodeDelivery = "sms_word"    // 短信单词
	CodeDeliverySMSPhrase  CodeDelivery = "sms_phrase"  // 短信短语
)

// ThemeMode 对应 SQLite 中保存的主题设置。
type ThemeMode string

const (
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
	ThemeSystem ThemeMode = "system" // 跟随系统外观
)

// ConnectionState 是连接状态指示。
type ConnectionState string

const (
	ConnectionConnecting ConnectionState = "connecting"
	ConnectionOnline     ConnectionState = "online"
	ConnectionOffline    ConnectionState = "offline"
)

// ChatFilter 是会话列表的过滤标签。
type ChatFilter int

const (
	FilterAll ChatFilter = iota
	FilterUnread
	FilterGroups
)

// SettingsSection 是设置页第二列菜单的选中项；第三列只显示对应内容。
type SettingsSection string

const (
	SettingsAccount       SettingsSection = "account"
	SettingsAppearance    SettingsSection = "appearance"
	SettingsNotifications SettingsSection = "notifications"
	SettingsCredentials   SettingsSection = "credentials"
	SettingsProxy         SettingsSection = "proxy"
	SettingsAbout         SettingsSection = "about"
	// docs/033 新增分组。
	SettingsPrivacy  SettingsSection = "privacy"
	SettingsChat     SettingsSection = "chat"
	SettingsFolders  SettingsSection = "folders"
	SettingsAdvanced SettingsSection = "advanced"
	SettingsDevices  SettingsSection = "devices"
	SettingsPower    SettingsSection = "power"
)

// MessageStatus 是消息的发送状态，对应 ✓ / ✓✓。
type MessageStatus string

const (
	MessageSending MessageStatus = "sending"
	MessageSent    MessageStatus = "sent"
	MessageRead    MessageStatus = "read"
	MessageFailed  MessageStatus = "failed"
)

// Account 是当前登录账号在设置页与标题栏展示的信息。
type Account struct {
	Phone       string // 已脱敏，如 +86 **** **** 1234；日志与 TUI 默认使用
	PhoneFull   string // 完整手机号，仅供设置页眼睛开关在本机显示
	Username    string
	DisplayName string
	// AvatarColor 是导航栏头像的底色（0xRRGGBB），由 app 层按手机号哈希计算（014）。
	AvatarColor uint32
	// AvatarPath 是本地头像文件路径；为空时回退首字母占位。
	AvatarPath string
}

// ChatRow 是会话列表的一行。
type ChatRow struct {
	ID          int64
	Title       string
	Initial     string // 头像占位字符（首字）
	AvatarColor uint32 // 0xRRGGBB，确定性配色，由 app 层计算
	AvatarPath  string // 本地头像文件；为空时回退首字母占位
	LastMessage string
	TimeLabel   string
	UnreadCount int
	IsGroup     bool
	Muted       bool
	Pinned      bool
	// ReadPosition 是 Telegram 服务端记录的已读消息 ID；打开会话时 UI 停在这里，
	// 0 表示无记录（跟随最新）。
	ReadPosition int64
}

// ContactRow 是联系人页的一行，不包含任何消息内容。
type ContactRow struct {
	ID          int64
	Title       string
	Initial     string
	AvatarColor uint32
	AvatarPath  string
	IsGroup     bool
}

// MessageKind 是消息内容类型（018 任务 B 富媒体，docs/019 §7 契约）。
// 渲染层（GUI components / TUI）按 Kind 分支；KindText 保持原有纯文本气泡。
type MessageKind string

const (
	KindText      MessageKind = "text"       // 纯文本（Media 为 nil）
	KindPhoto     MessageKind = "photo"      // 图片
	KindAudio     MessageKind = "audio"      // 音频文件
	KindVoice     MessageKind = "voice"      // 语音消息
	KindVideo     MessageKind = "video"      // 视频
	KindVideoNote MessageKind = "video_note" // 圆形视频消息
	KindFile      MessageKind = "file"       // 普通文件
	KindLink      MessageKind = "link"       // 网页链接预览（webpage）
	KindSticker   MessageKind = "sticker"    // 贴纸
	KindGIF       MessageKind = "gif"        // 动图
	KindLocation  MessageKind = "location"   // 位置 / 地点
	KindContact   MessageKind = "contact"    // 联系人名片
	KindPoll      MessageKind = "poll"       // 投票
	KindDice      MessageKind = "dice"       // 骰子 / 表情互动
	KindGame      MessageKind = "game"       // 小游戏
	KindStory     MessageKind = "story"      // 故事
	KindOther     MessageKind = "other"      // 其他媒体，用占位文案兜底
)

// MessageMedia 是富媒体消息的展示元数据（018-B）。只含渲染所需的纯文本/数值，
// 不含任何下载路径、access hash、凭据；图片缩略图的实际下载是后续任务，
// 当前 ThumbHint 仅作占位文案（如 "320×240"）。
type MessageMedia struct {
	FileName    string // 文件名（音频/视频/文件）
	MimeType    string
	SizeBytes   int64  // 文件大小（字节）
	DurationSec int    // 音频/视频时长（秒）
	Width       int    // 图片/视频画面宽（px，未知为 0）
	Height      int    // 图片/视频画面高（px，未知为 0）
	URL         string // 链接预览的目标地址
	Title       string // 链接预览标题
	Description string // 链接预览描述（截断由渲染层负责）
	ThumbHint   string // 缩略图占位文案，如 "📷 320×240"
}

// MessageRow 是消息区的一条消息。
type MessageRow struct {
	ID         int64
	ChatID     int64
	SenderID   int64
	SenderName string
	// SenderInitial / SenderColor 是发送者头像占位（昵称首字 + 确定性颜色）。
	SenderInitial string
	SenderColor   uint32
	Text          string // 纯文本；媒体消息的 caption 也放这里
	AvatarPath    string // 本地头像文件（发送者/自己）；为空时回退首字母占位
	TimeLabel     string
	Outgoing      bool
	Status        MessageStatus
	// Kind 是内容类型，零值视为 KindText（兼容旧数据）。
	Kind MessageKind
	// Media 非 nil 时表示富媒体消息；Text 可同时非空（caption）。
	Media *MessageMedia
	// DateLabel 非空时在该消息前插入日期分隔（如「今天」）。
	DateLabel string
	// Date 是消息时间（Unix 秒）。
	Date int64
	// DayKey / DayLabel 是消息所在日期的键与「2026年12月3日」文案，
	// 用于顶部悬浮日期胶囊判断「可视区最新消息是否今天」。
	DayKey   string
	DayLabel string
}

// ProxyRow 是代理列表中的一行：只展示选中状态、类型与 IP:端口摘要（015）。
type ProxyRow struct {
	ID       string
	Type     string // socks5 | http
	Addr     string
	Port     string
	Selected bool
}

// ProxyEdit 是代理编辑表单的草稿。Pass 永不放入 State，由视图本地草稿持有。
type ProxyEdit struct {
	ID    string
	Type  string // socks5 | http
	Addr  string
	Port  string
	User  string
	IsNew bool
}

// ProxyTestStatus 是「测试连接」的状态（015 AC-52）。
type ProxyTestStatus string

const (
	ProxyTestIdle    ProxyTestStatus = ""
	ProxyTestRunning ProxyTestStatus = "testing"
	ProxyTestOK      ProxyTestStatus = "ok"
	ProxyTestFail    ProxyTestStatus = "fail"
)

// ProxyTestResult 是「测试连接」的结果，回填到 State.ProxyTest。
// Reason 只允许是归纳后的档次（timeout/refused/auth/handshake/other），
// 绝不含服务器原始报文、地址原文或凭据。
type ProxyTestResult struct {
	Status    ProxyTestStatus
	LatencyMs int64
	Reason    string
}

// AccountSettingsView 是设置页账号级设置的只读投影，全部来自网络层真实返回。
type AccountSettingsView struct {
	// PrivacyLevels 是各条隐私可见范围（key: privacy_phone 等 → all/contacts/none）。
	PrivacyLevels map[string]string
	// PrivacyBusy 是正在提交的隐私规则 key（用于禁用控件并显示进行中）。
	PrivacyBusy string
	// Sessions 是活跃会话列表（不含任何消息内容）。
	Sessions []SessionRow
	// SessionsBusy 表示正在拉取 / 终止会话。
	SessionsBusy bool
	// CloudPassword 是两步验证的只读状态。
	CloudPassword CloudPasswordView
	// SensitiveContent 是账号敏感内容开关。
	SensitiveContent bool
	// Capabilities 是各系统能力的可用性（audio_settings / notifications / keychain）。
	Capabilities map[string]CapabilityView
}

// SessionRow 是一条活跃会话的可展示信息。
type SessionRow struct {
	Hash     int64
	Current  bool
	Device   string
	Platform string
	AppName  string
	Location string
	IP       string
	Active   string // 最近活跃时间（已格式化，可空）
}

// CloudPasswordView 是两步验证的服务端只读状态。
type CloudPasswordView struct {
	Enabled bool
	Hint    string
}

// CapabilityView 描述一个系统能力是否可用；不可用时 Reason 给出原因。
type CapabilityView struct {
	Available bool
	Reason    string
}

// State 是视图渲染所需的全部应用状态快照。此类型不含任何客户端引用，
// 由 app 层从领域状态与 SQLite 缓存组装后传给 Renderer.SetState。
type State struct {
	Screen     Screen
	Theme      ThemeMode
	Connection ConnectionState
	Busy       bool
	// Error 是原位显示的错误提示（凭据校验失败、登录失败等），可为空。
	Error string

	Account Account

	// 凭据引导页展示的已保存值（api_hash 由 app 层脱敏后再传入）。
	APIID   string
	APIHash string

	// 登录页的静态提示；输入中的手机号 / 验证码 / 密码属于视图本地草稿。
	LoginStep    LoginStep
	CodeSentTo   string       // 已脱敏的手机号
	CodeDelivery CodeDelivery // 009：验证码实际下发渠道
	CodeHint     string       // 009：按渠道生成的提示文案
	CodeTimeout  int          // 009：服务端建议的等待秒数

	// 主窗口。第二列随 Screen 变化，第三列显示会话 / 联系人详情 /
	// 设置项内容；ChatInfoPanel 是覆盖在第三列之上的详情层。
	Chats             []ChatRow
	Contacts          []ContactRow
	Messages          []MessageRow
	SelectedChatID    int64
	SelectedContactID int64
	HasMoreMessages   bool
	HasMoreNewer      bool
	// MessagesLoading 为真时消息区显示加载态（不渲染旧数据），
	// 用于按服务端已读位置打开会话、首屏尚未就绪时避免闪现最新页。
	MessagesLoading bool
	// TodayKey 是当前日期键 "2006-01-02"，UI 用它判断可视区最新消息是否今天。
	TodayKey      string
	ChatInfoPanel bool

	// 设置页
	SettingsSection SettingsSection
	// SettingsSubPage 是当前打开的设置子页面 id；空表示分组主页。
	SettingsSubPage      string
	NotificationsEnabled bool
	Version              string
	// SettingValues 是 docs/033 各设置扩展项的当前值（key → 原始字符串）。
	// 由 app 从 store 投影而来；UI 通过 OnSettingChanged 回写。
	SettingValues map[string]string

	// 账号级设置（真实接入 Telegram 网络层）。
	// PrivacyRules 记录各条隐私可见范围的当前生效值；SessionList 是活跃会话；
	// CloudPassword 是两步验证只读状态；Features 是系统能力可用性。
	AccountSettings AccountSettingsView

	// 代理展示字段。密码绝不进入 State，只在视图本地草稿中存在（AC-22）。
	ProxyEnabled bool
	Proxies      []ProxyRow
	ProxyEditing *ProxyEdit
	ProxyPanel   bool // 是否显示独立代理面板（登录前 / 登录后共用）
	// ProxyTest 是「测试连接」的结果（015 AC-52），nil 表示尚未测试。
	ProxyTest *ProxyTestResult
}

// EventHandler 接收视图抛出的用户意图。上层 app 实现此接口，
// 在回调里操作 Telegram / SQLite，然后调用 Renderer.SetState 刷新界面。
type EventHandler interface {
	OnSubmitCredentials(apiID, apiHash string)
	OnCancelCredentials()
	OnRequestCode(phone string)
	OnVerifyCode(code string)
	OnSubmitPassword(password string)
	OnLoginBack()
	OnSelectChat(id int64)
	OnSelectContact(id int64)
	OnSettingsSection(section SettingsSection)
	// OnOpenSettingsSubPage 打开设置子页面（id 为叶子节点标识）；OnCloseSettingsSubPage 返回分组主页。
	OnOpenSettingsSubPage(id string)
	OnCloseSettingsSubPage()
	OnOpenChatInfo()
	OnCloseChatInfo()
	OnSendText(chatID int64, text string)
	OnLoadEarlier(chatID int64)
	OnLoadNewer(chatID int64)
	OnSearch(query string)
	OnFilter(filter ChatFilter)
	OnThemeChanged(theme ThemeMode)
	OnNotificationsChanged(enabled bool)
	// OnSettingChanged 通用设置回写：把 key/value 持久化到本地 SQLite（docs/034）。
	OnSettingChanged(key, value string)
	OnEditCredentials()
	// OnSaveCredential 就地保存单个凭据字段（field 为 api_id / api_hash），
	// 供设置页的编辑弹层使用（docs/032）。
	OnSaveCredential(field, value string)
	OnLogout()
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

	// ---- 账号级设置（真实接入网络层 / 操作系统层）----
	// OnPrivacyLevelChanged 把某条隐私规则的可见范围写回 Telegram 账号。
	OnPrivacyLevelChanged(key, level string)
	// OnPrivacyRefresh 主动拉取全部隐私规则当前值。
	OnPrivacyRefresh()
	// OnSessionsRefresh 拉取活跃会话列表。
	OnSessionsRefresh()
	// OnTerminateSession 终止指定会话；hash 为 0 表示其它全部会话。
	OnTerminateSession(hash int64)
	// OnSetCloudPassword 设置两步验证密码（newPassword 空表示关闭）。
	OnSetCloudPassword(newPassword, oldPassword, hint string)
	// OnSetSensitiveContent 切换账号敏感内容开关。
	OnSetSensitiveContent(enabled bool)
	// OnRefreshAccountSettings 拉取所有账号级只读状态（会话 / 2FA / 内容开关）。
	OnRefreshAccountSettings()
	// OnSaveLocalPasscode 把本地密码写入系统钥匙串（由 UI 层调用，secret 不入日志）。
	OnSaveLocalPasscode(secret string)
	// OnVerifyLocalPasscode 校验本地密码。
	OnVerifyLocalPasscode(secret string) bool
	// OnDisableLocalPasscode 删除本机保存的本地密码。
	OnDisableLocalPasscode()
	// OnOpenSystemAudioSettings 打开系统声音设置（调用操作系统能力）。
	OnOpenSystemAudioSettings()
	// OnOpenNotificationsSettings 打开本应用系统通知设置。
	OnOpenNotificationsSettings()
	// OnTestNotification 发送一条测试通知，验证系统通知已授权。
	OnTestNotification()
	// OnOpenDownloadPath 在文件管理器中打开下载目录。
	OnOpenDownloadPath(path string)
}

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
	OnOpenSettingsSubPageFn  func(id string)
	OnCloseSettingsSubPageFn func()
	OnOpenChatInfoFn         func()
	OnCloseChatInfoFn        func()
	OnSendTextFn             func(chatID int64, text string)
	OnLoadEarlierFn          func(chatID int64)
	OnLoadNewerFn            func(chatID int64)
	OnSearchFn               func(query string)
	OnFilterFn               func(filter ChatFilter)
	OnThemeChangedFn         func(theme ThemeMode)
	OnNotificationsChangedFn func(enabled bool)
	OnSettingChangedFn       func(key, value string)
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

	OnPrivacyLevelChangedFn       func(key, level string)
	OnPrivacyRefreshFn            func()
	OnSessionsRefreshFn           func()
	OnTerminateSessionFn          func(hash int64)
	OnSetCloudPasswordFn          func(newPassword, oldPassword, hint string)
	OnSetSensitiveContentFn       func(enabled bool)
	OnRefreshAccountSettingsFn    func()
	OnSaveLocalPasscodeFn         func(secret string)
	OnVerifyLocalPasscodeFn       func(secret string) bool
	OnDisableLocalPasscodeFn      func()
	OnOpenSystemAudioSettingsFn   func()
	OnOpenNotificationsSettingsFn func()
	OnTestNotificationFn          func()
	OnOpenDownloadPathFn          func(path string)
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

func (c Callbacks) OnOpenSettingsSubPage(id string) {
	if c.OnOpenSettingsSubPageFn != nil {
		c.OnOpenSettingsSubPageFn(id)
	}
}

func (c Callbacks) OnCloseSettingsSubPage() {
	if c.OnCloseSettingsSubPageFn != nil {
		c.OnCloseSettingsSubPageFn()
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

func (c Callbacks) OnSettingChanged(key, value string) {
	if c.OnSettingChangedFn != nil {
		c.OnSettingChangedFn(key, value)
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

func (c Callbacks) OnPrivacyLevelChanged(key, level string) {
	if c.OnPrivacyLevelChangedFn != nil {
		c.OnPrivacyLevelChangedFn(key, level)
	}
}
func (c Callbacks) OnPrivacyRefresh() {
	if c.OnPrivacyRefreshFn != nil {
		c.OnPrivacyRefreshFn()
	}
}
func (c Callbacks) OnSessionsRefresh() {
	if c.OnSessionsRefreshFn != nil {
		c.OnSessionsRefreshFn()
	}
}
func (c Callbacks) OnTerminateSession(hash int64) {
	if c.OnTerminateSessionFn != nil {
		c.OnTerminateSessionFn(hash)
	}
}
func (c Callbacks) OnSetCloudPassword(newPassword, oldPassword, hint string) {
	if c.OnSetCloudPasswordFn != nil {
		c.OnSetCloudPasswordFn(newPassword, oldPassword, hint)
	}
}
func (c Callbacks) OnSetSensitiveContent(enabled bool) {
	if c.OnSetSensitiveContentFn != nil {
		c.OnSetSensitiveContentFn(enabled)
	}
}
func (c Callbacks) OnRefreshAccountSettings() {
	if c.OnRefreshAccountSettingsFn != nil {
		c.OnRefreshAccountSettingsFn()
	}
}
func (c Callbacks) OnSaveLocalPasscode(secret string) {
	if c.OnSaveLocalPasscodeFn != nil {
		c.OnSaveLocalPasscodeFn(secret)
	}
}
func (c Callbacks) OnVerifyLocalPasscode(secret string) bool {
	if c.OnVerifyLocalPasscodeFn != nil {
		return c.OnVerifyLocalPasscodeFn(secret)
	}
	return false
}
func (c Callbacks) OnDisableLocalPasscode() {
	if c.OnDisableLocalPasscodeFn != nil {
		c.OnDisableLocalPasscodeFn()
	}
}
func (c Callbacks) OnOpenSystemAudioSettings() {
	if c.OnOpenSystemAudioSettingsFn != nil {
		c.OnOpenSystemAudioSettingsFn()
	}
}
func (c Callbacks) OnOpenNotificationsSettings() {
	if c.OnOpenNotificationsSettingsFn != nil {
		c.OnOpenNotificationsSettingsFn()
	}
}
func (c Callbacks) OnTestNotification() {
	if c.OnTestNotificationFn != nil {
		c.OnTestNotificationFn()
	}
}
func (c Callbacks) OnOpenDownloadPath(path string) {
	if c.OnOpenDownloadPathFn != nil {
		c.OnOpenDownloadPathFn(path)
	}
}
