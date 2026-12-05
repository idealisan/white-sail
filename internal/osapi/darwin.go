//go:build darwin

package osapi

// darwin 实现：通过 purego 直接调用 Objective-C 运行时与系统框架，不使用 cgo。
//
// 用到的最小能力：
//   - AppKit：用 NSWorkspace 打开「系统设置 > 声音」；用 NSBundle 读取自身 bundle id。
//   - Security：SecItemAdd / SecItemCopyMatching / SecItemDelete 存取钥匙串。
//
// 注意：所有 Objective-C 消息都在当前 goroutine 上同步发送；调用方应放在后台
// goroutine 里执行，避免阻塞 UI 主线程。方法内部不打印任何 secret 内容。

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// 缓存 selector，避免反复 RegisterName 抢 Objective-C 全局锁。
var (
	selOnce sync.Once
	// NSWorkspace / NSBundle
	selSharedWorkspace  objc.SEL
	selOpenURL          objc.SEL
	selURLWithString    objc.SEL
	selMainBundle       objc.SEL
	selBundleIdentifier objc.SEL
	selStringUTF8       objc.SEL
	selUTF8String       objc.SEL

	// NSString 常量
	nsStringClass objc.Class
)

func initSelectors() {
	selSharedWorkspace = objc.RegisterName("sharedWorkspace")
	selOpenURL = objc.RegisterName("openURL:")
	selURLWithString = objc.RegisterName("URLWithString:")
	selMainBundle = objc.RegisterName("mainBundle")
	selBundleIdentifier = objc.RegisterName("bundleIdentifier")
	selStringUTF8 = objc.RegisterName("stringWithUTF8String:")
	selUTF8String = objc.RegisterName("UTF8String")
	nsStringClass = objc.GetClass("NSString")
}

// darwinService 是基于 purego 的 macOS 实现。
type darwinService struct {
	once sync.Once
	err  error
}

func newDarwinService() Service { return &darwinService{} }

// OpenSystemAudioSettings 用 NSWorkspace 打开系统设置的声音 URL。
func (s *darwinService) OpenSystemAudioSettings() error {
	return s.openURL("x-apple.systempreferences:com.apple.Sound-Settings.extension")
}

// OpenNotificationsSettings 打开本应用的系统通知设置；拿不到 bundle id 时退回通知总览。
func (s *darwinService) OpenNotificationsSettings() error {
	id := s.bundleID()
	if id == "" {
		return s.openURL("x-apple.systempreferences:com.apple.Notifications-Settings.extension")
	}
	return s.openURL("x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=" + id)
}

// openURL 用 NSWorkspace 打开一个 URL 字符串。
func (s *darwinService) openURL(raw string) error {
	selOnce.Do(initSelectors)
	if nsStringClass == 0 {
		return ErrUnsupported
	}
	nsStr := objc.ID(nsStringClass).Send(selStringUTF8, raw+"\x00")
	if nsStr == 0 {
		return fmt.Errorf("osapi: 构造 URL 字符串失败")
	}
	// 直接用 NSWorkspace 打开字符串形式的 URL：[[NSWorkspace sharedWorkspace] openURL:[NSURL URLWithString:...]]。
	// 这里的 URL 都是系统设置 scheme，不涉及任何用户内容。
	nsURL := objc.ID(objc.GetClass("NSURL")).Send(selURLWithString, nsStr)
	if nsURL == 0 {
		return fmt.Errorf("osapi: 解析 URL 失败")
	}
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace)
	if ws == 0 {
		return ErrUnsupported
	}
	// openURL: 返回 BOOL；这里不严格要求返回值，打开失败由上层提示。
	ws.Send(selOpenURL, nsURL)
	return nil
}

// RevealPath 用 NSWorkspace 在 Finder 中打开并选中文件或目录。
func (s *darwinService) RevealPath(path string) error {
	if path == "" {
		return fmt.Errorf("osapi: 路径为空")
	}
	selOnce.Do(initSelectors)
	if nsStringClass == 0 {
		return ErrUnsupported
	}
	p := objc.ID(nsStringClass).Send(selStringUTF8, path+"\x00")
	if p == 0 {
		return fmt.Errorf("osapi: 构造路径字符串失败")
	}
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace)
	if ws == 0 {
		return ErrUnsupported
	}
	elems := objc.ID(objc.GetClass("NSArray")).Send(objc.RegisterName("arrayWithObject:"), p)
	ws.Send(objc.RegisterName("activateFileViewerSelectingURLs:"), elems)
	return nil
}

