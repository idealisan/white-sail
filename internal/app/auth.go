package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// OnSubmitCredentials 校验并保存用户自备的凭据（AC-11）。
// 日志只记录 api_id 长度，绝不记录 api_hash 本身。
func (a *App) OnSubmitCredentials(apiID, apiHash string) {
	start := time.Now()
	id, err := strconv.ParseInt(strings.TrimSpace(apiID), 10, 64)
	hash := strings.TrimSpace(apiHash)
	if err != nil || id <= 0 || hash == "" {
		slog.Warn("invalid credentials submitted", "action", "app.submit_credentials",
			"api_id_len", len(apiID), "err", err)
		a.setError("请填写有效的 api_id 与 api_hash")
		return
	}

	a.mu.RLock()
	oldID, oldHash := a.settings.APIID, a.settings.APIHash
	a.mu.RUnlock()
	if oldID != id || oldHash != hash {
		if err := a.closeClient(); err != nil {
			slog.Warn("close old client after credential change", "action", "app.submit_credentials", "err", err)
		}
	}

	settings := a.settings
	settings.APIID, settings.APIHash = id, hash
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail("app.submit_credentials", err, "保存凭据失败，请重试")
		return
	}
	a.mu.Lock()
	a.settings = settings
	a.phone, a.codeHash = "", ""
	a.mu.Unlock()

	a.setState(func(s *view.State) {
		s.Screen = view.ScreenLogin
		s.LoginStep = view.LoginPhone
		s.Connection = view.ConnectionOffline
		s.Error = ""
		s.APIID = strconv.FormatInt(id, 10)
		s.APIHash = maskSecret(hash)
		s.CodeSentTo = ""
		s.Account.Phone = ""
	})
	slog.Info("credentials saved", "action", "app.submit_credentials",
		"api_id_len", len(apiID), "duration_ms", time.Since(start).Milliseconds())
}

// OnCancelCredentials 在已有凭据时退回登录页，否则留在引导页。
func (a *App) OnCancelCredentials() {
	a.mu.RLock()
	hasCredentials := a.settings.APIID > 0 && a.settings.APIHash != ""
	a.mu.RUnlock()
	if hasCredentials {
		a.setState(func(s *view.State) {
			s.Screen = view.ScreenLogin
			s.Error = ""
		})
		return
	}
	a.setError("")
}

// OnRequestCode 发送验证码；手机号只在内存保存，state 与日志中都是脱敏值。
func (a *App) OnRequestCode(phone string) {
	phone = strings.TrimSpace(phone)
	masked := maskPhone(phone)
	if len(phone) < 6 {
		slog.Warn("invalid phone submitted", "action", "app.request_code", "phone", masked)
		a.setError("请输入正确的手机号")
		return
	}
	a.mu.Lock()
	a.phone = phone
	a.codeHash = ""
	a.mu.Unlock()

	slog.Info("requesting login code", "action", "app.request_code", "phone", masked)
	a.runAsync("app.request_code", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.fail("app.request_code", err, "Telegram 客户端未就绪，请检查凭据")
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.fail("app.request_code", err, "Telegram 客户端启动失败，请检查代理设置")
			return
		}
		info, err := c.Auth().SendCode(a.ctx, phone)
		if err != nil {
			a.fail("app.request_code", err, "验证码发送失败，请检查手机号后重试")
			return
		}
		delivery := viewCodeDelivery(info.Delivery)
		hint := codeHint(delivery, masked)
		a.mu.Lock()
		a.codeHash = info.Hash
		a.mu.Unlock()
		a.setState(func(s *view.State) {
			s.LoginStep = view.LoginCode
			s.CodeSentTo = masked
			s.CodeDelivery = delivery
			s.CodeHint = hint
			s.CodeTimeout = info.Timeout
			s.Error = ""
		})
	})
}

