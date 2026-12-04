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
}

// TimeLabelProps 是 TimeLabel 组件的 props（019 §3.2）：11 DIP 时间文字。
type TimeLabelProps struct {
	Text string
	// Color 为零值（Transparent）时用主题的 TextMuted；非零时用指定颜色，
	// 例如会话行选中态传 AccentText（chatRow 现有行为）。
	Color ui.Color
}

// MediaExtras 是上层按消息注入的媒体附加信息：在 view.MessageMedia 同步
// ThumbPath/FilePath/Waveform 之前，作为 app → 组件层的桥接（028 §5/§6）。
// 集成时 app 可从 cache / mediadownload / mediaengine 结果填充这些字段。
type MediaExtras struct {
	ThumbPath  string
	FilePath   string
	Waveform   []byte
	OnPlay     func()
	OnDownload func()
}

// MediaProps 是富媒体内容块（气泡内媒体部分 + caption）的输入（028 §5/§6）。
// ThumbPath / FilePath / Waveform 在 view.MessageMedia 同步新字段前由上层 app
// 经 props 注入；同步后上层可改从 msg.Media 读取，组件接口保持不变。
type MediaProps struct {
	Kind  view.MessageKind
	Media *view.MessageMedia // 为 nil 时按空元数据兜底渲染
	// Caption 是媒体消息的说明文字（MessageRow.Text），渲染在媒体块下方，
	// 走现有文本样式（13 DIP、可选中）；空则不渲染。
	Caption string
	// CaptionColor 是说明文字颜色；零值（A=0）时回退主题正文色。
	// 自己消息的气泡用主题强调色底，需传 AccentText 保证可读。
	CaptionColor ui.Color

	// ThumbPath 是已下载的缩略图本地路径（图片/视频封面）；空则回退占位卡片。
	// 组件仅读取该路径并解码；不访问网络、不接触 Telegram 类型。
	ThumbPath string
	// FilePath 是已下载的原文件本地路径，仅作交互回调的上下文，当前渲染不读其内容。
	FilePath string
	// Waveform 是语音波形采样（0~255，来自 DocumentAttributeAudio.Waveform）；
	// 非空时画波形柱，空时画一条渐变条。
	Waveform []byte

	// ThumbSource 是上层已解码好的缩略图；非 nil 时优先于 ThumbPath 文件解码，
	// 便于上层缓存（避免每帧读盘）。
	ThumbSource ui.ImageSource
	// MediaSource 是上层注入的本地图片加载器；非 nil 时优先于组件内直接解码。
	// 未注入时组件按 ThumbPath 自行 os.ReadFile + ui.DecodeImage（无跨帧状态）。
	MediaSource func(path string) ui.ImageSource

	// OnPlay / OnDownload 为播放、下载回调；nil 时不画交互按钮（保留只读展示）。
	// 由上层 app 接线（集成时把 mediaengine / mediadownload 结果接到这里）。
	OnPlay     func()
	OnDownload func()
}

// BubbleProps 是 Bubble 组件的 props（019 §3.2）：真正的气泡区域
// （气泡 + 尖角一体路径 + 正文；勿与整条消息的列表项 MessageItem 混淆）。
type BubbleProps struct {
	Text     string
	Outgoing bool
	// Label 是气泡的无障碍名称（不显示），供测试用 Find 精确定位气泡矩形。
	Label string
	// Status 仅在 Outgoing 时渲染，位于气泡内部右下角（StatusTicks）。
	Status view.MessageStatus
	// Content 非 nil 时渲染自定义内容替代 Text（018-B 富媒体：媒体块 + caption），
	// 状态勾仍由 Bubble 在右下角渲染；与 Text 同时设置时以 Content 为准。
	// 现有纯文本调用方不传 Content，像素保持不变。
	Content func(c *ui.Context)
	// FixedWidth > 0 时气泡总宽度固定为该值（DIP，含 padding）；零值走自动宽度。
	FixedWidth float32
	// Expand 为真时气泡 Grow(1) 吃满消息行允许的剩余宽度（媒体气泡用：
	// 在窗口允许范围内尽可能大，内部媒体块再 Fill 撑满气泡）。
	Expand bool
}
