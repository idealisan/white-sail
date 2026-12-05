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

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// cacheRenderDir 是缓存内容渲染用的临时目录（data/cache/render/），可丢弃。
const cacheRenderDir = "render"

// loadChats 读取本地会话与最后一条消息（来自缓存），供列表展示。
func (a *App) loadChats() {
	start := time.Now()
	chats, err := a.st.Chats()
	if err != nil {
		a.fail("app.load_chats", err, "读取会话列表失败")
		return
	}
	last := make(map[int64]*tg.Message, len(chats))
	for _, c := range chats {
		if c.LastMessageID <= 0 || a.cache == nil {
			continue
		}
		m, err := a.cache.LastMessage(a.ctx, c.ID, int(c.LastMessageID))
		if err != nil || m == nil {
			// 缓存失效：置 0，等网络刷新。
			c.LastMessageID = 0
			continue
		}
		last[c.ID] = m
	}
	contacts := make([]view.ContactRow, 0, len(chats))
	for _, chat := range chats {
		if chat.Type == "private" {
			contacts = append(contacts, a.contactRowFrom(chat))
		}
	}
	a.mu.Lock()
	a.allChats = chats
	a.lastMessages = last
	a.mu.Unlock()
	// 先把缓存里的头像接上，再渲染首个快照（含联系人、会话列表）。
	a.loadAvatarPaths(chats)
	contacts = contacts[:0]
	for _, chat := range chats {
		if chat.Type == "private" {
			contacts = append(contacts, a.contactRowFrom(chat))
		}
	}
	a.setState(func(snapshot *view.State) { snapshot.Contacts = contacts })
	a.applyChatFilter()
	a.syncAvatars(chats)
	slog.Info("app chats loaded", "action", "app.load_chats", "count", len(chats),
		"duration_ms", time.Since(start).Milliseconds())
}

// ensureSenders 批量补齐消息发送者资料，供群聊解析昵称与头像。
// 只记录 ID 等元数据，不打印用户名或消息内容。
func (a *App) ensureSenders(c telegram.Client, msgs []*tg.Message) {
	ids := make([]int64, 0, len(msgs))
	seen := make(map[int64]bool)
	for _, m := range msgs {
		if m == nil {
			continue
		}
		id := domain.SenderID(m)
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	// 先从缓存库补齐内存里没有的发送者（docs/026 §3 / §6：群聊发送者解析基于
	// 缓存的 tg.User），这样离线或冷启动时也能显示昵称，只有缓存也缺失的才走网络。
	a.mu.RLock()
	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if a.users[id] == nil {
			missing = append(missing, id)
		}
	}
	a.mu.RUnlock()
	network := a.fillSendersFromCache(missing)
	if len(network) == 0 {
		return
	}
	missing = network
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
		if err := a.cache.SaveUsers(a.ctx, users...); err != nil {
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

// fillSendersFromCache 从缓存库读取发送者资料填入内存，返回缓存里也没有的 ID。
func (a *App) fillSendersFromCache(ids []int64) []int64 {
	if a.cache == nil || len(ids) == 0 {
		return ids
	}
	missing := make([]int64, 0, len(ids))
	found := make([]*tg.User, 0, len(ids))
	for _, id := range ids {
		u, ok, err := a.cache.FindUser(a.ctx, id)
		if err != nil {
			slog.Debug("读取缓存发送者失败", "action", "app.senders", "user_id", id, "err", err)
		}
		if ok && u != nil {
			found = append(found, u)
			continue
		}
		missing = append(missing, id)
	}
	if len(found) > 0 {
		a.mu.Lock()
		for _, u := range found {
			a.users[u.ID] = u
		}
		a.mu.Unlock()
	}
	return missing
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
		a.mu.Lock()
		a.users[u.ID] = u
		a.mu.Unlock()
		a.setState(func(s *view.State) {
			if name := domain.DisplayName(u); name != "" {
				s.Account.DisplayName = name
			}
			if h := domain.Handle(u); h != "" {
				s.Account.Username = h
			}
			if phone, ok := u.GetPhone(); ok && phone != "" {
				s.Account.Phone = domain.MaskedPhone(u)
				s.Account.PhoneFull = phone
			}
			s.Account.AvatarColor = domain.UserAvatarColor(u)
		})
		if path, avatarErr := a.downloadAvatar(u.ID, true); avatarErr != nil {
			slog.Debug("self avatar unavailable", "action", "app.self_profile", "err", avatarErr)
		} else if path != "" {
			a.setState(func(s *view.State) { s.Account.AvatarPath = path })
		}
	})
}