// OnVerifyCode 用验证码登录；验证码绝不写入日志。
func (a *App) OnVerifyCode(code string) {
	code = strings.TrimSpace(code)
	a.mu.RLock()
	phone, codeHash := a.phone, a.codeHash
	a.mu.RUnlock()
	if phone == "" || codeHash == "" || code == "" {
		slog.Warn("verify code without pending login", "action", "app.verify_code",
			"phone", maskPhone(phone), "has_hash", codeHash != "", "code_len", len(code))
		a.setError("请先获取验证码")
		return
	}

	slog.Info("verifying login code", "action", "app.verify_code",
		"phone", maskPhone(phone), "code_len", len(code))
	a.runAsync("app.verify_code", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.fail("app.verify_code", err, "Telegram 客户端未就绪，请检查凭据")
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.fail("app.verify_code", err, "Telegram 客户端启动失败，请检查代理设置")
			return
		}
		if err := c.Auth().SignIn(a.ctx, phone, codeHash, code); err != nil {
			if errors.Is(err, telegram.ErrPasswordRequired) {
				a.setState(func(s *view.State) {
					s.LoginStep = view.LoginTwoFactor
					s.Error = ""
				})
				return
			}
			a.fail("app.verify_code", err, "验证码错误或已过期，请重试")
			return
		}
		a.afterAuthorized()
	})
}

// OnSubmitPassword 提交两步验证密码；密码绝不写入日志。
func (a *App) OnSubmitPassword(password string) {
	password = strings.TrimSpace(password)
	if password == "" {
		slog.Warn("empty 2fa password", "action", "app.submit_password")
		a.setError("请输入两步验证密码")
		return
	}
	slog.Info("submitting 2fa password", "action", "app.submit_password")
	a.runAsync("app.submit_password", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.fail("app.submit_password", err, "Telegram 客户端未就绪，请检查凭据")
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.fail("app.submit_password", err, "Telegram 客户端启动失败，请检查代理设置")
			return
		}
		if err := c.Auth().Password(a.ctx, password); err != nil {
			a.fail("app.submit_password", err, "两步验证失败，请重试")
			return
		}
		a.afterAuthorized()
	})
}

// OnLoginBack 在手机号 / 验证码 / 2FA 三步之间回退。
func (a *App) OnLoginBack() {
	step := a.State().LoginStep
	switch step {
	case view.LoginCode:
		a.mu.Lock()
		a.codeHash = ""
		a.mu.Unlock()
		a.setState(func(s *view.State) {
			s.LoginStep = view.LoginPhone
			s.CodeSentTo = ""
			s.Error = ""
		})
	case view.LoginTwoFactor:
		a.setState(func(s *view.State) {
			s.LoginStep = view.LoginCode
			s.Error = ""
		})
	default:
		a.setState(func(s *view.State) { s.Error = "" })
	}
}

// RestoreSession 在启动时尝试用本地 session 恢复登录态（AC-01）。
// 只检查 session 文件是否存在，不读取或分析用户数据内容。
func (a *App) RestoreSession() {
	a.mu.RLock()
	hasCredentials := a.settings.APIID > 0 && a.settings.APIHash != ""
	a.mu.RUnlock()
	if !hasCredentials {
		return
	}
	sessionPath := filepath.Join(a.dataDir, "telegram.session")
	if _, err := os.Stat(sessionPath); err != nil {
		return
	}

	a.setState(func(snapshot *view.State) {
		snapshot.Connection = view.ConnectionConnecting
		snapshot.Busy = true
		snapshot.Error = ""
	})
	slog.Info("restore session", "action", "app.restore_session", "has_session", true)

	a.runAsync("app.restore_session", func() {
		client, err := a.ensureClient()
		if err != nil {
			a.setState(func(snapshot *view.State) {
				snapshot.Connection = view.ConnectionOffline
				snapshot.LoginStep = view.LoginPhone
			})
			return
		}
		if err := client.Start(a.ctx); err != nil {
			a.setState(func(snapshot *view.State) {
				snapshot.Connection = view.ConnectionOffline
				snapshot.LoginStep = view.LoginPhone
			})
			return
		}
		a.afterAuthorized()
	})
}

