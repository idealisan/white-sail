package telegram

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/idealisan/white-sail/internal/telegram/tdmock"
)

// newRPCClient 用 tdmock 构造一个不联网的测试客户端（selfID 模拟已登录账号）。
func newRPCClient(inv *tdmock.Invoker, selfID int64) *client {
	return NewWithInvoker(inv, Options{AppID: 1, AppHash: "testhash"}, selfID).(*client)
}

func TestNewValidation(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("空 Options 应报错")
	}
	if _, err := New(Options{AppID: 1}); err == nil {
		t.Fatal("缺 api_hash 应报错")
	}
	if _, err := New(Options{AppID: 1, AppHash: "x"}); err == nil {
		t.Fatal("缺 DataDir 应报错")
	}
	// 合法参数只构造不联网（td.NewClient 不建立连接）。
	// 临时目录一律放项目内 TMP/（AGENTS.md），不用 t.TempDir()。
	dataDir := filepath.Join("..", "..", "TMP", "telegram-new-validation")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("创建测试数据目录: %v", err)
	}
	c, err := New(Options{AppID: 1, AppHash: "x", DataDir: dataDir})
	if err != nil {
		t.Fatalf("合法 Options 不应报错: %v", err)
	}
	if c == nil {
		t.Fatal("应返回客户端")
	}
}

func TestNewWithInvokerNilInvoker(t *testing.T) {
	c := NewWithInvoker(nil, Options{}, 0).(*client)
	if _, err := c.History(context.Background(), 1, 10); err == nil {
		t.Fatal("nil invoker 下 RPC 应返回错误而不是成功")
	}
	// 测试客户端的 Start / Close 是空操作。
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("测试客户端 Start 应为空操作: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("测试客户端 Close 应为空操作: %v", err)
	}
}

// dialogsResponse 构造一页合成会话（folder 0 有数据，其余 folder 空）。
func dialogsResponse(folder int) bin.Encoder {
	if folder != 0 {
		return &tg.MessagesDialogsSlice{Count: 0}
	}
	u42 := &tg.User{ID: 42, AccessHash: 100, FirstName: "Ada", Photo: &tg.UserProfilePhoto{PhotoID: 9001}}
	u43 := &tg.User{ID: 43, AccessHash: 101, FirstName: "Bob"}
	m9 := &tg.Message{ID: 9, Message: "newer", Date: 2000, PeerID: &tg.PeerUser{UserID: 42}}
	m8 := &tg.Message{ID: 8, Message: "older", Date: 1000, PeerID: &tg.PeerUser{UserID: 43}}
	return &tg.MessagesDialogsSlice{
		Count: 2,
		Dialogs: []tg.DialogClass{
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 42}},
			&tg.Dialog{Peer: &tg.PeerUser{UserID: 43}},
		},
		Messages: []tg.MessageClass{m9, m8},
		Users:    []tg.UserClass{u42, u43},
	}
}

func TestRPC_Dialogs(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.MessagesGetDialogsRequest)(nil), func(_ context.Context, req bin.Encoder) (bin.Encoder, error) {
		folder, _ := req.(*tg.MessagesGetDialogsRequest).GetFolderID()
		return dialogsResponse(folder), nil
	})
	c := newRPCClient(inv, 777)

	entries, err := c.Dialogs(context.Background())
	if err != nil {
		t.Fatalf("Dialogs: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("应返回 2 个会话，实得 %d", len(entries))
	}
	// 按最近活动（Last.Date）降序：42 在前。
	if entries[0].Last == nil || entries[0].Last.ID != 9 {
		t.Fatalf("第一条应是 date 更大的会话 42，实得 %+v", entries[0].Last)
	}
	if entries[0].User == nil || entries[0].User.ID != 42 || entries[0].User.FirstName != "Ada" {
		t.Fatalf("私聊会话应带 User 实体: %+v", entries[0].User)
	}
	if entries[1].User == nil || entries[1].User.ID != 43 {
		t.Fatalf("第二条会话应带 User 43: %+v", entries[1].User)
	}
	// peer 与头像缓存应已填充，History/SendText 可直接使用。
	p, err := c.peer(42)
	if err != nil {
		t.Fatalf("Dialogs 后 peer(42) 应可解析: %v", err)
	}
	in, ok := p.(*tg.InputPeerUser)
	if !ok || in.UserID != 42 || in.AccessHash != 100 {
		t.Fatalf("InputPeerUser 应带 access hash: %+v", p)
	}
	c.mu.RLock()
	photoID := c.photos[42]
	c.mu.RUnlock()
	if photoID != 9001 {
		t.Fatalf("头像 photo ID 应缓存为 9001，实得 %d", photoID)
	}
}

func TestRPC_DialogsError(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.MessagesGetDialogsRequest)(nil), tdmock.Fail(errors.New("network down")))
	c := newRPCClient(inv, 777)
	if _, err := c.Dialogs(context.Background()); err == nil {
		t.Fatal("RPC 失败应返回包装后的错误")
	}
}

// seedPeer 直接给测试客户端塞一个已解析的 peer。
func seedPeer(c *client, id int64, p tg.InputPeerClass) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.peers[id] = p
}

