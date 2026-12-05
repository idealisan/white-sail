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
	// Source 非 nil 时显示本地真实头像（圆形裁剪）；为 nil 时回退首字母。
	Source ui.ImageSource
	// Label 是无障碍名称，如「头像：张三」。
	Label string
}

// StatusTicksProps 是 StatusTicks 组件的 props（019 §3.2）：仅 outgoing 渲染。
type StatusTicksProps struct {
	Outgoing bool               // 仅自己发出的消息显示状态勾（016 修订）
	Status   view.MessageStatus // 发送状态，决定 ✓✓ / ✓ / … / !
	Dark     bool               // 由主题得（调用方传 c.Theme().Dark），决定勾的绿色深浅
	// Inline 为 true 时不绝对定位到父容器右下，随调用方的 Row 排版
	// （时间胶囊与气泡内 Default 型时间用，docs/034 §5.3）。
	Inline bool
	// Color 非透明时覆盖勾的颜色（时间胶囊里的勾为白色）；零值沿用绿/亮绿。
	Color ui.Color
	// Label 是无障碍名称，媒体消息传「状态勾」。
	Label string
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
	// Content 非 nil 时渲染自定义内容替代 Text（018-B 富媒体：媒体块 + caption），
	// 状态勾仍由 Bubble 在右下角渲染；与 Text 同时设置时以 Content 为准。
	// 现有纯文本调用方不传 Content，像素保持不变。
	Content func(c *ui.Context)
	// FixedWidth > 0 时气泡总宽度固定为该值（DIP，含 padding），不再按内容
	// 自动包裹（018-B 富媒体卡片气泡用）；零值保持现有「短消息包裹、长消息
	// 吃满剩余宽度」的行为（见 Bubble 注释）。
	FixedWidth float32
	// Radius 非零时覆盖气泡圆角（文本气泡 10；媒体气泡传 16，docs/034 §5.2）。
	Radius float32
	// Flush 为媒体气泡：左右/上下 padding 归零，媒体满宽贴边，caption 的
	// 内边距由 MediaBlock 自理（docs/034 §5.1）。
	Flush bool
	// HideTicks 为 true 时不画气泡右下角的状态勾（勾画在气泡外的时间后面）。
	HideTicks bool
	// MediaTicks 为媒体气泡且时间画在气泡外（messageTimeBelow 含状态勾）：
	// 气泡内不再画勾，避免与气泡外的时间行重复。
	MediaTicks bool
	// ShrinkToCover 为「带 caption 的封面气泡」：气泡宽度已收缩到封面宽，
	// 内层媒体块与说明文字撑满气泡内容区（2026-12-05）。
	ShrinkToCover bool
}
