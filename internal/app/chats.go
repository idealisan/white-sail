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
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

const avatarDirName = "avatars"

// loadChats 读取本地会话与最后一条消息（来自缓存），供列表展示。
// 会话元数据写入 domain.Chat 聚合根，取代原来的散装字段。
func (a *App) loadChats() {
	start := time.Now()
	records, err := a.st.Chats()
	if err != nil {
		a.fail("app.load_chats", err, "读取会话列表失败")
		return
	}
	// 私聊会话元数据，在释放锁后再构建联系人行（避免在写锁内调用会获取读锁的 avatarPathFor）。
	privateRecords := make([]domain.ChatMeta, 0, len(records))
	a.mu.Lock()
	a.chatOrder = make([]int64, 0, len(records))
	for _, rec := range records {
		chat := a.chats[rec.ID]
		if chat == nil {
			chat = domain.NewChat(rec.ID, rec.Type, rec.Title)
			a.chats[rec.ID] = chat
		}
		a.chatOrder = append(a.chatOrder, rec.ID)
		chat.SetUnreadCount(rec.UnreadCount)
		chat.SetPinned(rec.Pinned)
		chat.SetMuted(rec.Muted)
		chat.SetSortKey(rec.SortKey)
		chat.LastMessageID = rec.LastMessageID
		chat.ReadInboxMaxID = rec.ReadInboxMaxID
		chat.Title = rec.Title
		if rec.Type == domain.ChatPrivate {
			privateRecords = append(privateRecords, rec)
		}
		// 从缓存读取最后一条消息作为列表预览。预览与历史窗口解耦：
		// 打开会话 / 翻页不会覆盖这里的列表摘要。
		chat.SetPreview(nil)
		if rec.LastMessageID <= 0 || a.cache == nil {
			continue
		}
		raw, err := a.cache.LastMessage(a.ctx, rec.ID, int(rec.LastMessageID))
		if err != nil || raw == nil {
			// 缓存失效：等网络刷新。
			continue
		}
		m, err := telegram.MessageFromRaw(*raw)
		if err != nil {
			// 权威字节损坏：删掉该行，等网络刷新。
			_ = a.cache.DeleteMessage(a.ctx, rec.ID, int(rec.LastMessageID))
			continue
		}
		chat.SetPreview(m)
	}
	a.mu.Unlock()
	contacts := make([]view.ContactRow, 0, len(privateRecords))
	for _, rec := range privateRecords {
		contacts = append(contacts, a.contactRowFrom(rec))
	}
	a.setState(func(snapshot *view.State) { snapshot.Contacts = contacts })
	a.applyChatFilter()
	a.syncAvatars(records)
	slog.Info("app chats loaded", "action", "app.load_chats", "count", len(records),
		"duration_ms", time.Since(start).Milliseconds())
}

// ensureSenders 批量补齐消息发送者资料，供群聊解析昵称与头像。
// 只记录 ID 等元数据，不打印用户名或消息内容。
func (a *App) ensureSenders(c domain.Messenger, msgs []*domain.Message) {
	ids := make([]int64, 0, len(msgs))
	seen := make(map[int64]bool)
	for _, m := range msgs {
		if m == nil {
			continue
		}
		id := m.SenderID
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	a.mu.RLock()
	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if a.users[id] == nil {
			missing = append(missing, id)
		}
	}
	a.mu.RUnlock()
	if len(missing) == 0 {
		return
	}
	users, err := c.Users(a.ctx, missing)
	if err != nil {
		slog.Debug("ensure senders failed", "action", "app.senders", "count", len(missing), "err", err)
		return
	}
	a.mu.Lock()
	for _, u := range users {
		if u != nil {
			a.users[u.ID] = u
		}
	}
	a.mu.Unlock()
	// 持久化到缓存，供下次从缓存渲染时直接补齐发送者。
	if a.cache != nil {
		if err := a.cache.SaveUsers(a.ctx, telegram.RawUsersFromDomain(users)...); err != nil {
			slog.Debug("save senders failed", "action", "app.senders", "err", err)
		}
	}
	slog.Debug("senders resolved", "action", "app.senders", "count", len(users))
	// 后台补齐发送者头像：失败只影响占位图，不影响消息展示。
	for _, u := range users {
		if u == nil || a.avatarPathFor(u.ID) != "" {
			continue
		}
		go func(id int64) {
			if _, err := a.downloadAvatar(id, false); err != nil {
				slog.Debug("sender avatar unavailable", "action", "app.senders", "user_id", id, "err", err)
				return
			}
			a.refreshMessagesFor(id)
		}(u.ID)
	}
}