func historyHandler(t *testing.T, inv *tdmock.Invoker, msgs []tg.MessageClass) {
	t.Helper()
	inv.On((*tg.MessagesGetHistoryRequest)(nil), tdmock.Respond(&tg.MessagesMessages{
		Messages: msgs,
		Users:    []tg.UserClass{&tg.User{ID: 42, AccessHash: 100, FirstName: "Ada"}},
	}))
}

func TestRPC_History(t *testing.T) {
	inv := tdmock.New()
	m1 := &tg.Message{ID: 1, Message: "old", Date: 100, PeerID: &tg.PeerChat{ChatID: 5}}
	m2 := &tg.Message{ID: 2, Message: "new", Date: 200, PeerID: &tg.PeerChat{ChatID: 5}, FromID: &tg.PeerUser{UserID: 42}}
	// 服务端倒序返回 [m2, m1]。
	historyHandler(t, inv, []tg.MessageClass{m2, m1})
	c := newRPCClient(inv, 777)
	seedPeer(c, 5, &tg.InputPeerChat{ChatID: 5})

	out, err := c.History(context.Background(), 5, 20)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(out) != 2 || out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("应按时间升序返回 [1,2]，实得 %v", out)
	}
	// FromID 为空的消息应补成自己（selfID=777）。
	if out[0].FromID == nil || out[0].FromID.(*tg.PeerUser).UserID != 777 {
		t.Fatalf("FromID 应补为 self 777: %+v", out[0].FromID)
	}
	// 默认 limit 20。
	req := inv.LastRequest().(*tg.MessagesGetHistoryRequest)
	if req.Limit != 20 {
		t.Fatalf("limit 应默认 20，实得 %d", req.Limit)
	}
}

func TestRPC_HistoryVariantsAndClamp(t *testing.T) {
	inv := tdmock.New()
	historyHandler(t, inv, []tg.MessageClass{&tg.Message{ID: 1, Date: 1, PeerID: &tg.PeerChat{ChatID: 5}}})
	c := newRPCClient(inv, 777)
	seedPeer(c, 5, &tg.InputPeerChat{ChatID: 5})
	ctx := context.Background()

	if _, err := c.HistoryBefore(ctx, 5, 500, 10); err != nil {
		t.Fatal(err)
	}
	if req := inv.LastRequest().(*tg.MessagesGetHistoryRequest); req.OffsetDate != 500 {
		t.Fatalf("HistoryBefore 应设置 OffsetDate=500，实得 %d", req.OffsetDate)
	}
	if _, err := c.HistoryAfter(ctx, 5, 100, 10); err != nil {
		t.Fatal(err)
	}
	if req := inv.LastRequest().(*tg.MessagesGetHistoryRequest); req.MinID != 100 {
		t.Fatalf("HistoryAfter 应设置 MinID=100，实得 %d", req.MinID)
	}
	if _, err := c.HistoryFrom(ctx, 5, 50, 10); err != nil {
		t.Fatal(err)
	}
	req := inv.LastRequest().(*tg.MessagesGetHistoryRequest)
	if req.OffsetID != 51 || req.AddOffset != 0 {
		t.Fatalf("HistoryFrom 应设置 OffsetID=51, AddOffset=0，实得 %d/%d", req.OffsetID, req.AddOffset)
	}
	if _, err := c.HistoryAround(ctx, 5, 50, 20); err != nil {
		t.Fatal(err)
	}
	req = inv.LastRequest().(*tg.MessagesGetHistoryRequest)
	if req.OffsetID != 51 || req.AddOffset != -10 {
		t.Fatalf("HistoryAround(20) 应设置 OffsetID=51, AddOffset=-10，实得 %d/%d", req.OffsetID, req.AddOffset)
	}
	// limit 钳制：0 → 20，999 → 100。
	if _, err := c.History(ctx, 5, 0); err != nil {
		t.Fatal(err)
	}
	if req := inv.LastRequest().(*tg.MessagesGetHistoryRequest); req.Limit != 20 {
		t.Fatalf("limit=0 应钳到 20，实得 %d", req.Limit)
	}
	if _, err := c.History(ctx, 5, 999); err != nil {
		t.Fatal(err)
	}
	if req := inv.LastRequest().(*tg.MessagesGetHistoryRequest); req.Limit != 100 {
		t.Fatalf("limit=999 应钳到 100，实得 %d", req.Limit)
	}
	// 未知 peer 应报错且不发 RPC。
	before := inv.CallCount()
	if _, err := c.History(ctx, 999, 10); err == nil {
		t.Fatal("未知 peer 应报错")
	}
	if inv.CallCount() != before {
		t.Fatal("peer 未知时不应发出 RPC")
	}
}

func TestRPC_HistoryError(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.MessagesGetHistoryRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	c := newRPCClient(inv, 777)
	seedPeer(c, 5, &tg.InputPeerChat{ChatID: 5})
	if _, err := c.History(context.Background(), 5, 10); err == nil {
		t.Fatal("RPC 失败应返回包装后的错误")
	}
}

