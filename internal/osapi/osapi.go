// Package osapi 把设置页需要调用的操作系统能力收拢成一个可注入的接口。
//
// 目的：让 UI / app 层只依赖语义化的接口（打开系统设置、钥匙串存取、显示系统通知），
// 具体实现按平台提供：
//
//   - darwin.go：用 purego 调用 Objective-C 运行时与 AppKit / Security / UserNotifications
//     框架，无需 cgo，符合仓库「纯 Go 无 cgo」约束；
//   - other.go：返回 ErrUnsupported，上层降级为明确提示；
//   - fake（测试文件）：记录调用，不触碰真实系统。
//
// 真实端到端能力（钥匙串写入、系统通知授权）需要真实 GUI 会话，
// 由用户在 .app 包内手动验证；自动化测试只覆盖接口契约与降级路径。
package osapi

import (
	"errors"
	"fmt"
)

// ErrUnsupported 表示当前平台不支持该操作系统能力。
var ErrUnsupported = errors.New("当前平台不支持该操作")

// Capability 描述某个系统能力是否可用。
type Capability struct {
	Available bool
	Reason    string // 不可用时的原因（用于 UI 提示）
}

// Service 是设置页依赖的操作系统能力集合。
type Service interface {
	// OpenSystemAudioSettings 打开系统声音设置面板。
	OpenSystemAudioSettings() error
	// OpenNotificationsSettings 打开本应用的系统通知设置（让用户授权）。
	OpenNotificationsSettings() error
	// KeychainSet 把 secret 写入钥匙串（服务名 + 账号），用于保存本地密码等敏感值。
	KeychainSet(service, account, secret string) error
	// KeychainGet 读取钥匙串保存的 secret；不存在时返回空字符串。
	KeychainGet(service, account string) (string, error)
	// KeychainDelete 删除钥匙串条目。
	KeychainDelete(service, account string) error
	// Notify 显示一条系统通知（title + body），silent 为真时不响铃。
	Notify(title, body string, silent bool) error
	// RevealPath 在文件管理器中打开并选中目录或文件。
	RevealPath(path string) error
	// Capabilities 汇报当前平台各项能力是否可用。
	Capabilities() map[string]Capability
}

// unsupportedService 是其它平台的降级实现：所有操作返回 ErrUnsupported。
type unsupportedService struct{ goos string }

func (s unsupportedService) reason() string {
	return fmt.Sprintf("%s 暂未接入该操作系统能力", s.goos)
}

func (s unsupportedService) OpenSystemAudioSettings() error   { return ErrUnsupported }
func (s unsupportedService) OpenNotificationsSettings() error { return ErrUnsupported }
func (s unsupportedService) KeychainSet(string, string, string) error {
	return ErrUnsupported
}
func (s unsupportedService) KeychainGet(string, string) (string, error) {
	return "", ErrUnsupported
}
func (s unsupportedService) KeychainDelete(string, string) error { return ErrUnsupported }
func (s unsupportedService) Notify(string, string, bool) error   { return ErrUnsupported }
func (s unsupportedService) RevealPath(string) error             { return ErrUnsupported }

func (s unsupportedService) Capabilities() map[string]Capability {
	return map[string]Capability{
		"audio_settings": {Reason: s.reason()},
		"notifications":  {Reason: s.reason()},
		"keychain":       {Reason: s.reason()},
	}
}
