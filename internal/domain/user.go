package domain

import (
	"strings"
	"time"

	"github.com/gotd/td/tg"
)

// DisplayName 返回「名 姓」；都为空时回退 @username；再为空返回空串。
func DisplayName(u *tg.User) string {
	if u == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name != "" {
		return name
	}
	if h := Handle(u); h != "" {
		return h
	}
	return ""
}

// Initial 返回显示名的首个字符；为空时回退手机号末位，再为空返回空串。
func Initial(u *tg.User) string {
	if u == nil {
		return ""
	}
	if name := DisplayName(u); name != "" {
		for _, r := range name {
			return string(r)
		}
	}
	if phone, ok := u.GetPhone(); ok {
		s := strings.TrimSpace(phone)
		for i := len(s) - 1; i >= 0; i-- {
			if s[i] >= '0' && s[i] <= '9' {
				return string(s[i])
			}
		}
	}
	return ""
}

// Handle 返回 "@username"；无用户名返回空串。
func Handle(u *tg.User) string {
	if u == nil {
		return ""
	}
	if username, ok := u.GetUsername(); ok && username != "" {
		return "@" + username
	}
	return ""
}

// IsSelf 判断用户是否当前登录账号（tg.User.Self 标记）。
func IsSelf(u *tg.User) bool {
	return u != nil && u.GetSelf()
}

// MaskedPhone 返回脱敏手机号 "+86 **** 1234"；无号码返回空串。
func MaskedPhone(u *tg.User) string {
	if u == nil {
		return ""
	}
	phone, ok := u.GetPhone()
	if !ok {
		return ""
	}
	s := strings.TrimSpace(phone)
	if len(s) < 8 {
		return "***"
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	suffix := digits
	if len(digits) > 4 {
		suffix = digits[len(digits)-4:]
	}
	return s[:3] + " **** " + suffix
}

// AvatarColor 按用户 ID 生成确定性浅色，返回 0xRRGGBB。
func UserAvatarColor(u *tg.User) uint32 {
	if u == nil {
		return AvatarColor("", 0)
	}
	return AvatarColor(DisplayName(u), u.ID)
}

// IsOnline 判断用户当前是否在线（粗略：status 带 expires 且未过期）。
func IsOnline(u *tg.User, now time.Time) bool {
	if u == nil {
		return false
	}
	status, ok := u.GetStatus()
	if !ok {
		return false
	}
	if online, ok := status.(*tg.UserStatusOnline); ok {
		return int64(online.Expires) > now.Unix()
	}
	return false
}