func TestSplitHistoryResult(t *testing.T) {
	msgs := []tg.MessageClass{&tg.Message{ID: 1}}
	if m, u, ch := splitHistoryResult(&tg.MessagesMessages{Messages: msgs}); len(m) != 1 || u != nil || ch != nil {
		t.Fatal("MessagesMessages 分支")
	}
	if m, _, _ := splitHistoryResult(&tg.MessagesMessagesSlice{Messages: msgs}); len(m) != 1 {
		t.Fatal("MessagesMessagesSlice 分支")
	}
	if m, _, _ := splitHistoryResult(&tg.MessagesChannelMessages{Messages: msgs}); len(m) != 1 {
		t.Fatal("MessagesChannelMessages 分支")
	}
	if m, u, ch := splitHistoryResult(nil); m != nil || u != nil || ch != nil {
		t.Fatal("未知类型应返回三个 nil")
	}
}

func TestRPC_SendText(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.MessagesSendMessageRequest)(nil), tdmock.Respond(&tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{Message: &tg.Message{ID: 555, Date: 1700000000, PeerID: &tg.PeerChat{ChatID: 5}}},
		},
	}))
	c := newRPCClient(inv, 777)
	seedPeer(c, 5, &tg.InputPeerChat{ChatID: 5})

	msg, err := c.SendText(context.Background(), 5, "hello")
	if err != nil {
		t.Fatalf("SendText: %v", err)
	}
	if !msg.Out || msg.ID != 555 || msg.Date != 1700000000 || msg.Message != "hello" {
		t.Fatalf("返回消息字段不符: %+v", msg)
	}
	if _, ok := msg.PeerID.(*tg.PeerChat); !ok || msg.PeerID.(*tg.PeerChat).ChatID != 5 {
		t.Fatalf("PeerID 应是 PeerChat(5): %+v", msg.PeerID)
	}
	if msg.FromID == nil || msg.FromID.(*tg.PeerUser).UserID != 777 {
		t.Fatalf("FromID 应为 self 777: %+v", msg.FromID)
	}
	req := inv.LastRequest().(*tg.MessagesSendMessageRequest)
	if req.Message != "hello" || req.RandomID == 0 {
		t.Fatalf("请求应带文本与 random_id: %+v", req)
	}
}

func TestRPC_SendTextShortSentAndError(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.MessagesSendMessageRequest)(nil), tdmock.Respond(&tg.UpdateShortSentMessage{ID: 7, Date: 99}))
	c := newRPCClient(inv, 777)
	seedPeer(c, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 3})
	msg, err := c.SendText(context.Background(), 42, "hi")
	if err != nil {
		t.Fatalf("SendText: %v", err)
	}
	if msg.ID != 7 || msg.Date != 99 {
		t.Fatalf("UpdateShortSentMessage 应取 ID/Date: %+v", msg)
	}
	if _, ok := msg.PeerID.(*tg.PeerUser); !ok {
		t.Fatalf("user 会话 PeerID 应为 PeerUser: %+v", msg.PeerID)
	}

	inv2 := tdmock.New()
	inv2.On((*tg.MessagesSendMessageRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	c2 := newRPCClient(inv2, 777)
	seedPeer(c2, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 3})
	if _, err := c2.SendText(context.Background(), 42, "hi"); err == nil {
		t.Fatal("RPC 失败应返回错误")
	}
	if _, err := c2.SendText(context.Background(), 999, "hi"); err == nil {
		t.Fatal("未知 peer 应报错")
	}
}

func TestSentMessageInfo(t *testing.T) {
	if id, date, ok := sentMessageInfo(&tg.UpdateShortSentMessage{ID: 1, Date: 2}); !ok || id != 1 || date != 2 {
		t.Fatal("UpdateShortSentMessage 分支")
	}
	upd := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateDeleteMessages{Messages: []int{1}},
		&tg.UpdateNewMessage{Message: &tg.Message{ID: 9, Date: 10}},
	}}
	if id, date, ok := sentMessageInfo(upd); !ok || id != 9 || date != 10 {
		t.Fatal("Updates 分支应跳过非消息 update")
	}
	comb := &tg.UpdatesCombined{Updates: []tg.UpdateClass{
		&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 11, Date: 12}},
	}}
	if id, _, ok := sentMessageInfo(comb); !ok || id != 11 {
		t.Fatal("UpdatesCombined 分支")
	}
	if _, _, ok := sentMessageInfo(&tg.UpdateShort{}); ok {
		t.Fatal("无匹配时应返回 false")
	}
	// service message（非 *tg.Message）应跳过。
	svc := &tg.Updates{Updates: []tg.UpdateClass{
		&tg.UpdateNewMessage{Message: &tg.MessageService{ID: 3}},
	}}
	if _, _, ok := sentMessageInfo(svc); ok {
		t.Fatal("service message 不应算作已发送文本")
	}
}

