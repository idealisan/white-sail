package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

type authFlow struct {
	api *auth.Client
}

// SendCode 发送验证码并返回 codeHash（AC-01）。日志只记录脱敏手机号与哈希长度。
func (a *authFlow) SendCode(ctx context.Context, phone string) (string, error) {
	masked := maskPhone(phone)
	slog.Info("telegram auth send_code", "phone", masked)
	sent, err := a.api.SendCode(ctx, phone, auth.SendCodeOptions{})
	if err != nil {
		slog.Error("telegram auth send_code failed", "phone", masked, "err", err)
		return "", fmt.Errorf("发送验证码: %w", err)
	}

	var hash string
	switch v := sent.(type) {
	case *tg.AuthSentCode:
		hash = v.PhoneCodeHash
	case *tg.AuthSentCodePaymentRequired:
		hash = v.PhoneCodeHash
	case *tg.AuthSentCodeSuccess:
		slog.Warn("telegram auth send_code already authorized", "phone", masked)
		return "", errors.New("telegram: 该账号已通过其他方式授权，无需验证码")
	default:
		slog.Error("telegram auth send_code unexpected result", "phone", masked, "type", fmt.Sprintf("%T", sent))
		return "", fmt.Errorf("发送验证码: 服务端返回未知结果 %T", sent)
	}
	if hash == "" {
		slog.Error("telegram auth send_code empty hash", "phone", masked)
		return "", errors.New("telegram: 服务端未返回验证码哈希")
	}
	slog.Info("telegram auth send_code ok", "phone", masked, "hash_len", len(hash))
	return hash, nil
}

// SignIn 用验证码登录。需要两步验证时返回 ErrPasswordRequired（AC-01）。
// 注意：gotd/td 的参数顺序是 (phone, code, codeHash)，与本包对外接口顺序不同。
func (a *authFlow) SignIn(ctx context.Context, phone, codeHash, code string) error {
	masked := maskPhone(phone)
	slog.Info("telegram auth sign_in", "phone", masked)
	_, err := a.api.SignIn(ctx, phone, code, codeHash)
	if err != nil {
		if errors.Is(err, auth.ErrPasswordAuthNeeded) {
			slog.Info("telegram auth sign_in needs 2fa", "phone", masked)
			return ErrPasswordRequired
		}
		slog.Error("telegram auth sign_in failed", "phone", masked, "err", err)
		return fmt.Errorf("验证码登录失败: %w", err)
	}
	slog.Info("telegram auth sign_in ok", "phone", masked)
	return nil
}

// Password 提交两步验证密码（AC-01）。密码不写入日志。
func (a *authFlow) Password(ctx context.Context, password string) error {
	slog.Info("telegram auth 2fa")
	_, err := a.api.Password(ctx, password)
	if err != nil {
		slog.Error("telegram auth 2fa failed", "err", err)
		return fmt.Errorf("两步验证失败: %w", err)
	}
	slog.Info("telegram auth 2fa ok")
	return nil
}
