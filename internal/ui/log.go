package ui

import (
	"log/slog"
	"strings"
)

// 本包统一使用标准库 slog.Default()，由上层配置输出位置与级别。
// 日志用于还原用户操作与状态流转；敏感信息绝不入日志。

func logAction(action string, args ...any) {
	slog.Info("ui action", append([]any{"action", action}, args...)...)
}

func logState(from, to string, args ...any) {
	slog.Info("ui state", append([]any{"from", from, "to", to}, args...)...)
}

func logDebug(msg string, args ...any) {
	slog.Debug(msg, args...)
}

func logError(err error, msg string, args ...any) {
	slog.Error(msg, append(args, "err", err)...)
}

// maskPhone 仅保留末尾 4 位，其余以 * 代替，用于日志中的手机号。
func maskPhone(phone string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	if len(digits) <= 4 {
		return strings.Repeat("*", len(digits))
	}
	return strings.Repeat("*", len(digits)-4) + digits[len(digits)-4:]
}
