package app

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/view"
)

const avatarDirName = "avatars"

// loadChats 读取本地会话与每个会话的最后一条消息，供列表展示。
func (a *App) loadChats() {
	start := time.Now()
	chats, err := a.st.Chats()
	if err != nil {
		a.fail("app.load_chats", err, "读取会话列表失败")
		return
	}
	last := make(map[int64]domain.Message, len(chats))
	for _, c := range chats {
		msgs, err := a.st.Messages(c.ID, 0, 1)
		if err != nil {
			slog.Warn("read last message failed", "action", "app.load_chats",
				"chat_id", c.ID, "err", err)
			continue
		}
		if len(msgs) > 0 {
			last[c.ID] = msgs[len(msgs)-1]
		}
	}
	contacts := make([]view.ContactRow, 0, len(chats))
	for _, chat := range chats {
		if chat.Type == domain.ChatPrivate {
			contacts = append(contacts, a.contactRowFromDomain(chat))
		}
	}
	a.mu.Lock()
	a.allChats = chats
	a.lastMessages = last
	a.mu.Unlock()
	a.setState(func(snapshot *view.State) { snapshot.Contacts = contacts })
	a.applyChatFilter()
	a.syncAvatars(chats)
	slog.Info("app chats loaded", "action", "app.load_chats", "count", len(chats),
		"duration_ms", time.Since(start).Milliseconds())
}

// loadSelfProfile 读取当前账号昵称与用户名，仅用于界面展示，不写入日志。
func (a *App) loadSelfProfile() {
	a.runAsync("app.self_profile", func() {
		c, err := a.ensureClient()
		if err != nil {
			return
		}
		if err := c.Start(a.ctx); err != nil {
			return
		}
		u, err := c.Self(a.ctx)
		if err != nil {
			slog.Warn("load self profile skipped", "action", "app.self_profile", "err", err)
			return
		}
		a.setState(func(s *view.State) {
			if u.DisplayName != "" {
				s.Account.DisplayName = u.DisplayName
			}
			if u.Username != "" {
				s.Account.Username = "@" + u.Username
			}
			if u.Phone != "" {
				s.Account.Phone = maskPhone(u.Phone)
				s.Account.PhoneFull = u.Phone
			}
		})
		if path, avatarErr := a.downloadAvatar(u.ID, true); avatarErr != nil {
			slog.Debug("self avatar unavailable", "action", "app.self_profile", "err", avatarErr)
		} else if path != "" {
			a.setState(func(s *view.State) { s.Account.AvatarPath = path })
		}
	})
}

// avatarPathFor 返回已缓存的会话头像文件路径；没有时返回空串。
func (a *App) avatarPathFor(chatID int64) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.avatars[chatID]
}

// selfAvatarPath 返回当前账号头像路径。
func (a *App) selfAvatarPath() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state.Account.AvatarPath
}

func (a *App) avatarFile(chatID int64, self bool) string {
	name := strconv.FormatInt(chatID, 10) + ".jpg"
	if self {
		name = "self-" + name
	}
	return filepath.Join(a.dataDir, avatarDirName, name)
}

// downloadAvatar 下载并缓存头像；已有缓存文件时直接复用。
// 返回空路径表示该会话没有头像。
func (a *App) downloadAvatar(chatID int64, self bool) (string, error) {
	path := a.avatarFile(chatID, self)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return path, nil
	}
	c, err := a.ensureClient()
	if err != nil {
		return "", err
	}
	if err := c.Start(a.ctx); err != nil {
		return "", err
	}
	data, err := c.Avatar(a.ctx, chatID)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("创建头像目录: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("写入头像文件: %w", err)
	}
	if !self {
		a.mu.Lock()
		a.avatars[chatID] = path
		a.mu.Unlock()
	}
	return path, nil
}