func TestPeerIDForInputPeer(t *testing.T) {
	if _, ok := peerIDForInputPeer(&tg.InputPeerChat{ChatID: 5}, 5).(*tg.PeerChat); !ok {
		t.Fatal("chat → PeerChat")
	}
	if _, ok := peerIDForInputPeer(&tg.InputPeerChannel{ChannelID: 6}, 6).(*tg.PeerChannel); !ok {
		t.Fatal("channel → PeerChannel")
	}
	if _, ok := peerIDForInputPeer(&tg.InputPeerUser{UserID: 7}, 7).(*tg.PeerUser); !ok {
		t.Fatal("user → PeerUser")
	}
}

func TestRPC_Self(t *testing.T) {
	inv := tdmock.New()
	self := &tg.User{ID: 777, AccessHash: 1, FirstName: "Self", Self: true,
		Photo: &tg.UserProfilePhoto{PhotoID: 31337}}
	inv.On((*tg.UsersGetUsersRequest)(nil), tdmock.Respond(&tg.UserClassVector{
		Elems: []tg.UserClass{self},
	}))
	c := newRPCClient(inv, 0) // selfID 未注入，验证 Self 回填
	u, err := c.Self(context.Background())
	if err != nil {
		t.Fatalf("Self: %v", err)
	}
	if u.ID != 777 {
		t.Fatalf("应返回 self 777，实得 %d", u.ID)
	}
	if id, ok := c.selfInfo(); !ok || id != 777 {
		t.Fatalf("Self 后 selfInfo 应为 777: %d %v", id, ok)
	}
	p, err := c.peer(777)
	if err != nil {
		t.Fatalf("Self 后 peer(777) 应可解析: %v", err)
	}
	if in, ok := p.(*tg.InputPeerUser); !ok || in.AccessHash != 1 {
		t.Fatalf("self peer 应带 access hash: %+v", p)
	}
	c.mu.RLock()
	photoID := c.photos[777]
	c.mu.RUnlock()
	if photoID != 31337 {
		t.Fatalf("self 头像应缓存 31337，实得 %d", photoID)
	}
	// 请求里应是 inputUserSelf。
	req := inv.LastRequest().(*tg.UsersGetUsersRequest)
	if len(req.ID) != 1 {
		t.Fatalf("应只请求一个 input: %+v", req.ID)
	}
	if _, ok := req.ID[0].(*tg.InputUserSelf); !ok {
		t.Fatalf("应请求 InputUserSelf: %T", req.ID[0])
	}
}

func TestRPC_SelfError(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.UsersGetUsersRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	c := newRPCClient(inv, 0)
	if _, err := c.Self(context.Background()); err == nil {
		t.Fatal("RPC 失败应返回错误")
	}
	// 空结果也应报错。
	inv2 := tdmock.New()
	inv2.On((*tg.UsersGetUsersRequest)(nil), tdmock.Respond(&tg.UserClassVector{}))
	c2 := newRPCClient(inv2, 0)
	if _, err := c2.Self(context.Background()); err == nil {
		t.Fatal("空结果应报错")
	}
}

func TestRPC_Users(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.UsersGetUsersRequest)(nil), tdmock.Respond(&tg.UserClassVector{
		Elems: []tg.UserClass{
			&tg.User{ID: 42, AccessHash: 100, FirstName: "Ada", Photo: &tg.UserProfilePhoto{PhotoID: 55}},
			&tg.User{ID: 1, Min: true}, // min 用户不应缓存
		},
	}))
	c := newRPCClient(inv, 777)
	seedPeer(c, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 100})

	// 999 没有缓存 peer，应被跳过；只请求 42。
	users, err := c.Users(context.Background(), []int64{42, 999})
	if err != nil {
		t.Fatalf("Users: %v", err)
	}
	// 返回的是服务端给的全部 *tg.User（含 min），过滤只发生在缓存写入。
	if len(users) != 2 || users[0].ID != 42 {
		t.Fatalf("应返回用户 42 与 min 用户: %+v", users)
	}
	req := inv.LastRequest().(*tg.UsersGetUsersRequest)
	if len(req.ID) != 1 || req.ID[0].(*tg.InputUser).UserID != 42 {
		t.Fatalf("只应请求已缓存 peer 的用户: %+v", req.ID)
	}
	c.mu.RLock()
	photoID := c.photos[42]
	_, minCached := c.peers[1]
	c.mu.RUnlock()
	if photoID != 55 {
		t.Fatalf("头像应缓存 55，实得 %d", photoID)
	}
	if minCached {
		t.Fatal("min 用户不应写入 peer 缓存")
	}

	// 空入参不发 RPC。
	before := inv.CallCount()
	if users, err := c.Users(context.Background(), nil); err != nil || users != nil {
		t.Fatalf("空 ids 应返回 nil,nil: %v %v", users, err)
	}
	if inv.CallCount() != before {
		t.Fatal("空 ids 不应发 RPC")
	}
	// 全部缺失也不发 RPC。
	if users, err := c.Users(context.Background(), []int64{999}); err != nil || users != nil {
		t.Fatalf("全部缺失应返回 nil,nil: %v %v", users, err)
	}
	if inv.CallCount() != before {
		t.Fatal("全部缺失不应发 RPC")
	}
}