// avatarPathFor 返回已缓存的会话头像文件路径；没有时返回空串。
// loadAvatarPaths 在启动时把缓存库里的头像写进渲染目录并记下路径，让首屏
// 直接用缓存里的头像（不再等 syncAvatars 逐个走网络）。
// 之前启动时 avatars 映射是空的，contactRowFrom / messageRows 都拿不到路径，
// 界面先画首字占位，直到 syncAvatars 重新下载才补上——看起来像「缓存没生效」。
func (a *App) loadAvatarPaths(chats []store.ChatRecord) {
	if a.cache == nil || len(chats) == 0 {
		return
	}
	loaded := 0
	for _, chat := range chats {
		id := avatarCacheID(chat.ID)
		data, ok, err := a.cache.LoadFile(a.ctx, id)
		if err != nil || !ok || len(data) == 0 {
			continue
		}
		path := a.avatarTempPath(id)
		// 渲染文件已存在且大小一致时直接复用，避免每次启动重写全部头像。
		if info, statErr := os.Stat(path); statErr == nil && info.Size() == int64(len(data)) {
			a.mu.Lock()
			a.avatars[chat.ID] = path
			a.mu.Unlock()
			loaded++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			continue
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			continue
		}
		a.mu.Lock()
		a.avatars[chat.ID] = path
		a.mu.Unlock()
		loaded++
	}
	// 只记数量与耗时，不记录任何头像内容或 peer 资料。
	slog.Info("头像缓存已载入", "action", "app.avatars", "count", loaded)
}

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

// avatarCacheID 是头像在缓存库 file 表里的 ID（docs/026 §4.3）：
// 用户 / 群组 / 频道的头像都属于 photo 来源，档位固定 "a"（小图）。
func avatarCacheID(chatID int64) string {
	return "photo:" + strconv.FormatInt(chatID, 10) + ":a"
}

// downloadAvatar 取得头像并写进缓存库；命中缓存时直接返回本地文件路径。
//
// 头像缓存走 cache 的 file 表（≥16 KB 落 cache/files/avatars/，<16 KB 进库），
// 与消息缩略图共用同一套容量统计与淘汰（docs/026 §6）。
func (a *App) downloadAvatar(chatID int64, self bool) (string, error) {
	id := avatarCacheID(chatID)
	path := ""
	if data, ok, err := a.cache.LoadFile(a.ctx, id); err != nil {
		slog.Debug("读取头像缓存失败", "action", "app.avatars", "chat_id", chatID, "err", err)
	} else if ok && len(data) > 0 {
		path = a.avatarTempPath(id)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return "", fmt.Errorf("写临时头像文件: %w", err)
		}
	}
	if path != "" {
		if !self {
			a.mu.Lock()
			a.avatars[chatID] = path
			a.mu.Unlock()
		}
		return path, nil
	}
	photoID := int64(0)
	if c, err := a.ensureClient(); err != nil {
		// 拿不到客户端时仍允许用缓存里的 photo ID 下载（photo ID 足够构造文件位置）。
		slog.Debug("头像客户端不可用", "action", "app.avatars", "chat_id", chatID, "err", err)
	} else if err := c.Start(a.ctx); err != nil {
		slog.Debug("头像客户端未就绪", "action", "app.avatars", "chat_id", chatID, "err", err)
	} else {
		photoID = c.PhotoID(a.ctx, chatID)
	}
	if photoID == 0 {
		return "", nil
	}
	cl, err := a.ensureClient()
	if err != nil {
		return "", err
	}
	if err := cl.Start(a.ctx); err != nil {
		return "", err
	}
	data, err := cl.Avatar(a.ctx, chatID)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}
	entry := cache.FileEntry{
		ID:         id,
		PeerID:     chatID,
		Source:     "photo",
		TelegramID: photoID,
		SizeKind:   "a",
		SizeBytes:  int64(len(data)),
	}
	if err := a.cache.SaveFile(a.ctx, entry, data); err != nil {
		slog.Debug("保存头像缓存失败", "action", "app.avatars", "chat_id", chatID, "err", err)
	}
	path = a.avatarTempPath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("创建头像渲染目录: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("写临时头像文件: %w", err)
	}
	if !self {
		a.mu.Lock()
		a.avatars[chatID] = path
		a.mu.Unlock()
	}
	// 写入后检查容量上限，超限异步淘汰（docs/026 §7）。
	a.checkCacheAfterWrite()
	return path, nil
}

