// Package view 定义 GUI 与 TUI 共用的中立视图契约：纯数据 State、
// EventHandler 与 Renderer 接口，不含任何 GUI / TUI 框架依赖（AC-14、AC-15）。
//
// app 层只依赖本包；mygo 实现（internal/ui）与 Bubble Tea 实现（internal/tui）
// 各自实现 Renderer，把用户意图通过 EventHandler 回抛给 app。
//
// 代码已按域拆分为多个文件（docs/035 v2 A6）：
//   - state.go   Renderer 与 State 及相关数据类型
//   - event_handler.go  EventHandler 及四个域事件接口（AuthEvents / ChatEvents /
//     SettingsEvents / ProxyEvents）
//   - callbacks.go Callbacks 函数字段适配器
package view