// syncAvatars 在后台补齐缺失的头像；失败只影响占位图，不影响主流程。
func (a *App) syncAvatars(chats []domain.Chat) {
	if len(chats) == 0 {
		return
	}
	go func() {
		sem := make(chan struct{}, 3)
		var wg sync.WaitGroup
		for _, chat := range chats {
			if a.avatarPathFor(chat.ID) != "" {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(id int64) {
				defer wg.Done()
				defer func() { <-sem }()
				if _, err := a.downloadAvatar(id, false); err != nil {
					slog.Debug("chat avatar unavailable", "action", "app.avatars",
						"chat_id", id, "err", err)
					return
				}
				a.refreshContacts()
				a.applyChatFilter()
				a.mu.RLock()
				selected := a.state.SelectedChatID
				a.mu.RUnlock()
				if selected == id {
					a.refreshMessages(id)
				}
			}(chat.ID)
		}
		wg.Wait()
	}()
}

// refreshContacts 重建联系人列表，让新下载的头像立即生效。
func (a *App) refreshContacts() {
	a.mu.RLock()
	chats := append([]domain.Chat(nil), a.allChats...)
	a.mu.RUnlock()
	contacts := make([]view.ContactRow, 0, len(chats))
	for _, chat := range chats {
		if chat.Type == domain.ChatPrivate {
			contacts = append(contacts, a.contactRowFromDomain(chat))
		}
	}
	a.setState(func(s *view.State) { s.Contacts = contacts })
}

// applyChatFilter 在 state 的会话副本上做标题搜索与未读 / 群组过滤。
func (a *App) applyChatFilter() {
	a.mu.RLock()
	chats := append([]domain.Chat(nil), a.allChats...)
	last := a.lastMessages
	query := strings.ToLower(strings.TrimSpace(a.search))
	filter := a.filter
	a.mu.RUnlock()

	now := time.Now()
	rows := make([]view.ChatRow, 0, len(chats))
	for _, c := range chats {
		if query != "" && !strings.Contains(strings.ToLower(c.Title), query) {
			continue
		}
		if filter == view.FilterUnread && c.UnreadCount <= 0 {
			continue
		}
		if filter == view.FilterGroups && c.Type == domain.ChatPrivate {
			continue
		}
		rows = append(rows, a.chatRowFromDomain(c, last[c.ID], now))
	}
	a.setState(func(s *view.State) { s.Chats = rows })
}

// loadHistory 从本地缓存载入最新一页；离线也能先看到历史（AC-10）。
func (a *App) loadHistory(chatID int64) {
	msgs, err := a.st.Messages(chatID, 0, pageSize)
	if err != nil {
		a.fail("app.load_history", err, "读取消息失败")
		return
	}
	a.mu.Lock()
	a.history[chatID] = msgs
	a.hasMore[chatID] = len(msgs) >= pageSize
	a.hasMoreNewer[chatID] = false
	a.mu.Unlock()
	a.refreshMessages(chatID)
}

// refreshMessages 合并缓存分页与内存中的乐观消息，转成 view.MessageRow。
func (a *App) refreshMessages(chatID int64) {
	a.mu.RLock()
	if a.state.SelectedChatID != chatID {
		a.mu.RUnlock()
		return
	}
	cached := append([]domain.Message(nil), a.history[chatID]...)
	pending := append([]domain.Message(nil), a.pending[chatID]...)
	hasMore := a.hasMore[chatID]
	hasMoreNewer := a.hasMoreNewer[chatID]
	a.mu.RUnlock()

	all := append([]domain.Message(nil), cached...)
	all = append(all, pending...)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Date == all[j].Date {
			return all[i].ID < all[j].ID
		}
		return all[i].Date < all[j].Date
	})
	rows := a.messageRows(all)
	a.setState(func(s *view.State) {
		s.Messages = rows
		s.HasMoreMessages = hasMore
		s.HasMoreNewer = hasMoreNewer
	})
}

// OnSelectChat 先渲染缓存，再异步拉取服务端历史并刷新（AC-04）。
func (a *App) OnSelectChat(id int64) {
	slog.Info("app select chat", "action", "app.select_chat", "chat_id", id)
	a.setState(func(s *view.State) {
		s.SelectedChatID = id
		s.ChatInfoPanel = false
		s.Error = ""
	})
	a.loadHistory(id)

	a.runAsync("app.fetch_history", func() {
		c, err := a.ensureClient()
		if err != nil {
			// 未登录时保留本地缓存，不报错打断离线浏览。
			slog.Warn("history skipped: client unavailable", "action", "app.fetch_history",
				"chat_id", id, "err", err)
			return
		}
		if err := c.Start(a.ctx); err != nil {
			slog.Warn("client start skipped history", "action", "app.fetch_history",
				"chat_id", id, "err", err)
			return
		}
		msgs, err := c.History(a.ctx, id, pageSize)
		if err != nil {
			slog.Warn("fetch history failed, showing cache", "action", "app.fetch_history",
				"chat_id", id, "err", err)
			return
		}
		if err := a.st.SaveMessages(msgs); err != nil {
			slog.Error("save history failed", "action", "app.fetch_history",
				"chat_id", id, "count", len(msgs), "err", err)
			return
		}
		a.mu.RLock()
		selected := a.state.SelectedChatID
		a.mu.RUnlock()
		if selected != id {
			return
		}
		a.loadHistory(id)
	})
}