// Notify 在 macOS 上发布一条用户通知（UNUserNotificationCenter）。
// 需要应用已打包并取得通知授权；首次调用会请求授权，用户拒绝时返回错误。
func (s *darwinService) Notify(title, body string, silent bool) error {
	res, err := unUserNotification(s.notifyCenter(), title, body, silent)
	_ = res
	return err
}

// bundleID 读取当前进程的 bundle id；开发态二进制没有 bundle 时返回空。
func (s *darwinService) bundleID() string {
	selOnce.Do(initSelectors)
	if nsStringClass == 0 {
		return ""
	}
	bundle := objc.ID(objc.GetClass("NSBundle")).Send(selMainBundle)
	if bundle == 0 {
		return ""
	}
	id := bundle.Send(selBundleIdentifier)
	if id == 0 {
		return ""
	}
	return objcString(id)
}

// objcString 把 NSString 转成 Go 字符串。
func objcString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	p := str.Send(objc.RegisterName("UTF8String"))
	if p == 0 {
		return ""
	}
	// UTF8String 返回 C 字符指针，用 objc.ID 承载；经 uintptr 转回指针读取内容。
	return cString(unsafeBytePointer(uintptr(p)))
}

// cString 把 C 字符串转换为 Go 字符串。
func cString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	length := 0
	for *(*byte)(unsafe.Add(p, length)) != 0 {
		length++
	}
	if length == 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(p), length))
}

// ---------- 钥匙串（Security 框架）----------

const (
	secClass              = "class"
	secClassGenericPwd    = "genp"
	secAttrService        = "svce"
	secAttrAccount        = "acct"
	secAttrGeneric        = "gena"
	secValueData          = "v_Data"
	secReturnData         = "r_Data"
	secMatchLimit         = "m_Limit"
	secMatchLimitOne      = "m_LimitOne"
	secErrSecSuccess      = 0
	secErrSecItemNotFound = -25300

	securityFramework = "/System/Library/Frameworks/Security.framework/Security"
	coreFoundation    = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
)

// keychain 封装 Security 框架的四个函数，首次使用时加载。
type keychain struct {
	once        sync.Once
	err         error
	secItemAdd  func(attributes, result unsafe.Pointer) int32
	secItemCopy func(query, result unsafe.Pointer) int32
	secItemDel  func(query unsafe.Pointer) int32
	cfRelease   func(cf unsafe.Pointer)

	// CF 字符串构造函数
	cfStringCreate     func(alloc unsafe.Pointer, cStr *byte, encoding uintptr) unsafe.Pointer
	cfDictionaryCreate func(alloc unsafe.Pointer, keys, values *unsafe.Pointer, count int64,
		keyCallbacks, valueCallbacks unsafe.Pointer) unsafe.Pointer

	// CF 常量（不能直接构造，需从框架里取符号）
	cfTypeDictionaryKeyCallBacks   unsafe.Pointer
	cfTypeDictionaryValueCallBacks unsafe.Pointer
}

// cfStringEncodingUTF8 是 kCFStringEncodingUTF8 的数值。
const cfStringEncodingUTF8 = uintptr(0x08000100)

var kcInstance keychain

// load 惰性加载 Security / CoreFoundation 符号。
func (k *keychain) load() error {
	k.once.Do(func() {
		sec, err := purego.Dlopen(securityFramework, purego.RTLD_NOW)
		if err != nil {
			k.err = fmt.Errorf("osapi: 加载 Security 框架失败: %w", err)
			return
		}
		cf, err := purego.Dlopen(coreFoundation, purego.RTLD_NOW)
		if err != nil {
			k.err = fmt.Errorf("osapi: 加载 CoreFoundation 框架失败: %w", err)
			return
		}
		purego.RegisterLibFunc(&k.secItemAdd, sec, "SecItemAdd")
		purego.RegisterLibFunc(&k.secItemCopy, sec, "SecItemCopyMatching")
		purego.RegisterLibFunc(&k.secItemDel, sec, "SecItemDelete")
		purego.RegisterLibFunc(&k.cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&k.cfStringCreate, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&k.cfDictionaryCreate, cf, "CFDictionaryCreate")

		cbKeys, err := purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
		if err != nil {
			k.err = fmt.Errorf("osapi: 取 CF 字典 key 回调失败: %w", err)
			return
		}
		cbVals, err := purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
		if err != nil {
			k.err = fmt.Errorf("osapi: 取 CF 字典 value 回调失败: %w", err)
			return
		}
		// Dlsym 返回的地址就是常量对象地址，用 uintptr 往返避免 vet 误报。
		k.cfTypeDictionaryKeyCallBacks = unsafeObjcPointer(cbKeys)
		k.cfTypeDictionaryValueCallBacks = unsafeObjcPointer(cbVals)
	})
	return k.err
}

