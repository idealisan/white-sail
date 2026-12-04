// Package components 存放 internal/ui 可复用的叶子组件（docs/019 任务 A，
// §5 第 1 步先搬纯展示的小件：Avatar / StatusTicks / TimeLabel / Bubble）。
//
// 约定（019 §2、§8）：组件是纯渲染函数 func(c *ui.Context, p XxxProps)，
// 不持有、不依赖 *ui.App，主题颜色一律从 c.Theme() 取，组件内不放跨帧
// 可变状态；props 里的回调一律以 OnXxx 命名。Row 等数据类型仍来自
// internal/view，渲染层不复制数据结构。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// AvatarProps 是 Avatar 组件的 props（019 §3.2）：纯色圆 + 首字母。
type AvatarProps struct {
	Initial string   // 首字母（自己的消息固定为「我」）
	Color   ui.Color // 圆形底色
	Size    float32  // 正方形边长（DIP），圆角 = Size/2
}

// StatusTicksProps 是 StatusTicks 组件的 props（019 §3.2）：仅 outgoing 渲染。
type StatusTicksProps struct {
	Outgoing bool               // 仅自己发出的消息显示状态勾（016 修订）
	Status   view.MessageStatus // 发送状态，决定 ✓✓ / ✓ / … / !
	Dark     bool               // 由主题得（调用方传 c.Theme().Dark），决定勾的绿色深浅
}

// TimeLabelProps 是 TimeLabel 组件的 props（019 §3.2）：11 DIP 时间文字。
type TimeLabelProps struct {
	Text string
	// Color 为零值（Transparent）时用主题的 TextMuted；非零时用指定颜色，
	// 例如会话行选中态传 AccentText（chatRow 现有行为）。
	Color ui.Color
}

// BubbleProps 是 Bubble 组件的 props（019 §3.2）：真正的气泡区域
// （气泡 + 尖角一体路径 + 正文；勿与整条消息的列表项 MessageItem 混淆）。
type BubbleProps struct {
	Text     string
	Outgoing bool
	// Status 仅在 Outgoing 时渲染，位于气泡内部右下角（StatusTicks）。
	Status view.MessageStatus
}