// OnSendText 先乐观落库并显示 Sending，再异步发送（AC-05）。
func (a *App) OnSendText(chatID int64, text string) {
	text = strings.TrimSpace(text)
	if chatID == 0 || text == "" {
		return
	}
	msg := domain.Message{
		ID:       a.localID.Add(-1),
		ChatID:   chatID,
		Text:     text,
		Date:     time.Now().Unix(),
		Outgoing: true,
		Status:   domain.MessageSending,
	}
	if err := a.st.SaveMessages([]domain.Message{msg}); err != nil {
		a.fail("app.send_text", err, "本地保存消息失败")
		return
	}
	a.mu.Lock()
	a.pending[chatID] = append(a.pending[chatID], msg)
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("optimistic message inserted", "action", "app.send_text",
		"chat_id", chatID, "message_id", msg.ID, "text_len", len(text))

	a.runAsync("app.send_text", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.markPendingFailed(chatID, msg.ID, err)
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.markPendingFailed(chatID, msg.ID, err)
			return
		}
		sent, err := c.SendText(a.ctx, chatID, text)
		if err != nil {
			a.markPendingFailed(chatID, msg.ID, err)
			return
		}
		if err := a.st.SaveMessages([]domain.Message{sent}); err != nil {
			slog.Error("save sent message failed", "action", "app.send_text",
				"chat_id", chatID, "err", err)
		}
		a.removePending(chatID, msg.ID)
		a.mu.Lock()
		a.history[chatID] = appendUnique(a.history[chatID], sent)
		a.mu.Unlock()
		a.refreshMessages(chatID)
		slog.Info("message sent", "action", "app.send_text", "chat_id", chatID,
			"message_id", sent.ID)
	})
}

func (a *App) removePending(chatID, id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	items := a.pending[chatID]
	kept := items[:0]
	for _, p := range items {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	a.pending[chatID] = kept
}

func (a *App) markPendingFailed(chatID, id int64, cause error) {
	a.fail("app.send_text", cause, "消息发送失败")
	a.mu.Lock()
	var failed *domain.Message
	items := a.pending[chatID]
	for i := range items {
		if items[i].ID == id {
			items[i].Status = domain.MessageFailed
			cp := items[i]
			failed = &cp
		}
	}
	a.mu.Unlock()
	if failed != nil {
		if err := a.st.SaveMessages([]domain.Message{*failed}); err != nil {
			slog.Error("save failed message failed", "action", "app.send_text",
				"chat_id", chatID, "message_id", id, "err", err)
		}
	}
	a.refreshMessages(chatID)
}

// handleUpdate 由 telegram 的更新协程调用：先落库，再刷新当前会话。
func (a *App) handleUpdate(msg domain.Message) {
	if msg.ID <= 0 {
		slog.Warn("update with invalid id skipped", "action", "app.update", "chat_id", msg.ChatID)
		return
	}
	if err := a.st.SaveMessages([]domain.Message{msg}); err != nil {
		slog.Error("save update failed", "action", "app.update",
			"chat_id", msg.ChatID, "message_id", msg.ID, "err", err)
		return
	}
	a.mu.Lock()
	a.history[msg.ChatID] = appendUnique(a.history[msg.ChatID], msg)
	items := a.pending[msg.ChatID]
	kept := items[:0]
	for _, p := range items {
		// 自己发出的乐观消息在服务端回显后由正式消息替换。
		if msg.Outgoing && p.Outgoing && p.Text == msg.Text {
			continue
		}
		kept = append(kept, p)
	}
	a.pending[msg.ChatID] = kept
	// 同步会话列表的摘要与时间，避免新消息到达后列表仍显示旧摘要。
	if last := a.lastMessages[msg.ChatID]; msg.Date >= last.Date {
		a.lastMessages[msg.ChatID] = msg
	}
	for i := range a.allChats {
		if a.allChats[i].ID == msg.ChatID {
			a.allChats[i].SortKey = msg.Date
			if msg.Outgoing {
				a.allChats[i].LastMessageID = msg.ID
			}
		}
	}
	sort.SliceStable(a.allChats, func(i, j int) bool {
		return a.allChats[i].SortKey > a.allChats[j].SortKey
	})
	selected := a.state.SelectedChatID
	a.mu.Unlock()

	a.applyChatFilter()
	if selected == msg.ChatID {
		a.refreshMessages(msg.ChatID)
	}
	slog.Info("app update persisted", "action", "app.update", "chat_id", msg.ChatID,
		"message_id", msg.ID)
}

// OnLoadEarlier 按当前最早消息的 ID 向前翻页（AC-04）。
// 本地分页与向前翻页统一用消息 ID 游标，避免同一秒内多条消息被日期游标跳过；
// 本地缓存不足一页时再按日期向 Telegram 拉取更早消息。
func (a *App) OnLoadEarlier(chatID int64) {
	a.mu.RLock()
	current := append([]domain.Message(nil), a.history[chatID]...)
	a.mu.RUnlock()
	var beforeID, beforeDate int64
	for i := range current {
		if current[i].ID > 0 {
			beforeID = current[i].ID
			beforeDate = current[i].Date
			break
		}
	}
	if beforeID == 0 {
		return
	}
	older, err := a.st.MessagesBefore(chatID, beforeID, pageSize)
	if err != nil {
		a.fail("app.load_earlier", err, "加载更早消息失败")
		return
	}
	if len(older) >= pageSize {
		a.finishLoadEarlier(chatID, current, older)
		return
	}

	a.runAsync("app.load_earlier", func() {
		client, clientErr := a.ensureClient()
		if clientErr != nil {
			a.finishLoadEarlier(chatID, current, older)
			return
		}
		if startErr := client.Start(a.ctx); startErr != nil {
			a.finishLoadEarlier(chatID, current, older)
			return
		}
		remote, remoteErr := client.HistoryBefore(a.ctx, chatID, beforeDate, pageSize)
		if remoteErr != nil {
			slog.Warn("fetch earlier from server failed", "action", "app.load_earlier",
				"chat_id", chatID, "err", remoteErr)
		} else if len(remote) > 0 {
			if saveErr := a.st.SaveMessages(remote); saveErr != nil {
				slog.Warn("save fetched earlier failed", "action", "app.load_earlier",
					"chat_id", chatID, "err", saveErr)
			}
			older = appendUnique(remote, older...)
		}
		a.finishLoadEarlier(chatID, current, older)
	})
}

func (a *App) finishLoadEarlier(chatID int64, current, older []domain.Message) {
	a.mu.Lock()
	a.history[chatID] = appendUnique(older, current...)
	a.hasMore[chatID] = len(older) >= pageSize
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app earlier messages loaded", "action", "app.load_earlier",
		"chat_id", chatID, "count", len(older))
}