// 已加载的 CF 常量键，避免每帧查找。
var (
	cfKeyOnce         sync.Once
	cfKeyClass        unsafe.Pointer
	cfKeyService      unsafe.Pointer
	cfKeyAccount      unsafe.Pointer
	cfKeyValueData    unsafe.Pointer
	cfKeyReturnData   unsafe.Pointer
	cfKeyMatchLimit   unsafe.Pointer
	cfKeyClassGeneric unsafe.Pointer
	cfKeyMatchOne     unsafe.Pointer
)

// loadCFKeys 从 Security / CoreFoundation 取出需要的 CF 字符串常量。
func loadCFKeys() error {
	var firstErr error
	cfKeyOnce.Do(func() {
		sec, err := purego.Dlopen(securityFramework, purego.RTLD_NOW)
		if err != nil {
			firstErr = err
			return
		}
		cf, err := purego.Dlopen(coreFoundation, purego.RTLD_NOW)
		if err != nil {
			firstErr = err
			return
		}
		sym := func(lib uintptr, name string) unsafe.Pointer {
			p, err := purego.Dlsym(lib, name)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return nil
			}
			// 常量对象的地址就是纯数值，用 uintptr 往返避免 vet 误报。
			return *(*unsafe.Pointer)(unsafeObjcPointer(p))
		}
		cfKeyClass = sym(sec, "kSecClass")
		cfKeyService = sym(sec, "kSecAttrService")
		cfKeyAccount = sym(sec, "kSecAttrAccount")
		cfKeyValueData = sym(sec, "kSecValueData")
		cfKeyReturnData = sym(sec, "kSecReturnData")
		cfKeyMatchLimit = sym(sec, "kSecMatchLimit")
		cfKeyClassGeneric = sym(sec, "kSecClassGenericPassword")
		cfKeyMatchOne = sym(sec, "kSecMatchLimitOne")
		_ = cf
	})
	return firstErr
}

// cfString 构造一个 CFString。
func (k *keychain) cfString(s string) (unsafe.Pointer, error) {
	b := append([]byte(s), 0)
	p := k.cfStringCreate(nil, &b[0], cfStringEncodingUTF8)
	if p == nil {
		return nil, fmt.Errorf("osapi: 构造 CFString 失败")
	}
	return p, nil
}