// refreshMessagesFor 在发送者头像到位后刷新当前会话的消息列表。
func (a *App) refreshMessagesFor(senderID int64) {
	a.mu.RLock()
	chatID := a.state.SelectedChatID
	a.mu.RUnlock()
	a.refreshMessages(chatID)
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
		if u == nil {
			// 空资料不应 panic；否则在持锁状态下 panic 会让 runAsync 的 recover
			// 留下永久锁，整个 app 死锁。
			slog.Warn("load self profile skipped: empty user", "action", "app.self_profile")
			return
		}
		a.mu.Lock()
		a.users[u.ID] = u
		a.mu.Unlock()
		a.setState(func(s *view.State) {
			if name := u.DisplayName(); name != "" {
				s.Account.DisplayName = name
			}
			if h := u.Handle(); h != "" {
				s.Account.Username = h
			}
			if u.Phone != "" {
				s.Account.Phone = u.MaskedPhone()
				s.Account.PhoneFull = u.Phone
			}
			s.Account.AvatarColor = u.AvatarColor()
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
func (a *App) downloadAvatar(chatID int64, self bool) (string, error) {
	path := a.avatarFile(chatID, self)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		// 文件已存在：必须回填内存 map，否则重启后 applyChatFilter 读不到路径，
		// 头像全部回退成首字母占位。
		if !self {
			a.mu.Lock()
			a.avatars[chatID] = path
			a.mu.Unlock()
		}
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
func (a *App) syncAvatars(chats []domain.ChatMeta) {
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
					slog.Debug("chat avatar unavailable", "action", "app.avatars", "chat_id", id, "err", err)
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

// orderedChatsLocked 按 ChatRepository.Chats() 的顺序返回聚合根。
// a.chats 是 map，直接迭代会随机抖动；chatOrder 保存仓库顺序，未知会话
// （例如刚创建的本地会话）按 SortKey / ID 降序补在末尾，保证确定性。
// 调用方必须持有 a.mu 的读锁或写锁。
func (a *App) orderedChatsLocked() []*domain.Chat {
	chats := make([]*domain.Chat, 0, len(a.chats))
	seen := make(map[int64]bool, len(a.chats))
	for _, id := range a.chatOrder {
		if chat := a.chats[id]; chat != nil && !seen[id] {
			chats = append(chats, chat)
			seen[id] = true
		}
	}
	extra := make([]*domain.Chat, 0)
	for id, chat := range a.chats {
		if !seen[id] {
			extra = append(extra, chat)
		}
	}
	sort.SliceStable(extra, func(i, j int) bool {
		if extra[i].SortKey != extra[j].SortKey {
			return extra[i].SortKey > extra[j].SortKey
		}
		return extra[i].ID > extra[j].ID
	})
	return append(chats, extra...)
}

// refreshContacts 重建联系人列表，让新下载的头像立即生效。
func (a *App) refreshContacts() {
	a.mu.RLock()
	chats := a.orderedChatsLocked()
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
// 条件判断下沉到 domain.Chat.Matches，app 只负责迭代与投影。
func (a *App) applyChatFilter() {
	a.mu.RLock()
	chats := a.orderedChatsLocked()
	query := strings.ToLower(strings.TrimSpace(a.search))
	filter := domain.ChatFilter(a.filter)
	a.mu.RUnlock()

	now := time.Now()
	rows := make([]view.ChatRow, 0, len(chats))
	for _, c := range chats {
		if !c.Matches(query, filter) {
			continue
		}
		rows = append(rows, a.chatRowFrom(c, now))
	}
	a.setState(func(s *view.State) { s.Chats = rows })
}

// cacheHasAround 判断缓存里是否已有已读位置附近的消息（能直接定位，不必等网络）。
func (a *App) cacheHasAround(chatID int64, readID int64) bool {
	if a.cache == nil {
		return false
	}
	msgs, err := a.cache.LoadBefore(a.ctx, chatID, int(readID)+1, 1)
	if err != nil || len(msgs) == 0 {
		return false
	}
	return true
}

// readPositionOf 返回会话在服务端的已读消息 ID；0 表示无记录。
func (a *App) readPositionOf(chatID int64) int64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if c := a.chats[chatID]; c != nil {
		return c.ReadPosition()
	}
	return 0
}

// loadHistoryPages 是打开会话时从已读位置往前预加载的页数：多加载几页，
// 让用户打开就能往上翻看历史，而不是到了已读位置上方就断了。
const loadHistoryPages = 3

// decodeCached 把缓存字节还原为充血消息；损坏条目删行并跳过。
// 损坏 TL 的清理责任在 app/适配器侧（docs/035 §4.3）。
func (a *App) decodeCached(raws []domain.RawMessage) []*domain.Message {
	msgs, corrupt := telegram.MessagesFromRaw(raws)
	for _, r := range corrupt {
		if a.cache != nil {
			_ = a.cache.DeleteMessage(a.ctx, r.ChatID, r.ID)
		}
	}
	return msgs
}

// saveMessages 把充血消息投影为缓存字节形态后写入；无 Raw 的条目由适配器过滤。
func (a *App) saveMessages(msgs ...*domain.Message) error {
	if a.cache == nil {
		return nil
	}
	raws := telegram.RawMessagesFromDomain(msgs)
	if len(raws) == 0 {
		return nil
	}
	return a.cache.SaveMessages(a.ctx, raws...)
}

// loadHistory 先读缓存，离线也能先看到历史（AC-10）。
// 若会话有服务端已读位置（read_inbox_max_id），从该位置往前多加载几页，
// 让 UI 停在已读处并能继续向上翻；其后的未读消息通过向下翻页到达。
func (a *App) loadHistory(chatID int64) {
	var msgs []*domain.Message
	hasMoreNewer := false
	if a.cache != nil {
		got, err := a.cache.History(a.ctx, chatID, pageSize)
		if err == nil {
			msgs = a.decodeCached(got)
		}
		// 已读位置早于最新页最早一条：说明最新页之后的未读不应默认展示。
		// 从已读位置往前多加载几页，停在已读处。
		if readID := a.readPositionOf(chatID); readID > 0 && len(msgs) > 0 &&
			readID < int64(msgs[0].ID) {
			if page, err := a.cache.LoadBefore(a.ctx, chatID, int(readID)+1, pageSize*loadHistoryPages); err == nil && len(page) > 0 {
				msgs = a.decodeCached(page)
				hasMoreNewer = true
			}
		}
	}
	a.mu.Lock()
	chat := a.chats[chatID]
	if chat == nil {
		chat = domain.NewChat(chatID, "", "")
		a.chats[chatID] = chat
	}
	chat.AppendHistory(msgs)
	chat.SetHasMore(len(msgs) >= pageSize)
	chat.SetHasMoreNewer(hasMoreNewer)
	a.mu.Unlock()
	a.setState(func(s *view.State) { s.MessagesLoading = false })
	// 从缓存补齐已知发送者（同步、只查本地），保证从缓存渲染的群聊头像/昵称为空时
	// 能尽量恢复；网络补全由 fetch_history 路径负责，避免无谓后台 goroutine。
	a.fillSendersFromCache(msgs)
	a.refreshMessages(chatID)
}

// fillSendersFromCache 用缓存里已有的用户资料补齐消息发送者，缺的留空（首字母占位）。
func (a *App) fillSendersFromCache(msgs []*domain.Message) {
	if a.cache == nil {
		return
	}
	a.mu.RLock()
	users := a.users
	a.mu.RUnlock()
	for _, m := range msgs {
		if m == nil {
			continue
		}
		id := m.SenderID
		if id <= 0 || users[id] != nil {
			continue
		}
		if raw, ok, err := a.cache.FindUser(a.ctx, id); err == nil && ok {
			u, err := telegram.UserFromRaw(raw)
			if err != nil || u == nil {
				continue
			}
			a.mu.Lock()
			a.users[id] = u
			a.mu.Unlock()
		}
	}
}

// refreshMessages 合并缓存消息与内存中的乐观消息，转成 view.MessageRow。
// 消息窗口由 domain.Chat.Window() 提供，pending 状态由 chat.Pending() 提供。
func (a *App) refreshMessages(chatID int64) {
	a.mu.RLock()
	if a.state.SelectedChatID != chatID {
		a.mu.RUnlock()
		return
	}
	chat := a.chats[chatID]
	if chat == nil {
		a.mu.RUnlock()
		return
	}
	all := chat.Window()
	statuses := make(map[int]view.MessageStatus)
	for _, p := range chat.PendingEntries() {
		statuses[p.ID] = view.MessageStatus(p.Status)
	}
	hasMore := chat.HasMore()
	hasMoreNewer := chat.HasMoreNewer()
	a.mu.RUnlock()

	rows := a.messageRows(all, statuses)
	a.setState(func(s *view.State) {
		s.Messages = rows
		s.HasMoreMessages = hasMore
		s.HasMoreNewer = hasMoreNewer
		s.TodayKey = domain.TodayKey(time.Now(), time.Local)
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
	// 有服务端已读位置就锁定该会话在已读处：实时新消息不再拉走视图。
	readID := a.readPositionOf(id)
	a.mu.Lock()
	if chat := a.chats[id]; chat != nil {
		if readID > 0 {
			chat.PinAtRead(readID)
		} else {
			chat.UnpinAtRead()
		}
	}
	a.mu.Unlock()
	// 有服务端已读位置、且缓存里没有含已读位置的消息时，先清空消息区并显示
	// 加载态，避免先闪一下最新页再跳回已读处；等 fetch_history 直接渲染已读位置。
	if readID > 0 && !a.cacheHasAround(id, readID) {
		a.mu.Lock()
		if chat := a.chats[id]; chat != nil {
			chat.AppendHistory(nil) // 无-op，确保 chat 存在；实际清空由 loadHistory 处理
			chat.SetHasMore(false)
			chat.SetHasMoreNewer(false)
		}
		a.mu.Unlock()
		a.setState(func(s *view.State) {
			s.Messages = nil
			s.HasMoreMessages = false
			s.HasMoreNewer = false
			s.MessagesLoading = true
		})
	} else {
		a.loadHistory(id)
	}

	a.runAsync("app.fetch_history", func() {
		c, err := a.ensureClient()
		if err != nil {
			return
		}
		if err := c.Start(a.ctx); err != nil {
			return
		}
		readID := a.readPositionOf(id)
		fetch := func() ([]*domain.Message, error) {
			if readID > 0 {
				// 参照 Telegram Desktop：以「第一条未读」(readID+1) 为中心，
				// 上下各取半页，未读首条位于窗口中部。不依赖本地缓存。
				return c.HistoryAround(a.ctx, id, readID+1, pageSize*loadHistoryPages)
			}
			return c.History(a.ctx, id, pageSize)
		}
		msgs, err := fetch()
		if err != nil {
			// 冷启动时 Dialogs 可能尚未完成，peer 缓存为空导致首拉失败。
			// 主动拉一次会话列表补齐 peer，再重试一次历史。
			slog.Debug("history first attempt failed, refreshing dialogs", "action", "app.fetch_history",
				"chat_id", id, "err", err)
			if entries, dErr := c.Dialogs(a.ctx); dErr == nil {
				_ = a.st.SaveChats(dialogEntriesToRecords(entries))
				msgs, err = fetch()
			}
			if err != nil {
				slog.Warn("fetch history failed, showing cache", "action", "app.fetch_history",
					"chat_id", id, "err", err)
				// 网络失败：退出加载态并回退缓存，避免一直卡在「正在加载」。
				a.setState(func(s *view.State) { s.MessagesLoading = false })
				a.loadHistory(id)
				return
			}
		}
		// 补齐发送者资料：History 只返回消息，用户实体需要单独拉取，
		// 否则群聊里无法解析发送者昵称与头像。
		a.ensureSenders(c, msgs)
		if err := a.saveMessages(msgs...); err != nil {
			slog.Warn("save history failed", "action", "app.fetch_history",
				"chat_id", id, "count", len(msgs), "err", err)
		}
		a.mu.RLock()
		selected := a.state.SelectedChatID
		a.mu.RUnlock()
		if selected != id {
			return
		}
		// 用刚取到的消息直接作为当前窗口（而不是再从缓存读最新页），
		// 保证停在已读位置而不是最新。hasMoreNewer：已读位置之后还有未读。
		a.mu.Lock()
		if chat := a.chats[id]; chat != nil {
			chat.AppendHistory(msgs)
			chat.SetHasMore(len(msgs) >= pageSize)
			// 以未读首条为中心加载：窗口里还有未读（末条 >= 未读首条）说明下面还有更多。
			chat.SetHasMoreNewer(readID > 0 && len(msgs) > 0 &&
				int64(msgs[len(msgs)-1].ID) >= readID+1)
		}
		a.mu.Unlock()
		// 清掉加载态再渲染，避免闪现。
		a.setState(func(s *view.State) { s.MessagesLoading = false })
		a.refreshMessages(id)
	})
}

// OnSendText 先乐观显示 Sending，再异步发送（AC-05）。
func (a *App) OnSendText(chatID int64, text string) {
	text = strings.TrimSpace(text)
	if chatID == 0 || text == "" {
		return
	}
	localID := int64(a.localID.Add(-1))
	a.mu.Lock()
	// 自己发消息：解除已读锁定，确保能看到刚发出的内容与最新消息。
	if chat := a.chats[chatID]; chat != nil {
		chat.UnpinAtRead()
		chat.QueuePending(localID, text, time.Now())
	}
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("optimistic message inserted", "action", "app.send_text",
		"chat_id", chatID, "message_id", localID, "text_len", len(text))

	a.runAsync("app.send_text", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.markPendingFailed(chatID, localID, err)
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.markPendingFailed(chatID, localID, err)
			return
		}
		sent, err := c.SendText(a.ctx, chatID, text)
		if err != nil {
			a.markPendingFailed(chatID, localID, err)
			return
		}
		if err := a.saveMessages(sent); err != nil {
			slog.Error("save sent message failed", "action", "app.send_text",
				"chat_id", chatID, "err", err)
		}
		a.mu.Lock()
		if chat := a.chats[chatID]; chat != nil {
			chat.RemovePending(localID)
			chat.AppendHistory([]*domain.Message{sent})
		}
		a.mu.Unlock()
		a.refreshMessages(chatID)
	})
}

// markPendingFailed 将指定本地乐观消息标记为失败（下沉到 domain.Chat.MarkFailed）。
func (a *App) markPendingFailed(chatID, id int64, cause error) {
	a.mu.Lock()
	if chat := a.chats[chatID]; chat != nil {
		chat.MarkFailed(id)
	}
	a.mu.Unlock()
	slog.Warn("message marked failed", "action", "app.send_text",
		"chat_id", chatID, "message_id", id, "err", cause)
	a.refreshMessages(chatID)
}

// handleUpdate 处理实时消息：写缓存、更新列表、移除匹配乐观消息。
// 单会话状态由 domain.Chat 承担，app 只做编排。
func (a *App) handleUpdate(chatID int64, msg *domain.Message) {
	if msg == nil || msg.ID <= 0 {
		return
	}
	id := msg.ChatID
	if id == 0 {
		id = chatID
	}
	if err := a.saveMessages(msg); err != nil {
		slog.Warn("save update failed", "action", "app.update", "chat_id", id, "err", err)
	}
	a.mu.Lock()
	chat := a.chats[id]
	if chat == nil {
		chat = domain.NewChat(id, "", "")
		a.chats[id] = chat
	}
	pinned := chat.IsPinnedAtRead()
	windowChanged := chat.ApplyUpdate(msg)
	// 移除匹配的乐观消息（文本相同且为发出）。
	for _, pm := range chat.PendingMessages() {
		if pm.Out && pm.Text == msg.Text {
			chat.RemovePending(int64(pm.ID))
		}
	}
	selected := a.state.SelectedChatID
	a.mu.Unlock()
	a.applyChatFilter()
	if selected == id && !pinned && windowChanged {
		a.refreshMessages(id)
	}
	slog.Info("app update persisted", "action", "app.update", "chat_id", id, "message_id", msg.ID, "pinned_at_read", pinned)
}

// OnLoadEarlier 向上翻页：按最早消息 ID 向前取，不足时向服务端补。
func (a *App) OnLoadEarlier(chatID int64) {
	a.mu.RLock()
	var current []*domain.Message
	if chat := a.chats[chatID]; chat != nil {
		current = chat.Window()
	}
	a.mu.RUnlock()
	var beforeID int
	for i := range current {
		if current[i].ID > 0 {
			beforeID = current[i].ID
			break
		}
	}
	if beforeID == 0 {
		return
	}
	var older []*domain.Message
	if a.cache != nil {
		got, err := a.cache.LoadBefore(a.ctx, chatID, beforeID, pageSize)
		if err == nil {
			older = a.decodeCached(got)
		}
	}
	if len(older) >= pageSize {
		a.finishLoadEarlier(chatID, older)
		return
	}
	a.runAsync("app.load_earlier", func() {
		client, clientErr := a.ensureClient()
		if clientErr != nil {
			a.finishLoadEarlier(chatID, older)
			return
		}
		if startErr := client.Start(a.ctx); startErr != nil {
			a.finishLoadEarlier(chatID, older)
			return
		}
		beforeDate := int64(0)
		if len(current) > 0 {
			beforeDate = current[0].Date
		}
		remote, remoteErr := client.HistoryBefore(a.ctx, chatID, beforeDate, pageSize)
		if remoteErr != nil {
			slog.Warn("fetch earlier from server failed", "action", "app.load_earlier",
				"chat_id", chatID, "err", remoteErr)
		} else if len(remote) > 0 {
			if saveErr := a.saveMessages(remote...); saveErr != nil {
				slog.Warn("save fetched earlier failed", "action", "app.load_earlier",
					"chat_id", chatID, "err", saveErr)
			}
			older = appendUnique(remote, older...)
		}
		a.finishLoadEarlier(chatID, older)
	})
}

func (a *App) finishLoadEarlier(chatID int64, older []*domain.Message) {
	a.mu.Lock()
	chat := a.chats[chatID]
	if chat == nil {
		chat = domain.NewChat(chatID, "", "")
		a.chats[chatID] = chat
	}
	chat.AppendHistory(older)
	chat.SetHasMore(len(older) >= pageSize)
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app earlier messages loaded", "action", "app.load_earlier",
		"chat_id", chatID, "count", len(older))
}

// OnLoadNewer 向下翻页：按最新消息 ID 向后取，本地不足时向服务端拉。
func (a *App) OnLoadNewer(chatID int64) {
	// 用户主动往下翻：解除已读锁定，之后随最新消息滚动。
	a.mu.Lock()
	if chat := a.chats[chatID]; chat != nil {
		chat.UnpinAtRead()
	}
	a.mu.Unlock()
	a.mu.RLock()
	var current []*domain.Message
	if chat := a.chats[chatID]; chat != nil {
		current = chat.Window()
	}
	a.mu.RUnlock()
	var afterID int
	for i := len(current) - 1; i >= 0; i-- {
		if current[i].ID > 0 {
			afterID = current[i].ID
			break
		}
	}
	if afterID == 0 {
		return
	}
	var newer []*domain.Message
	if a.cache != nil {
		got, err := a.cache.LoadAfter(a.ctx, chatID, afterID, pageSize)
		if err == nil {
			newer = a.decodeCached(got)
		}
	}
	if len(newer) >= pageSize {
		a.finishLoadNewer(chatID, newer)
		return
	}
	a.runAsync("app.load_newer", func() {
		client, clientErr := a.ensureClient()
		if clientErr != nil {
			a.finishLoadNewer(chatID, newer)
			return
		}
		if startErr := client.Start(a.ctx); startErr != nil {
			a.finishLoadNewer(chatID, newer)
			return
		}
		remote, remoteErr := client.HistoryAfter(a.ctx, chatID, int64(afterID), pageSize)
		if remoteErr != nil {
			slog.Warn("fetch newer from server failed", "action", "app.load_newer",
				"chat_id", chatID, "err", remoteErr)
		} else if len(remote) > 0 {
			if saveErr := a.saveMessages(remote...); saveErr != nil {
				slog.Warn("save fetched newer failed", "action", "app.load_newer",
					"chat_id", chatID, "err", saveErr)
			}
			newer = appendUnique(newer, remote...)
		}
		a.finishLoadNewer(chatID, newer)
	})
}

func (a *App) finishLoadNewer(chatID int64, newer []*domain.Message) {
	a.mu.Lock()
	chat := a.chats[chatID]
	if chat == nil {
		chat = domain.NewChat(chatID, "", "")
		a.chats[chatID] = chat
	}
	chat.AppendHistory(newer)
	chat.SetHasMoreNewer(len(newer) >= pageSize)
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app newer messages loaded", "action", "app.load_newer",
		"chat_id", chatID, "count", len(newer))
}

// OnSearch 与 OnFilter 只改 app 持有的过滤条件，再重算会话快照。
func (a *App) OnSearch(query string) {
	a.mu.Lock()
	a.search = strings.ToLower(strings.TrimSpace(query))
	a.mu.Unlock()
	a.applyChatFilter()
}

func (a *App) OnFilter(filter view.ChatFilter) {
	a.mu.Lock()
	a.filter = filter
	a.mu.Unlock()
	a.applyChatFilter()
}