func TestRPC_Peers(t *testing.T) {
	inv := tdmock.New()
	u1 := &tg.User{ID: 42, AccessHash: 100, FirstName: "Ada"}
	u2 := &tg.User{ID: 43, AccessHash: 101, FirstName: "Bob"}
	inv.On((*tg.ChannelsGetParticipantsRequest)(nil), func(_ context.Context, req bin.Encoder) (bin.Encoder, error) {
		r := req.(*tg.ChannelsGetParticipantsRequest)
		if _, ok := r.Filter.(*tg.ChannelParticipantsSearch); !ok && r.Filter != nil {
			// 非 search 时应是 Recent
			if _, ok := r.Filter.(*tg.ChannelParticipantsRecent); !ok {
				t.Errorf("默认过滤器应为 Recent，实得 %T", r.Filter)
			}
		}
		if s, ok := r.Filter.(*tg.ChannelParticipantsSearch); ok && s.Q != "ada" {
			t.Errorf("search 过滤器应带 Q=ada，实得 %q", s.Q)
		}
		if r.Offset == 0 {
			return &tg.ChannelsChannelParticipants{Users: []tg.UserClass{u1, u2}, Count: 3}, nil
		}
		return &tg.ChannelsChannelParticipants{Users: []tg.UserClass{u1}, Count: 3}, nil
	})
	c := newRPCClient(inv, 777)
	seedPeer(c, 100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 5})
	ctx := context.Background()

	page, err := c.Peers(ctx, 100, 0, 2, "")
	if err != nil {
		t.Fatalf("Peers: %v", err)
	}
	if len(page.Users) != 2 || page.Total != 3 || page.Offset != 2 || page.Done {
		t.Fatalf("第一页: %+v", page)
	}
	page2, err := c.Peers(ctx, 100, 2, 2, "")
	if err != nil {
		t.Fatalf("Peers 第2页: %v", err)
	}
	if !page2.Done || page2.Offset != 3 {
		t.Fatalf("第二页应 Done 且 Offset=3: %+v", page2)
	}
	// 搜索走 Search 过滤器。
	if _, err := c.Peers(ctx, 100, 0, 10, "ada"); err != nil {
		t.Fatalf("Peers 搜索: %v", err)
	}
	// 普通群 / 私聊不支持成员分页，直接返回 Done 且不发 RPC。
	seedPeer(c, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 1})
	before := inv.CallCount()
	p, err := c.Peers(ctx, 42, 0, 10, "")
	if err != nil || !p.Done {
		t.Fatalf("非频道应直接 Done: %+v %v", p, err)
	}
	if inv.CallCount() != before {
		t.Fatal("非频道不应发 RPC")
	}
	// 未知 peer 报错。
	if _, err := c.Peers(ctx, 999, 0, 10, ""); err == nil {
		t.Fatal("未知 peer 应报错")
	}
}

func TestRPC_PeersError(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.ChannelsGetParticipantsRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	c := newRPCClient(inv, 777)
	seedPeer(c, 100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 5})
	if _, err := c.Peers(context.Background(), 100, 0, 10, ""); err == nil {
		t.Fatal("RPC 失败应返回错误")
	}
	if u, ch, n := parseChannelParticipants(nil); u != nil || ch != nil || n != 0 {
		t.Fatal("未知响应类型应返回三个零值")
	}
}

func TestRPC_AvatarUser(t *testing.T) {
	inv := tdmock.New()
	inv.On((*tg.UsersGetFullUserRequest)(nil), tdmock.Respond(&tg.UsersUserFull{
		Users: []tg.UserClass{&tg.User{ID: 42, AccessHash: 100, FirstName: "Ada",
			Photo: &tg.UserProfilePhoto{PhotoID: 88}}},
	}))
	inv.On((*tg.UploadGetFileRequest)(nil), tdmock.Respond(&tg.UploadFile{
		Type:  &tg.StorageFileUnknown{},
		Bytes: []byte("FAKE-PNG-BYTES"),
	}))
	c := newRPCClient(inv, 777)
	seedPeer(c, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 100})

	data, err := c.Avatar(context.Background(), 42)
	if err != nil {
		t.Fatalf("Avatar: %v", err)
	}
	if string(data) != "FAKE-PNG-BYTES" {
		t.Fatalf("头像字节不符: %q", data)
	}
	// 第一次先 getFullUser 拿 photo ID，再 upload.getFile 下载。
	if got := len(inv.RequestsOf((*tg.UsersGetFullUserRequest)(nil))); got != 1 {
		t.Fatalf("应调用 1 次 getFullUser，实得 %d", got)
	}
	if got := len(inv.RequestsOf((*tg.UploadGetFileRequest)(nil))); got != 1 {
		t.Fatalf("应调用 1 次 getFile，实得 %d", got)
	}
	loc := inv.LastRequest().(*tg.UploadGetFileRequest).Location
	if pl, ok := loc.(*tg.InputPeerPhotoFileLocation); !ok || pl.PhotoID != 88 {
		t.Fatalf("下载 location 应带 photoID=88: %+v", loc)
	}
}