// OnLoadNewer 按当前最新消息的 ID 向后翻页；本地不足时向 Telegram 拉取更新消息。
// 与 OnLoadEarlier 对称，保证向上 / 向下滚动都能补齐历史（AC-04）。
func (a *App) OnLoadNewer(chatID int64) {
	a.mu.RLock()
	current := append([]domain.Message(nil), a.history[chatID]...)
	a.mu.RUnlock()
	var afterID int64
	for i := len(current) - 1; i >= 0; i-- {
		if current[i].ID > 0 {
			afterID = current[i].ID
			break
		}
	}
	if afterID == 0 {
		return
	}

	newer, err := a.st.MessagesAfter(chatID, afterID, pageSize)
	if err != nil {
		a.fail("app.load_newer", err, "加载更新消息失败")
		return
	}
	if len(newer) >= pageSize {
		a.finishLoadNewer(chatID, current, newer)
		return
	}

	a.runAsync("app.load_newer", func() {
		client, clientErr := a.ensureClient()
		if clientErr != nil {
			a.finishLoadNewer(chatID, current, newer)
			return
		}
		if startErr := client.Start(a.ctx); startErr != nil {
			a.finishLoadNewer(chatID, current, newer)
			return
		}
		remote, remoteErr := client.HistoryAfter(a.ctx, chatID, afterID, pageSize)
		if remoteErr != nil {
			slog.Warn("fetch newer from server failed", "action", "app.load_newer",
				"chat_id", chatID, "err", remoteErr)
		} else if len(remote) > 0 {
			if saveErr := a.st.SaveMessages(remote); saveErr != nil {
				slog.Warn("save fetched newer failed", "action", "app.load_newer",
					"chat_id", chatID, "err", saveErr)
			}
			newer = appendUnique(newer, remote...)
		}
		a.finishLoadNewer(chatID, current, newer)
	})
}

func (a *App) finishLoadNewer(chatID int64, current, newer []domain.Message) {
	a.mu.Lock()
	a.history[chatID] = appendUnique(current, newer...)
	a.hasMoreNewer[chatID] = len(newer) >= pageSize
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app newer messages loaded", "action", "app.load_newer",
		"chat_id", chatID, "count", len(newer))
}

// OnSearch 与 OnFilter 只改 app 持有的过滤条件，再重算会话快照。
func (a *App) OnSearch(query string) {
	a.mu.Lock()
	a.search = strings.TrimSpace(query)
	a.mu.Unlock()
	a.applyChatFilter()
}

func (a *App) OnFilter(filter view.ChatFilter) {
	a.mu.Lock()
	a.filter = filter
	a.mu.Unlock()
	a.applyChatFilter()
}