// avatarTempPath 是渲染层可直接引用的头像文件路径。
// 缓存库里的内容读出来之后写到 data/cache/render/ 下；该目录属于可丢弃缓存，
// 清空缓存时会一起重建（§10）。
func (a *App) avatarTempPath(id string) string {
	name := strings.NewReplacer(":", "-", "/", "-").Replace(id) + ".jpg"
	return filepath.Join(a.dataDir, cacheRenderDir, name)
}

// checkCacheAfterWrite 在文件写入后异步检查上限，避免每次下载都同步统计目录。
func (a *App) checkCacheAfterWrite() {
	go func() {
		a.enforceCacheLimit()
		a.refreshCacheSize()
	}()
}

// syncAvatars 在后台补齐缺失的头像；失败只影响占位图，不影响主流程。
func (a *App) syncAvatars(chats []store.ChatRecord) {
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
				// 头像下载完立即推一次快照；两处都会整表重建，回调内刷新另一处没必要。
				a.refreshAvatars()
			}(chat.ID)
		}
		wg.Wait()
	}()
}

// refreshContacts 重建联系人列表，让新下载的头像立即生效。
func (a *App) refreshContacts() {
	a.mu.RLock()
	chats := append([]store.ChatRecord(nil), a.allChats...)
	a.mu.RUnlock()
	contacts := make([]view.ContactRow, 0, len(chats))
	for _, chat := range chats {
		if chat.Type == "private" {
			contacts = append(contacts, a.contactRowFrom(chat))
		}
	}
	a.setState(func(s *view.State) { s.Contacts = contacts })
}

// refreshAvatars 在头像下载完成后刷新与会话相关的两个列表（会话列表 + 联系人），
// 并同步当前会话消息里的发送者头像。
func (a *App) refreshAvatars() {
	a.refreshContacts()
	a.applyChatFilter()
	a.mu.RLock()
	selected := a.state.SelectedChatID
	a.mu.RUnlock()
	if selected != 0 {
		a.refreshMessages(selected)
	}
}

// applyChatFilter 在 state 的会话副本上做标题搜索与未读 / 群组过滤。
func (a *App) applyChatFilter() {
	a.mu.RLock()
	chats := append([]store.ChatRecord(nil), a.allChats...)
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
		if filter == view.FilterGroups && c.Type == "private" {
			continue
		}
		rows = append(rows, a.chatRowFrom(c, last[c.ID], now))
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
	for _, c := range a.allChats {
		if c.ID == chatID {
			return c.ReadInboxMaxID
		}
	}
	return 0
}

// loadHistoryPages 是打开会话时从已读位置往前预加载的页数：多加载几页，
// 让用户打开就能往上翻看历史，而不是到了已读位置上方就断了。
const loadHistoryPages = 3