func TestRPC_AvatarNoPhotoAndChannel(t *testing.T) {
	// 用户没有头像：getFullUser 返回无 photo → Avatar 返回空切片，不发 getFile。
	inv := tdmock.New()
	inv.On((*tg.UsersGetFullUserRequest)(nil), tdmock.Respond(&tg.UsersUserFull{
		Users: []tg.UserClass{&tg.User{ID: 42, AccessHash: 100, FirstName: "Ada"}},
	}))
	c := newRPCClient(inv, 777)
	seedPeer(c, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 100})
	data, err := c.Avatar(context.Background(), 42)
	if err != nil || data != nil {
		t.Fatalf("无头像应返回 nil,nil: %v %v", data, err)
	}
	if got := len(inv.RequestsOf((*tg.UploadGetFileRequest)(nil))); got != 0 {
		t.Fatalf("无头像不应调用 getFile，实得 %d 次", got)
	}

	// getFullUser 失败也按「没有头像」处理。
	inv2 := tdmock.New()
	inv2.On((*tg.UsersGetFullUserRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	c2 := newRPCClient(inv2, 777)
	seedPeer(c2, 42, &tg.InputPeerUser{UserID: 42, AccessHash: 100})
	if data, err := c2.Avatar(context.Background(), 42); err != nil || data != nil {
		t.Fatalf("getFullUser 失败应返回 nil,nil: %v %v", data, err)
	}

	// 频道走 channels.getFullChannel 拿 chat_photo。
	inv3 := tdmock.New()
	inv3.On((*tg.ChannelsGetFullChannelRequest)(nil), tdmock.Respond(&tg.MessagesChatFull{
		FullChat: &tg.ChannelFull{ChatPhoto: &tg.Photo{ID: 99}},
	}))
	inv3.On((*tg.UploadGetFileRequest)(nil), tdmock.Respond(&tg.UploadFile{
		Type: &tg.StorageFileJpeg{}, Bytes: []byte("JPG"),
	}))
	c3 := newRPCClient(inv3, 777)
	seedPeer(c3, 100, &tg.InputPeerChannel{ChannelID: 100, AccessHash: 5})
	data, err = c3.Avatar(context.Background(), 100)
	if err != nil || string(data) != "JPG" {
		t.Fatalf("频道头像应下载成功: %q %v", data, err)
	}

	// 普通群（InputPeerChat）不支持刷新 photo ID → 空。
	c4 := newRPCClient(tdmock.New(), 777)
	seedPeer(c4, 5, &tg.InputPeerChat{ChatID: 5})
	if data, err := c4.Avatar(context.Background(), 5); err != nil || data != nil {
		t.Fatalf("普通群无头像应返回 nil,nil: %v %v", data, err)
	}
	// 未知 peer 报错。
	if _, err := c4.Avatar(context.Background(), 999); err == nil {
		t.Fatal("未知 peer 应报错")
	}
}

func TestRPC_AuthFlow(t *testing.T) {
	ctx := context.Background()

	// SendCode 正常：返回 app 渠道 + 下次 sms。
	inv := tdmock.New()
	sent := &tg.AuthSentCode{
		Type:          &tg.AuthSentCodeTypeApp{},
		PhoneCodeHash: "hash123",
	}
	sent.SetNextType(&tg.AuthCodeTypeSMS{})
	sent.SetTimeout(60)
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(sent))
	c := newRPCClient(inv, 0)
	info, err := c.Auth().SendCode(ctx, "+8613800000000")
	if err != nil {
		t.Fatalf("SendCode: %v", err)
	}
	if info.Hash != "hash123" || info.Delivery != CodeDeliveryApp || info.NextDelivery != CodeDeliverySMS || info.Timeout != 60 {
		t.Fatalf("SentCodeInfo 不符: %+v", info)
	}

	// SignIn 成功。
	inv.On((*tg.AuthSignInRequest)(nil), tdmock.Respond(&tg.AuthAuthorization{
		User: &tg.User{ID: 777, AccessHash: 1, FirstName: "Self", Self: true},
	}))
	if err := c.Auth().SignIn(ctx, "+8613800000000", "hash123", "12345"); err != nil {
		t.Fatalf("SignIn: %v", err)
	}

	// 两步验证：SESSION_PASSWORD_NEEDED → ErrPasswordRequired。
	inv2 := tdmock.New()
	inv2.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(func() *tg.AuthSentCode {
		s := &tg.AuthSentCode{Type: &tg.AuthSentCodeTypeSMS{}, PhoneCodeHash: "h2"}
		return s
	}()))
	inv2.On((*tg.AuthSignInRequest)(nil), tdmock.Fail(tgerr.New(401, "SESSION_PASSWORD_NEEDED")))
	c2 := newRPCClient(inv2, 0)
	info2, err := c2.Auth().SendCode(ctx, "+8613800000000")
	if err != nil || info2.Delivery != CodeDeliverySMS {
		t.Fatalf("SendCode SMS: %+v %v", info2, err)
	}
	err = c2.Auth().SignIn(ctx, "+8613800000000", "h2", "12345")
	if !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("应返回 ErrPasswordRequired，实得 %v", err)
	}

	// 其他错误原样包装。
	inv2.On((*tg.AuthSignInRequest)(nil), tdmock.Fail(errors.New("bad code")))
	if err := c2.Auth().SignIn(ctx, "+8613800000000", "h2", "00000"); err == nil || errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("普通错误不应伪装成 ErrPasswordRequired: %v", err)
	}

	// Password 失败路径（AccountGetPassword 报错）。
	inv2.On((*tg.AccountGetPasswordRequest)(nil), tdmock.Fail(errors.New("no password set")))
	if err := c2.Auth().Password(ctx, "secret"); err == nil {
		t.Fatal("Password 应返回错误")
	}
}