// afterAuthorized 启动客户端、拉取并落库会话列表，然后切到主窗口。
func (a *App) afterAuthorized() {
	c, err := a.ensureClient()
	if err != nil {
		a.fail("app.after_authorized", err, "Telegram 客户端未就绪")
		return
	}
	if err := c.Start(a.ctx); err != nil {
		a.fail("app.after_authorized", err, "连接 Telegram 失败，请检查代理设置后重启应用")
		return
	}
	a.mu.RLock()
	phone := a.phone
	a.mu.RUnlock()
	// 会话一旦可用就立刻切到主界面，避免 Dialogs 慢或失败时卡在手机号页。
	a.setState(func(s *view.State) {
		s.Screen = view.ScreenMain
		s.LoginStep = view.LoginPhone
		s.Account.Phone = maskPhone(phone)
		s.Account.PhoneFull = phone
		// 头像底色按原始手机号做确定性哈希，同一账号颜色稳定（014）。
		s.Account.AvatarColor = avatarColor(phone, 0)
		s.Connection = view.ConnectionOnline
		s.Busy = false
		s.Error = ""
	})
	a.loadChats()
	a.loadSelfProfile()
	slog.Info("login flow completed", "action", "app.after_authorized", "screen", view.ScreenMain)

	// 会话列表刷新在后台进行，不阻塞进入主界面。
	go func() {
		chats, dialogErr := c.Dialogs(a.ctx)
		if dialogErr != nil {
			slog.Warn("fetch dialogs failed, showing cache", "action", "app.after_authorized", "err", dialogErr)
			a.setState(func(s *view.State) { s.Error = "会话列表拉取失败，当前显示本地缓存" })
			return
		}
		records := dialogEntriesToRecords(chats)
		if err := a.st.SaveChats(records); err != nil {
			slog.Error("save dialogs failed", "action", "app.after_authorized", "err", err, "count", len(records))
			return
		}
		// 会话实体（tg.User / tg.Chat / tg.Channel）写入缓存库，供以后从缓存
		// 还原昵称与头像（docs/026 §3 / §4.2）。
		a.cacheDialogEntities(chats)
		// Dialogs 自带每条会话的最后一条消息：一并写入缓存，
		// 这样会话列表摘要无需等用户点开会话就能显示（docs/026 缓存预热）。
		if a.cache != nil {
			lastMsgs := make([]*tg.Message, 0, len(chats))
			for _, e := range chats {
				if e.Last != nil {
					lastMsgs = append(lastMsgs, e.Last)
				}
			}
			if len(lastMsgs) > 0 {
				if err := a.cache.SaveMessages(a.ctx, lastMsgs...); err != nil {
					slog.Warn("warm last messages failed", "action", "app.dialogs", "count", len(lastMsgs), "err", err)
				}
			}
		}
		a.loadChats()
	}()
}

// dialogEntriesToRecords 把 telegram.DialogEntry 投影成 store.ChatRecord。
func dialogEntriesToRecords(entries []telegram.DialogEntry) []store.ChatRecord {
	out := make([]store.ChatRecord, 0, len(entries))
	now := time.Now()
	for _, e := range entries {
		if e.Dialog == nil {
			continue
		}
		var id int64
		var title string
		chatType := "group"
		switch {
		case e.User != nil:
			id = e.User.ID
			chatType = "private"
			title = domain.DisplayName(e.User)
		case e.Chat != nil:
			id = domain.ChatIDOf(e.Chat)
			if domain.IsChannel(e.Chat) {
				chatType = "channel"
			}
			title = domain.Title(e.Chat)
		default:
			continue
		}
		if id == 0 {
			continue
		}
		if title == "" {
			title = "会话 " + strconv.FormatInt(id, 10)
		}
		rec := store.ChatRecord{
			ID:          id,
			Type:        chatType,
			Title:       title,
			UnreadCount: e.Dialog.UnreadCount,
			Pinned:      e.Dialog.Pinned,
			Muted:       domain.Muted(e.Dialog.GetNotifySettings().MuteUntil, now),
			SortKey:     0,
		}
		rec.LastMessageID = int64(e.Dialog.GetTopMessage())
		// 服务端已读位置：打开会话时 UI 停在这里，而不是最新一条。
		rec.ReadInboxMaxID = int64(e.Dialog.GetReadInboxMaxID())
		if e.Last != nil {
			rec.SortKey = int64(e.Last.Date)
		}
		out = append(out, rec)
	}
	return out
}
