package domain

// 本文件：充血用户实体的展示行为（docs/035 v2 D1）。
// 由 telegram 适配器在边界把 tg.User 转为 User，gotd 类型不进入本包。

import (
	"strings"
	"time"
)

// User 是充血用户实体。
type User struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
	Phone     string
	Self      bool
	// OnlineAt 为 Unix 秒，>0 表示该时刻在线（由适配器根据 status 计算）。
	OnlineAt int64
	// Raw 是用户的 TL 原始字节（适配器在边界生成），缓存全保真存储用；可为空。
	Raw []byte
}

// DisplayName 返回「名 姓」；都为空时回退 @username；再为空返回空串。
func (u *User) DisplayName() string {
	if u == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name != "" {
		return name
	}
	if h := u.Handle(); h != "" {
		return h
	}
	return ""
}

// Initial 返回显示名的首个字符；为空时回退手机号末位数字，再为空返回空串。
func (u *User) Initial() string {
	if u == nil {
		return ""
	}
	if name := u.DisplayName(); name != "" {
		for _, r := range name {
			return string(r)
		}
	}
	for i := len(u.Phone) - 1; i >= 0; i-- {
		if u.Phone[i] >= '0' && u.Phone[i] <= '9' {
			return string(u.Phone[i])
		}
	}
	return ""
}

// Handle 返回 "@username"；无用户名返回空串。
func (u *User) Handle() string {
	if u == nil || u.Username == "" {
		return ""
	}
	return "@" + u.Username
}

// IsSelf 判断是否当前登录账号。
func (u *User) IsSelf() bool { return u != nil && u.Self }

// MaskedPhone 返回脱敏手机号 "+86 **** 1234"；无号码返回空串。
func (u *User) MaskedPhone() string {
	if u == nil || u.Phone == "" {
		return ""
	}
	s := strings.TrimSpace(u.Phone)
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

// AvatarColor 按显示名与 ID 生成确定性浅色，返回 0xRRGGBB。
func (u *User) AvatarColor() uint32 {
	if u == nil {
		return AvatarColor("", 0)
	}
	return AvatarColor(u.DisplayName(), u.ID)
}

// IsOnlineAt 判断用户在 now 时刻是否在线。
func (u *User) IsOnlineAt(now time.Time) bool {
	return u != nil && u.OnlineAt > now.Unix()
}
