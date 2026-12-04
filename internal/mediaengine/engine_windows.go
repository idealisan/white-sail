//go:build windows

package mediaengine

import (
	"errors"
	"time"
)

// ErrEngineUnavailable 表示媒体引擎不可用（Windows 下 purego 的 dlopen/SyscallN
// 支持不完整，统一返回该错误，上层据此优雅降级）。
var ErrEngineUnavailable = errors.New("媒体引擎不可用")

// Engine 在 Windows 上是不透明占位类型，所有方法都返回 ErrEngineUnavailable。
type Engine struct{}

// Open 在 Windows 上始终返回 ErrEngineUnavailable。
func Open() (*Engine, error) {
	return nil, ErrEngineUnavailable
}

// DecodeAudio 在 Windows 上始终返回 ErrEngineUnavailable。
func (e *Engine) DecodeAudio(string, int) ([]int16, int, error) {
	return nil, 0, ErrEngineUnavailable
}

// VideoThumbnail 在 Windows 上始终返回 ErrEngineUnavailable。
func (e *Engine) VideoThumbnail(string, int) ([]byte, error) {
	return nil, ErrEngineUnavailable
}

// Duration 在 Windows 上始终返回 ErrEngineUnavailable。
func (e *Engine) Duration(string) (time.Duration, error) {
	return 0, ErrEngineUnavailable
}

// Version 在 Windows 上始终返回空字符串。
func (e *Engine) Version() string { return "" }

// Close 在 Windows 上始终返回 nil。
func (e *Engine) Close() error { return nil }
