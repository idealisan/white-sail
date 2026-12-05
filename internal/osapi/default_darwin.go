//go:build darwin

package osapi

// Default 返回 darwin 平台的 purego 实现。GUI 入口用它注入 app；测试注入 fake。
func Default() Service { return newDarwinService() }