// cfData 构造一个 CFData（承载 secret 字节）。
func (k *keychain) cfData(b []byte) (unsafe.Pointer, error) {
	cf, err := purego.Dlopen(coreFoundation, purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	var create func(alloc, bytes unsafe.Pointer, length uintptr) unsafe.Pointer
	purego.RegisterLibFunc(&create, cf, "CFDataCreate")
	var ptr unsafe.Pointer
	if len(b) > 0 {
		ptr = unsafe.Pointer(&b[0])
	}
	d := create(nil, ptr, uintptr(len(b)))
	if d == nil {
		return nil, fmt.Errorf("osapi: 构造 CFData 失败")
	}
	return d, nil
}

// cfDataBytes 把 CFData 内容复制成 Go 字节。
func (k *keychain) cfDataBytes(data unsafe.Pointer) []byte {
	cf, err := purego.Dlopen(coreFoundation, purego.RTLD_NOW)
	if err != nil {
		return nil
	}
	var length func(d unsafe.Pointer) uintptr
	var getPtr func(d unsafe.Pointer) unsafe.Pointer
	purego.RegisterLibFunc(&length, cf, "CFDataGetLength")
	purego.RegisterLibFunc(&getPtr, cf, "CFDataGetBytePtr")
	n := int(length(data))
	if n <= 0 {
		return nil
	}
	p := getPtr(data)
	out := make([]byte, n)
	copy(out, unsafe.Slice((*byte)(p), n))
	return out
}

// cfDict 用给定的 keys / values 构造不可变 CFDictionary。
func (k *keychain) cfDict(keys, values []unsafe.Pointer) unsafe.Pointer {
	if len(keys) == 0 {
		return nil
	}
	return k.cfDictionaryCreate(nil, &keys[0], &values[0], int64(len(keys)),
		k.cfTypeDictionaryKeyCallBacks, k.cfTypeDictionaryValueCallBacks)
}

// KeychainSet 写入或更新钥匙串条目。先尝试删除旧条目再新增，规避重复项。
// secret 内容绝不进入日志。
func (s *darwinService) KeychainSet(service, account, secret string) error {
	if err := s.ready(); err != nil {
		return err
	}
	// 若已存在则先删除，保证写入的是最新值。
	_ = s.KeychainDelete(service, account)

	if err := loadCFKeys(); err != nil {
		return fmt.Errorf("osapi: 加载钥匙串常量失败")
	}
	svc, err := kcInstance.cfString(service)
	if err != nil {
		return err
	}
	defer kcInstance.cfRelease(svc)
	acct, err := kcInstance.cfString(account)
	if err != nil {
		return err
	}
	defer kcInstance.cfRelease(acct)
	data, err := kcInstance.cfData([]byte(secret))
	if err != nil {
		return err
	}
	defer kcInstance.cfRelease(data)

	keys := []unsafe.Pointer{cfKeyClass, cfKeyService, cfKeyAccount, cfKeyValueData}
	values := []unsafe.Pointer{cfKeyClassGeneric, svc, acct, data}
	attrs := kcInstance.cfDict(keys, values)
	if attrs == nil {
		return fmt.Errorf("osapi: 构造钥匙串属性失败")
	}
	defer kcInstance.cfRelease(attrs)

	if status := kcInstance.secItemAdd(attrs, nil); status != secErrSecSuccess {
		return fmt.Errorf("osapi: 写入钥匙串失败（%d）", status)
	}
	return nil
}

// KeychainGet 读取钥匙串条目；不存在时返回空字符串与 nil。
func (s *darwinService) KeychainGet(service, account string) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	if err := loadCFKeys(); err != nil {
		return "", fmt.Errorf("osapi: 加载钥匙串常量失败")
	}
	svc, err := kcInstance.cfString(service)
	if err != nil {
		return "", err
	}
	defer kcInstance.cfRelease(svc)
	acct, err := kcInstance.cfString(account)
	if err != nil {
		return "", err
	}
	defer kcInstance.cfRelease(acct)

	keys := []unsafe.Pointer{cfKeyClass, cfKeyService, cfKeyAccount, cfKeyReturnData, cfKeyMatchLimit}
	values := []unsafe.Pointer{cfKeyClassGeneric, svc, acct, cfKeyMatchOne, cfKeyMatchOne}
	query := kcInstance.cfDict(keys, values)
	if query == nil {
		return "", fmt.Errorf("osapi: 构造钥匙串查询失败")
	}
	defer kcInstance.cfRelease(query)

	var result unsafe.Pointer
	status := kcInstance.secItemCopy(query, unsafe.Pointer(&result))
	if status == secErrSecItemNotFound {
		return "", nil
	}
	if status != secErrSecSuccess {
		return "", fmt.Errorf("osapi: 读取钥匙串失败（%d）", status)
	}
	defer kcInstance.cfRelease(result)
	return string(kcInstance.cfDataBytes(result)), nil
}

// KeychainDelete 删除钥匙串条目；不存在视为成功。
func (s *darwinService) KeychainDelete(service, account string) error {
	if err := s.ready(); err != nil {
		return err
	}
	if err := loadCFKeys(); err != nil {
		return fmt.Errorf("osapi: 加载钥匙串常量失败")
	}
	svc, err := kcInstance.cfString(service)
	if err != nil {
		return err
	}
	defer kcInstance.cfRelease(svc)
	acct, err := kcInstance.cfString(account)
	if err != nil {
		return err
	}
	defer kcInstance.cfRelease(acct)

	keys := []unsafe.Pointer{cfKeyClass, cfKeyService, cfKeyAccount}
	values := []unsafe.Pointer{cfKeyClassGeneric, svc, acct}
	query := kcInstance.cfDict(keys, values)
	if query == nil {
		return fmt.Errorf("osapi: 构造钥匙串删除查询失败")
	}
	defer kcInstance.cfRelease(query)

	status := kcInstance.secItemDel(query)
	if status == secErrSecSuccess || status == secErrSecItemNotFound {
		return nil
	}
	return fmt.Errorf("osapi: 删除钥匙串失败（%d）", status)
}

// ready 确保 Security 框架已加载。
func (s *darwinService) ready() error {
	s.once.Do(func() { s.err = kcInstance.load() })
	return s.err
}

// Capabilities 汇报 darwin 上可用能力。
func (s *darwinService) Capabilities() map[string]Capability {
	reason := ""
	if err := s.ready(); err != nil {
		reason = err.Error()
	}
	cap := Capability{Available: reason == "", Reason: reason}
	return map[string]Capability{
		"audio_settings": {Available: true},
		"notifications":  {Available: true},
		"keychain":       cap,
	}
}

// 避免 strings 未使用（保留给未来 URL 拼接）。
var _ = strings.TrimSpace
var _ = errors.Is
