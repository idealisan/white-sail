package telegram

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
)

// PeersPage 是一次群成员 / 频道订阅者拉取的分页结果。
type PeersPage struct {
	Users  []*tg.User
	Chats  []tg.ChatClass
	Offset int
	Total  int
	Done   bool
}

// avatarDownloader 是包级下载器：允许 CDN 重定向，避免头像下载失败。
var avatarDownloader = downloader.NewDownloader().WithAllowCDN(true)

// Avatar 下载用户 / 群组 / 频道的头像原始字节。
// peerID 可以是用户 ID、群 ID 或频道 ID；没有头像时返回空切片，不视为错误。
//
// 缓存里没有 photo ID 时先刷新一次会话信息：群组 / 频道的 Dialog 里经常只带
// ChatPhotoEmpty（普通客户端不返回会话头像），必须走 channels.getFullChannel /
// users.getFullUser 才能拿到真实 photo ID，否则头像永远下载不到。
func (c *client) Avatar(ctx context.Context, peerID int64) ([]byte, error) {
	photoID := c.PhotoID(ctx, peerID)
	if photoID == 0 {
		return nil, nil
	}
	p, err := c.peer(peerID)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	location := &tg.InputPeerPhotoFileLocation{Peer: p, PhotoID: photoID, Big: false}
	var buf bytes.Buffer
	if _, err := avatarDownloader.Download(c.raw.API(), location).Stream(ctx, &buf); err != nil {
		slog.Warn("telegram avatar download failed", "peer_id", peerID, "err", err,
			"elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("下载头像: %w", err)
	}
	slog.Debug("telegram avatar downloaded", "peer_id", peerID, "bytes", buf.Len(),
		"elapsed_ms", time.Since(started).Milliseconds())
	return buf.Bytes(), nil
}

// Thumbnail 按文件位置流式下载缩略图原始字节（docs/026 §6）。
// 与头像共用允许 CDN 重定向的下载器；日志只记字节数与耗时。
func (c *client) Thumbnail(ctx context.Context, location tg.InputFileLocationClass) ([]byte, error) {
	started := time.Now()
	var buf bytes.Buffer
	if _, err := avatarDownloader.Download(c.raw.API(), location).Stream(ctx, &buf); err != nil {
		slog.Debug("telegram thumbnail download failed", "err", err,
			"elapsed_ms", time.Since(started).Milliseconds())
		return nil, fmt.Errorf("下载缩略图: %w", err)
	}
	return buf.Bytes(), nil
}

// PhotoID 返回会话 / 用户头像的 photo ID；缓存里没有时刷新一次会话信息。
// 只有拿不到 peer 且本地也没有 photo ID 时才返回 0。
func (c *client) PhotoID(ctx context.Context, peerID int64) int64 {
	c.mu.RLock()
	photoID := c.photos[peerID]
	c.mu.RUnlock()
	if photoID != 0 {
		return photoID
	}
	p, err := c.peer(peerID)
	if err != nil {
		return 0
	}
	return c.refreshPhotoID(ctx, peerID, p)
}

// refreshPhotoID 用 users.getFullUser / channels.getFullChannel 刷新头像 photo ID。
// 反射拿不到完整 peer 时（例如缓存里只有 InputPeer 而缺少 access hash），
// 退化为用 photo ID 构造 InputPhotoFileLocation 下载，不依赖访问哈希。
// 失败返回 0，由调用方按「没有头像」处理。
func (c *client) refreshPhotoID(ctx context.Context, peerID int64, p tg.InputPeerClass) int64 {
	switch in := p.(type) {
	case *tg.InputPeerUser:
		full := &tg.InputUser{UserID: in.UserID, AccessHash: in.AccessHash}
		res, err := c.raw.API().UsersGetFullUser(ctx, full)
		if err != nil {
			slog.Debug("telegram user full failed", "peer_id", peerID, "err", err)
			return 0
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.storeUsersLocked(res.Users)
		c.storeChatsLocked(res.Chats)
		return c.photos[peerID]
	case *tg.InputPeerChannel:
		// 频道 / 超级群的 getFullChannel 需要带 access hash 的 InputChannel，
		// 但 InputPeerChannel 与 InputChannel 字段一致，可直接转换。
		full := &tg.InputChannel{ChannelID: in.ChannelID, AccessHash: in.AccessHash}
		res, err := c.raw.API().ChannelsGetFullChannel(ctx, full)
		if err != nil {
			slog.Debug("telegram channel full failed", "peer_id", peerID, "err", err)
			return 0
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.storeChatsLocked(res.Chats)
		if cf, ok := res.FullChat.(*tg.ChannelFull); ok {
			if photoID := photoIDFromPhoto(cf.ChatPhoto); photoID != 0 {
				c.photos[peerID] = photoID
			}
		}
		return c.photos[peerID]
	default:
		return 0
	}
}

// Users 拉取一组用户资料（昵称、用户名、头像 photo ID），供群成员缓存使用。
func (c *client) Users(ctx context.Context, ids []int64) ([]*tg.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	c.mu.RLock()
	inputs := make([]tg.InputUserClass, 0, len(ids))
	missing := 0
	for _, id := range ids {
		peer, ok := c.peers[id].(*tg.InputPeerUser)
		if !ok {
			missing++
			continue
		}
		inputs = append(inputs, &tg.InputUser{UserID: peer.UserID, AccessHash: peer.AccessHash})
	}
	c.mu.RUnlock()
	if missing > 0 {
		slog.Debug("telegram users lookup skipped", "missing", missing)
	}
	if len(inputs) == 0 {
		return nil, nil
	}
	res, err := c.raw.API().UsersGetUsers(ctx, inputs)
	if err != nil {
		slog.Warn("telegram users fetch failed", "count", len(inputs), "err", err)
		return nil, fmt.Errorf("读取用户资料: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.storeUsersLocked(res)
	out := make([]*tg.User, 0, len(res))
	for _, uc := range res {
		if u, ok := uc.(*tg.User); ok {
			out = append(out, u)
		}
	}
	return out, nil
}

// Peers 分页拉取群成员或频道订阅者，供群聊 / 频道消息头像与昵称使用。
// 频道与超级群统一走 channels.getParticipants（搜成员用 Search 过滤器，
// 否则用 Recent 过滤器）；普通群组暂不支持，直接返回完成。
func (c *client) Peers(ctx context.Context, chatID int64, offset, limit int, query string) (PeersPage, error) {
	p, err := c.peer(chatID)
	if err != nil {
		return PeersPage{}, err
	}
	peer, ok := p.(*tg.InputPeerChannel)
	if !ok {
		return PeersPage{Done: true}, nil
	}
	if limit <= 0 {
		limit = 200
	}
	started := time.Now()
	channel := &tg.InputChannel{ChannelID: peer.ChannelID, AccessHash: peer.AccessHash}
	var filter tg.ChannelParticipantsFilterClass = &tg.ChannelParticipantsRecent{}
	if query != "" {
		filter = &tg.ChannelParticipantsSearch{Q: query}
	}
	res, err := c.raw.API().ChannelsGetParticipants(ctx, &tg.ChannelsGetParticipantsRequest{
		Channel: channel,
		Filter:  filter,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		slog.Warn("telegram channel participants failed", "chat_id", chatID, "err", err)
		return PeersPage{}, fmt.Errorf("读取成员: %w", err)
	}
	users, chats, total := parseChannelParticipants(res)
	c.mu.Lock()
	c.storeUsersLocked(users)
	c.storeChatsLocked(chats)
	c.mu.Unlock()

	members := make([]*tg.User, 0, len(users))
	for _, uc := range users {
		if u, ok := uc.(*tg.User); ok {
			members = append(members, u)
		}
	}
	groups := append([]tg.ChatClass(nil), chats...)
	next := offset + len(users) + len(chats)
	done := len(users) == 0 && len(chats) == 0
	if !done && total > 0 && next >= total {
		done = true
	}
	slog.Info("telegram peers fetched", "chat_id", chatID, "offset", offset,
		"count", len(users)+len(chats), "total", total, "done", done,
		"elapsed_ms", time.Since(started).Milliseconds())
	return PeersPage{Users: members, Chats: groups, Offset: next, Total: total, Done: done}, nil
}

func parseChannelParticipants(res tg.ChannelsChannelParticipantsClass) ([]tg.UserClass, []tg.ChatClass, int) {
	switch v := res.(type) {
	case *tg.ChannelsChannelParticipants:
		return v.Users, v.Chats, v.Count
	default:
		return nil, nil, 0
	}
}

// storeUsersLocked 缓存用户 peer 与头像 photo ID；调用方持有写锁。
func (c *client) storeUsersLocked(users []tg.UserClass) {
	for _, uc := range users {
		u, ok := uc.(*tg.User)
		if !ok || u.ID == 0 || u.Min {
			continue
		}
		c.peers[u.ID] = &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
		if photoID := profilePhotoID(u.Photo); photoID != 0 {
			c.photos[u.ID] = photoID
		}
	}
}

// storeChatsLocked 缓存群组 / 频道 peer 与头像 photo ID；调用方持有写锁。
func (c *client) storeChatsLocked(chats []tg.ChatClass) {
	for _, cc := range chats {
		switch ch := cc.(type) {
		case *tg.Chat:
			if ch.ID == 0 {
				continue
			}
			c.peers[ch.ID] = &tg.InputPeerChat{ChatID: ch.ID}
			if photoID := chatPhotoID(ch.Photo); photoID != 0 {
				c.photos[ch.ID] = photoID
			}
		case *tg.Channel:
			if ch.ID == 0 || ch.AccessHash == 0 {
				continue
			}
			c.peers[ch.ID] = &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}
			if photoID := chatPhotoID(ch.Photo); photoID != 0 {
				c.photos[ch.ID] = photoID
			}
		}
	}
}

// photoIDFromPhoto 从通用 Photo 接口取 photo ID；ChannelFull.chat_photo 是
// tg.PhotoClass 而非 ChatPhotoClass。
func photoIDFromPhoto(photo tg.PhotoClass) int64 {
	if p, ok := photo.(*tg.Photo); ok {
		return p.ID
	}
	return 0
}