// loadHistory 先读缓存，离线也能先看到历史（AC-10）。
// 若会话有服务端已读位置（read_inbox_max_id），从该位置往前多加载几页，
// 让 UI 停在已读处并能继续向上翻；其后的未读消息通过向下翻页到达。
func (a *App) loadHistory(chatID int64) {
	var msgs []*tg.Message
	hasMoreNewer := false
	if a.cache != nil {
		got, err := a.cache.History(a.ctx, chatID, pageSize)
		if err == nil {
			msgs = got
		}
		// 已读位置早于最新页最早一条：说明最新页之后的未读不应默认展示。
		// 从已读位置往前多加载几页，停在已读处。
		if readID := a.readPositionOf(chatID); readID > 0 && len(msgs) > 0 &&
			readID < int64(msgs[0].ID) {
			if page, err := a.cache.LoadBefore(a.ctx, chatID, int(readID)+1, pageSize*loadHistoryPages); err == nil && len(page) > 0 {
				msgs = page
				hasMoreNewer = true
			}
		}
	}
	a.mu.Lock()
	a.history[chatID] = msgs
	a.hasMore[chatID] = len(msgs) >= pageSize
	a.hasMoreNewer[chatID] = hasMoreNewer
	a.mu.Unlock()
	a.setState(func(s *view.State) { s.MessagesLoading = false })
	// 从缓存补齐已知发送者（同步、只查本地），保证从缓存渲染的群聊头像/昵称为空时
	// 能尽量恢复；网络补全由 fetch_history 路径负责，避免无谓后台 goroutine。
	a.fillSendersForMessages(msgs)
	a.refreshMessages(chatID)
}

// fillSendersForMessages 用缓存里已有的用户资料补齐消息发送者，缺的留空（首字母占位）。
func (a *App) fillSendersForMessages(msgs []*tg.Message) {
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
		id := domain.SenderID(m)
		if id <= 0 || users[id] != nil {
			continue
		}
		if u, ok, err := a.cache.FindUser(a.ctx, id); err == nil && ok && u != nil {
			a.mu.Lock()
			a.users[id] = u
			a.mu.Unlock()
		}
	}
}

// refreshMessages 合并缓存消息与内存中的乐观消息，转成 view.MessageRow。
func (a *App) refreshMessages(chatID int64) {
	a.mu.RLock()
	if a.state.SelectedChatID != chatID {
		a.mu.RUnlock()
		return
	}
	cached := append([]*tg.Message(nil), a.history[chatID]...)
	pendingMsgs := append([]pendingMsg(nil), a.pending[chatID]...)
	hasMore := a.hasMore[chatID]
	hasMoreNewer := a.hasMoreNewer[chatID]
	a.mu.RUnlock()

	all := append([]*tg.Message(nil), cached...)
	statuses := make(map[int]view.MessageStatus)
	for _, p := range pendingMsgs {
		all = append(all, p.msg)
		statuses[p.msg.ID] = p.status
	}
	sort.SliceStable(all, func(i, j int) bool { return domain.Before(all[i], all[j]) })
	rows := a.messageRows(all, statuses)
	a.setState(func(s *view.State) {
		s.Messages = rows
		s.HasMoreMessages = hasMore
		s.HasMoreNewer = hasMoreNewer
		s.TodayKey = domain.TodayKey(time.Now(), time.Local)
	})
	// 给当前会话可见的媒体消息安排缩略图（命中缓存立即可见，未命中异步下载）。
	a.thumbs.ScheduleAll(a.ctx, chatID, all)
}