func TestRPC_AuthFlowEdgeCases(t *testing.T) {
	ctx := context.Background()
	// 空哈希 → 错误。
	inv := tdmock.New()
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(&tg.AuthSentCode{
		Type: &tg.AuthSentCodeTypeApp{}, PhoneCodeHash: "",
	}))
	c := newRPCClient(inv, 0)
	if _, err := c.Auth().SendCode(ctx, "+8613800000000"); err == nil {
		t.Fatal("空 hash 应报错")
	}
	// 已授权 → 特定错误。
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(&tg.AuthSentCodeSuccess{}))
	if _, err := c.Auth().SendCode(ctx, "+8613800000000"); err == nil {
		t.Fatal("已授权应报错")
	}
	// PaymentRequired → unknown 渠道。
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(&tg.AuthSentCodePaymentRequired{PhoneCodeHash: "h"}))
	info, err := c.Auth().SendCode(ctx, "+8613800000000")
	if err != nil || info.Delivery != CodeDeliveryUnknown || info.Hash != "h" {
		t.Fatalf("PaymentRequired: %+v %v", info, err)
	}
	// 未知返回类型 → 错误。
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Respond(&tg.AuthSentCodeTypeApp{})) // 类型不匹配会在 Decode 阶段失败
	if _, err := c.Auth().SendCode(ctx, "+8613800000000"); err == nil {
		t.Fatal("响应类型不匹配应报错")
	}
	// SendCode RPC 失败。
	inv.On((*tg.AuthSendCodeRequest)(nil), tdmock.Fail(errors.New("rpc boom")))
	if _, err := c.Auth().SendCode(ctx, "+8613800000000"); err == nil {
		t.Fatal("RPC 失败应报错")
	}
}

func TestUpdates_Handle(t *testing.T) {
	inv := tdmock.New()
	c := newRPCClient(inv, 777)

	type got struct {
		chatID int64
		msg    *tg.Message
	}
	ch := make(chan got, 8)
	c.OnUpdate(func(chatID int64, m *tg.Message) { ch <- got{chatID, m} })

	ctx := context.Background()
	err := c.updates.Handle(ctx, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{Message: &tg.Message{ID: 1, Message: "a", Date: 10, PeerID: &tg.PeerChat{ChatID: 5}}},
			&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 2, Message: "b", Date: 11, PeerID: &tg.PeerChannel{ChannelID: 6}, FromID: &tg.PeerUser{UserID: 42}}},
			&tg.UpdateDeleteMessages{Messages: []int{1}}, // 非消息 update，忽略
			&tg.UpdateNewMessage{Message: nil},           // 空消息，忽略
		},
		Users: []tg.UserClass{&tg.User{ID: 42, AccessHash: 9, FirstName: "Ada"}},
		Chats: []tg.ChatClass{&tg.Chat{ID: 5, Title: "G"}},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	first := <-ch
	if first.chatID != 5 || first.msg.ID != 1 {
		t.Fatalf("第一条应为 chat 5 的消息 1: %+v", first)
	}
	// FromID 为空且已登录 → 补 self。
	if first.msg.FromID == nil || first.msg.FromID.(*tg.PeerUser).UserID != 777 {
		t.Fatalf("FromID 应补为 777: %+v", first.msg.FromID)
	}
	second := <-ch
	if second.chatID != 6 || second.msg.ID != 2 {
		t.Fatalf("第二条应为 channel 6 的消息 2: %+v", second)
	}
	select {
	case extra := <-ch:
		t.Fatalf("不应有第三条: %+v", extra)
	case <-time.After(100 * time.Millisecond):
	}
	// users/chats 应已缓存。
	if _, err := c.peer(42); err != nil {
		t.Fatalf("update 里的 user 42 应缓存: %v", err)
	}
	if _, err := c.peer(5); err != nil {
		t.Fatalf("update 里的 chat 5 应缓存: %v", err)
	}
}

