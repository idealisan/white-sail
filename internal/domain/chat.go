package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

// Title 取会话标题；基础群与频道统一处理。
func Title(chat tg.ChatClass) string {
	if chat == nil {
		return ""
	}
	if ne, ok := chat.AsNotEmpty(); ok {
		return strings.TrimSpace(ne.GetTitle())
	}
	return ""
}

// ChatID 取会话 ID。
func ChatIDOf(chat tg.ChatClass) int64 {
	if chat == nil {
		return 0
	}
	return chat.GetID()
}

// IsChannel 判断是否广播频道（Broadcast 且非 Megagroup）。
func IsChannel(chat tg.ChatClass) bool {
	ch, ok := chat.(*tg.Channel)
	return ok && ch.Broadcast && !ch.Megagroup
}

// IsGroup 判断是否群（基础群 tg.Chat 或超级群 tg.Channel.Megagroup）。
func IsGroup(chat tg.ChatClass) bool {
	switch c := chat.(type) {
	case *tg.Chat:
		return true
	case *tg.Channel:
		return c.Megagroup
	}
	return false
}

// IsPrivateChat 根据 InputPeer 判断是否私聊。
func IsPrivateChat(p tg.InputPeerClass) bool {
	_, ok := p.(*tg.InputPeerUser)
	return ok
}

// CanPost 判断当前用户能否在会话发消息。
// 频道仅管理员可发言（简化：广播频道不可发），群与私聊可发。
func CanPost(chat tg.ChatClass) bool {
	if chat == nil {
		return false
	}
	if ch, ok := chat.(*tg.Channel); ok && ch.Broadcast && !ch.Megagroup {
		return false
	}
	return true
}

// ChatTitle 生成会话兜底标题：优先传入标题，为空时用 ID 生成。
func ChatTitle(title string, id int64) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	return fmt.Sprintf("会话 %d", id)
}

// Muted 判断会话是否静音（mute_until 未过期）。
func Muted(muteUntil int, now time.Time) bool {
	return int64(muteUntil) > now.Unix()
}