// OnSelectChat 先渲染缓存，再异步拉取服务端历史并刷新（AC-04）。
func (a *App) OnSelectChat(id int64) {
	slog.Info("app select chat", "action", "app.select_chat", "chat_id", id)
	// 切换会话时一次性推送：选中会话 + 目标会话的草稿（docs/026 §3），
	// 避免先推空草稿把刚回填的内容又覆盖掉。
	draftText := a.draftText(id)
	slog.Info("app chat selected", "action", "app.select_chat", "chat_id", id, "draft_len", len(draftText), "renderer", a.renderer != nil)
	a.setState(func(s *view.State) {
		s.SelectedChatID = id
		s.ChatInfoPanel = false
		s.Error = ""
		s.DraftText = draftText
	})
	// 有服务端已读位置就锁定该会话在已读处：实时新消息不再拉走视图。
	readID := a.readPositionOf(id)
	a.mu.Lock()
	if readID > 0 {
		a.pinnedAtRead[id] = true
	} else {
		delete(a.pinnedAtRead, id)
	}
	// 切换会话先重置「锚定最新」标记，等界面首帧上报当前停靠位置；避免刚
	// 切过去、还没渲染时沿用上一个会话的值而把实时消息误加进窗口。
	a.viewAtEnd[id] = false
	a.mu.Unlock()
	// 有服务端已读位置、且缓存里没有含已读位置的消息时，先清空消息区并显示
	// 加载态，避免先闪一下最新页再跳回已读处；等 fetch_history 直接渲染已读位置。
	// 注意只清当前选中会话的消息区，否则会把刚推送的草稿一起覆盖掉。
	if readID > 0 && !a.cacheHasAround(id, readID) {
		a.mu.Lock()
		a.history[id] = nil
		a.hasMore[id] = false
		a.hasMoreNewer[id] = false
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
		fetch := func() ([]*tg.Message, error) {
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
				a.cacheDialogEntities(entries)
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
		if a.cache != nil {
			if err := a.cache.SaveMessages(a.ctx, msgs...); err != nil {
				slog.Warn("save history failed", "action", "app.fetch_history",
					"chat_id", id, "count", len(msgs), "err", err)
			}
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
		a.history[id] = msgs
		a.hasMore[id] = len(msgs) >= pageSize
		// 以未读首条为中心加载：窗口里还有未读（末条 >= 未读首条）说明下面还有更多。
		a.hasMoreNewer[id] = readID > 0 && len(msgs) > 0 &&
			int64(msgs[len(msgs)-1].ID) >= readID+1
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
	msg := &tg.Message{
		ID:      int(a.localID.Add(-1)),
		Message: text,
		Date:    int(time.Now().Unix()),
		Out:     true,
		PeerID:  peerIDFor(chatID),
	}
	// 写主库 outbox：进程中途退出时失败消息仍能在重启后恢复（docs/026 §3）。
	localID := a.saveOutboxSending(chatID, text, msg.Date)
	a.mu.Lock()
	// 自己发消息：解除已读锁定，确保能看到刚发出的内容与最新消息。
	delete(a.pinnedAtRead, chatID)
	a.pending[chatID] = append(a.pending[chatID], pendingMsg{
		msg: msg, status: view.MessageSending, localID: localID,
	})
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("optimistic message inserted", "action", "app.send_text",
		"chat_id", chatID, "message_id", msg.ID, "text_len", len(text))
	a.sendPending(chatID, int64(msg.ID), localID, text)
}

// sendPending 异步发送一条本地乐观消息（首次发送与重试共用）。
// 成功写缓存并删除 outbox；失败标记为 failed 并保留 outbox，供重启后重试。
func (a *App) sendPending(chatID, messageID, localID int64, text string) {
	a.runAsync("app.send_text", func() {
		c, err := a.ensureClient()
		if err != nil {
			a.markPendingFailed(chatID, messageID, localID, text, err)
			return
		}
		if err := c.Start(a.ctx); err != nil {
			a.markPendingFailed(chatID, messageID, localID, text, err)
			return
		}
		sent, err := c.SendText(a.ctx, chatID, text)
		if err != nil {
			a.markPendingFailed(chatID, messageID, localID, text, err)
			return
		}
		if a.cache != nil {
			if err := a.cache.SaveMessages(a.ctx, sent); err != nil {
				slog.Error("save sent message failed", "action", "app.send_text",
					"chat_id", chatID, "err", err)
			}
		}
		a.removePending(chatID, messageID)
		a.deleteOutbox(localID)
		a.mu.Lock()
		a.history[chatID] = appendUnique(a.history[chatID], sent)
		a.mu.Unlock()
		a.refreshMessages(chatID)
	})
}

// peerIDFor 按 chatID 构造 peer（私聊用户 / 群 / 频道的 ID 空间暂统一按 chat）。
func peerIDFor(chatID int64) tg.PeerClass {
	return &tg.PeerChat{ChatID: chatID}
}

func (a *App) removePending(chatID, id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	items := a.pending[chatID]
	out := items[:0]
	for _, p := range items {
		if int64(p.msg.ID) != id {
			out = append(out, p)
		}
	}
	a.pending[chatID] = out
}

func (a *App) markPendingFailed(chatID, id, localID int64, text string, cause error) {
	a.mu.Lock()
	items := a.pending[chatID]
	for i := range items {
		if int64(items[i].msg.ID) == id {
			items[i].status = view.MessageFailed
		}
	}
	a.mu.Unlock()
	a.markOutboxFailed(chatID, localID, text)
	slog.Warn("message marked failed", "action", "app.send_text",
		"chat_id", chatID, "message_id", id, "err", cause)
	a.refreshMessages(chatID)
}

// handleUpdate 处理实时消息：写缓存、更新列表摘要、移除匹配乐观消息。
//
// 参照 tdesktop 的 loadedAtBottom：只有「用户当前锚定在最新一条」（贴底且
// 下方无更多）时，才把新消息追加进当前消息窗口；否则只写本地缓存并更新会话
// 列表摘要 / 未读，不把内容塞进缓冲区、不重排消息区。这样持续刷消息不会让
// 内存窗口无端增长，也不会把正在看历史的用户拉走。
func (a *App) handleUpdate(chatID int64, msg *tg.Message) {
	if msg == nil || msg.ID <= 0 {
		return
	}
	id := domain.ChatID(msg)
	if id == 0 {
		id = chatID
	}
	if a.cache != nil {
		if err := a.cache.SaveMessages(a.ctx, msg); err != nil {
			slog.Warn("save update failed", "action", "app.update", "chat_id", id, "err", err)
		}
	}
	a.mu.Lock()
	// 锚定最新一条：新消息进窗口；否则只更新摘要、hasMoreNewer 提示下方有新内容。
	atEnd := a.viewAtEnd[id] && !a.pinnedAtRead[id]
	if atEnd {
		a.history[id] = appendUnique(a.history[id], msg)
	} else if a.state.SelectedChatID == id && len(a.history[id]) > 0 {
		a.hasMoreNewer[id] = true
	}
	// 移除匹配的乐观消息（文本相同且为发出）；对应的 outbox 记录也已发出，一并删除。
	items := a.pending[id]
	out := items[:0]
	var sentLocal int64
	for _, p := range items {
		if p.msg.Out && p.msg.Message == msg.Message {
			sentLocal = p.localID
			continue
		}
		out = append(out, p)
	}
	a.pending[id] = out
	if msg.Date > 0 {
		for i := range a.allChats {
			if a.allChats[i].ID == id {
				a.allChats[i].SortKey = int64(msg.Date)
				a.allChats[i].LastMessageID = int64(msg.ID)
				break
			}
		}
	}
	a.lastMessages[id] = msg
	selected := a.state.SelectedChatID
	hasNewer := a.hasMoreNewer[id]
	a.mu.Unlock()
	a.deleteOutbox(sentLocal)
	a.applyChatFilter()
	// 只有锚定最新时消息区才需要随新消息刷新；否则仅更新「下方有新消息」
	// 状态（供到底时重新加载），不重排用户当前正在看的内容。
	if selected == id {
		if atEnd {
			a.refreshMessages(id)
		} else if hasNewer {
			a.setState(func(s *view.State) { s.HasMoreNewer = true })
		}
	}
	slog.Info("app update persisted", "action", "app.update", "chat_id", id,
		"message_id", msg.ID, "at_end", atEnd, "has_newer", hasNewer)
}

// OnViewAtEnd 由界面上报当前是否锚定在会话最新一条（贴底且下方无更多）。
// 参照 tdesktop 的 loadedAtBottom，决定实时新消息是否直接追加进消息窗口。
func (a *App) OnViewAtEnd(chatID int64, atEnd bool) {
	a.mu.Lock()
	a.viewAtEnd[chatID] = atEnd
	a.mu.Unlock()
}

// OnLoadEarlier 向上翻页：按最早消息 ID 向前取，不足时向服务端补。
func (a *App) OnLoadEarlier(chatID int64) {
	a.mu.RLock()
	current := append([]*tg.Message(nil), a.history[chatID]...)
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
	var older []*tg.Message
	if a.cache != nil {
		got, err := a.cache.LoadBefore(a.ctx, chatID, beforeID, pageSize)
		if err == nil {
			older = got
		}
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
		// 按消息 ID 取紧邻的更早一页（参照 tdesktop：offset_id = minMsgId）。
		// 早先用 current[0].Date 按日期翻页，会在日期边界跳过中间消息，
		// 造成「9 月直接跳到 12 月」的不连续。
		remote, remoteErr := client.HistoryBefore(a.ctx, chatID, int64(beforeID), pageSize)
		if remoteErr != nil {
			slog.Warn("fetch earlier from server failed", "action", "app.load_earlier",
				"chat_id", chatID, "err", remoteErr)
		} else if len(remote) > 0 {
			if a.cache != nil {
				if saveErr := a.cache.SaveMessages(a.ctx, remote...); saveErr != nil {
					slog.Warn("save fetched earlier failed", "action", "app.load_earlier",
						"chat_id", chatID, "err", saveErr)
				}
			}
			// 服务端返回的是紧贴 beforeID 的连续一页：以它为准，不再把稀疏
			// 缓存页混进来（否则两段中间没加载过的月份会被跳过、显示成跳跃）。
			older = remote
		}
		a.finishLoadEarlier(chatID, current, older)
	})
}

func (a *App) finishLoadEarlier(chatID int64, current, older []*tg.Message) {
	a.mu.Lock()
	a.history[chatID] = appendUnique(older, current...)
	a.hasMore[chatID] = len(older) >= pageSize
	a.mu.Unlock()
	a.refreshMessages(chatID)
	slog.Info("app earlier messages loaded", "action", "app.load_earlier",
		"chat_id", chatID, "count", len(older))
}

// OnLoadNewer 向下翻页：按最新消息 ID 向后取，本地不足时向服务端拉。
func (a *App) OnLoadNewer(chatID int64) {
	// 用户主动往下翻：解除已读锁定，之后随最新消息滚动。
	a.mu.Lock()
	delete(a.pinnedAtRead, chatID)
	a.mu.Unlock()
	a.mu.RLock()
	current := append([]*tg.Message(nil), a.history[chatID]...)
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
	a.runAsync("app.load_newer", func() {
		// 参照 tdesktop：往下翻一律向服务端取紧贴 maxMsgId 的更晚一页，
		// 保证与当前窗口连续；缓存只在服务端不可用（离线 / 失败）时兜底。
		// 早先从稀疏缓存取一页直接拼接，会把中间没存过的月份跳过，造成
		// 「9 月直接跳到 12 月」这类不连续。
		var newer []*tg.Message
		client, clientErr := a.ensureClient()
		if clientErr == nil {
			if startErr := client.Start(a.ctx); startErr == nil {
				remote, remoteErr := client.HistoryAfter(a.ctx, chatID, int64(afterID), pageSize)
				if remoteErr != nil {
					slog.Warn("fetch newer from server failed", "action", "app.load_newer",
						"chat_id", chatID, "err", remoteErr)
				} else if len(remote) > 0 {
					if a.cache != nil {
						if saveErr := a.cache.SaveMessages(a.ctx, remote...); saveErr != nil {
							slog.Warn("save fetched newer failed", "action", "app.load_newer",
								"chat_id", chatID, "err", saveErr)
						}
					}
					newer = remote
				}
			}
		}
		if len(newer) == 0 && a.cache != nil {
			// 服务端不可用：用本地缓存兜底，仍按 ID 取紧邻的一页。
			if got, err := a.cache.LoadAfter(a.ctx, chatID, afterID, pageSize); err == nil {
				newer = got
			}
		}
		a.finishLoadNewer(chatID, current, newer)
	})
}

func (a *App) finishLoadNewer(chatID int64, current, newer []*tg.Message) {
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