func TestUpdates_ShortForms(t *testing.T) {
	inv := tdmock.New()
	c := newRPCClient(inv, 777)
	type got struct {
		chatID int64
		id     int
	}
	ch := make(chan got, 8)
	c.OnUpdate(func(chatID int64, m *tg.Message) { ch <- got{chatID, m.ID} })
	ctx := context.Background()

	// UpdateShortMessage：私聊消息，chatID 就是对方用户 ID。
	if err := c.updates.Handle(ctx, &tg.UpdateShortMessage{ID: 3, UserID: 8, Message: "s", Date: 5}); err != nil {
		t.Fatal(err)
	}
	g := <-ch
	if g.chatID != 8 || g.id != 3 {
		t.Fatalf("short message 应投递到对方用户 8: %+v", g)
	}
	// UpdateShortChatMessage：peer 是群。
	if err := c.updates.Handle(ctx, &tg.UpdateShortChatMessage{ID: 4, ChatID: 9, FromID: 8, Message: "c", Date: 6}); err != nil {
		t.Fatal(err)
	}
	g = <-ch
	if g.chatID != 9 || g.id != 4 {
		t.Fatalf("short chat message 应投递到 chat 9: %+v", g)
	}
	// UpdateShort 包一层 UpdateNewMessage；PeerID 为空时 chatID 落到 self。
	if err := c.updates.Handle(ctx, &tg.UpdateShort{Update: &tg.UpdateNewMessage{
		Message: &tg.Message{ID: 5, Message: "w", Date: 7},
	}}); err != nil {
		t.Fatal(err)
	}
	g = <-ch
	if g.chatID != 777 || g.id != 5 {
		t.Fatalf("UpdateShort 无 peer 时应落到 self 777: %+v", g)
	}
	// UpdatesTooLong：记录警告，不投递。
	if err := c.updates.Handle(ctx, &tg.UpdatesTooLong{}); err != nil {
		t.Fatal(err)
	}
	select {
	case extra := <-ch:
		t.Fatalf("UpdatesTooLong 不应投递: %+v", extra)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestUpdates_UnboundHandler(t *testing.T) {
	h := newUpdateHandler()
	// 未 bind client 时 Handle 应安全返回 nil。
	if err := h.Handle(context.Background(), &tg.Updates{
		Updates: []tg.UpdateClass{&tg.UpdateNewMessage{Message: &tg.Message{ID: 1, PeerID: &tg.PeerChat{ChatID: 1}}}},
	}); err != nil {
		t.Fatalf("未绑定时不应报错: %v", err)
	}
}

func TestSplitUpdates(t *testing.T) {
	m := &tg.Message{ID: 1}
	msgs, _, _ := splitUpdates(&tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateNewMessage{Message: m}}})
	if len(msgs) != 1 || msgs[0] != m {
		t.Fatal("Updates 分支")
	}
	msgs, users, chats := splitUpdates(&tg.UpdatesCombined{
		Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{Message: m}},
		Users:   []tg.UserClass{&tg.User{ID: 1}},
		Chats:   []tg.ChatClass{&tg.Chat{ID: 2}},
	})
	if len(msgs) != 1 || len(users) != 1 || len(chats) != 1 {
		t.Fatal("UpdatesCombined 分支")
	}
	msgs, _, _ = splitUpdates(&tg.UpdateShortMessage{ID: 1, UserID: 8, Message: "x", Date: 1})
	if len(msgs) != 1 || msgs[0].(*tg.Message).ID != 1 {
		t.Fatal("UpdateShortMessage 分支")
	}
	msgs, _, _ = splitUpdates(&tg.UpdateShortChatMessage{ID: 2, ChatID: 9, FromID: 8, Message: "x", Date: 1})
	if len(msgs) != 1 {
		m2 := msgs[0].(*tg.Message)
		if m2.PeerID.(*tg.PeerChat).ChatID != 9 || m2.FromID.(*tg.PeerUser).UserID != 8 {
			t.Fatal("UpdateShortChatMessage 字段映射错误")
		}
	}
	msgs, _, _ = splitUpdates(&tg.UpdateShort{Update: &tg.UpdateNewMessage{Message: m}})
	if len(msgs) != 1 {
		t.Fatal("UpdateShort 分支")
	}
	msgs, _, _ = splitUpdates(&tg.UpdatesTooLong{})
	if msgs != nil {
		t.Fatal("UpdatesTooLong 应返回 nil")
	}
}

func TestIDFromPeerHelpers(t *testing.T) {
	if idFromInputPeer(&tg.InputPeerUser{UserID: 1}) != 1 ||
		idFromInputPeer(&tg.InputPeerChat{ChatID: 2}) != 2 ||
		idFromInputPeer(&tg.InputPeerChannel{ChannelID: 3}) != 3 ||
		idFromInputPeer(&tg.InputPeerEmpty{}) != 0 {
		t.Fatal("idFromInputPeer")
	}
	if idFromPeer(&tg.PeerUser{UserID: 1}) != 1 ||
		idFromPeer(&tg.PeerChat{ChatID: 2}) != 2 ||
		idFromPeer(&tg.PeerChannel{ChannelID: 3}) != 3 ||
		idFromPeer(nil) != 0 {
		t.Fatal("idFromPeer")
	}
	if id, err := newRandomID(); err != nil || id == 0 {
		t.Fatal("newRandomID")
	}
}

func TestSelfInfoWithoutLogin(t *testing.T) {
	c := newRPCClient(tdmock.New(), 0)
	if id, ok := c.selfInfo(); ok || id != 0 {
		t.Fatalf("未登录应返回 0,false: %d %v", id, ok)
	}
}
