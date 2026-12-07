package domain

// 本文件：媒体种类的领域行为。tl 媒体归类与尺寸提取由 telegram 适配器
// （media_kind.go）负责，领域只消费归一后的 MessageKind。

// kindLabel 把媒体种类转成中文方括号摘要。
func kindLabel(k MessageKind) string {
	switch k {
	case KindPhoto:
		return "[图片]"
	case KindVideo:
		return "[视频]"
	case KindVideoNote:
		return "[视频消息]"
	case KindVoice:
		return "[语音]"
	case KindAudio:
		return "[音频]"
	case KindSticker:
		return "[贴纸]"
	case KindGIF:
		return "[动图]"
	case KindFile:
		return "[文件]"
	case KindLink:
		return "[链接]"
	case KindLocation:
		return "[位置]"
	case KindContact:
		return "[联系人]"
	case KindPoll:
		return "[投票]"
	case KindDice:
		return "[骰子]"
	case KindGame:
		return "[游戏]"
	case KindStory:
		return "[故事]"
	case KindOther:
		return "[附件]"
	default:
		return ""
	}
}
