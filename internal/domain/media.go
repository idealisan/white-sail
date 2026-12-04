package domain

// MessageKind 是消息内容类型（018-B 富媒体消息，docs/019 §7）。
// 零值 "" 视为纯文本（MessageKindText），兼容已有缓存数据。
type MessageKind string

const (
	MessageKindText      MessageKind = "text"       // 纯文本（Media 为 nil）
	MessageKindPhoto     MessageKind = "photo"      // 图片
	MessageKindAudio     MessageKind = "audio"      // 音频文件
	MessageKindVoice     MessageKind = "voice"      // 语音消息
	MessageKindVideo     MessageKind = "video"      // 视频
	MessageKindVideoNote MessageKind = "video_note" // 圆形视频消息
	MessageKindFile      MessageKind = "file"       // 普通文件
	MessageKindLink      MessageKind = "link"       // 网页链接预览（webpage）
	MessageKindSticker   MessageKind = "sticker"    // 贴纸
	MessageKindGIF       MessageKind = "gif"        // 动图
	MessageKindLocation  MessageKind = "location"   // 位置 / 地点
	MessageKindContact   MessageKind = "contact"    // 联系人名片
	MessageKindPoll      MessageKind = "poll"       // 投票
	MessageKindDice      MessageKind = "dice"       // 骰子 / 表情互动
	MessageKindGame      MessageKind = "game"       // 小游戏
	MessageKindStory     MessageKind = "story"      // 故事
	MessageKindOther     MessageKind = "other"      // 其他媒体
)

// MessageMedia 是富媒体消息的展示元数据（018-B）。
// 只含渲染所需的纯文本/数值，不含任何下载路径、access hash、file reference、凭据；
// 字段与 view.MessageMedia 对齐，由 app 层 convert 负责映射。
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
	ThumbHint   string // 缩略图占位文案，如 "320×240"
}
