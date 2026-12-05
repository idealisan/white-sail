//go:build !darwin

package osapi

import "runtime"

// Default 在非 darwin 平台返回降级实现：所有能力返回 ErrUnsupported，UI 据此提示。
func Default() Service { return unsupportedService{goos: runtime.GOOS} }
