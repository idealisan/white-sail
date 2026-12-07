package domain

import (
	"testing"
	"time"
)

func TestChatAppendHistoryDedupAndOrder(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	c.AppendHistory([]*Message{
		{ID: 3, Date: 100, Text: "c"},
		{ID: 1, Date: 100, Text: "a"},
		{ID: 2, Date: 100, Text: "b"},
		{ID: 1, Date: 100, Text: "a dup"}, // 重复 ID 应去重
	})
	got := c.History()
	if len(got) != 3 {
		t.Fatalf("应去重后剩 3 条，实际 %d", len(got))
	}
	if got[0].ID != 1 || got[1].ID != 2 || got[2].ID != 3 {
		t.Fatalf("应按 (Date, ID) 升序: %+v", got)
	}
	// 历史窗口与列表预览解耦：AppendHistory 不应改动预览 / 排序键。
	if c.Last() != nil {
		t.Fatalf("AppendHistory 不应设置列表预览: %+v", c.Last())
	}
	if c.LastMessageID != 0 || c.SortKey != 0 {
		t.Fatalf("AppendHistory 不应改动列表元数据: last=%d sort=%d", c.LastMessageID, c.SortKey)
	}
	c.SetPreview(got[len(got)-1])
	if c.Last() == nil || c.Last().ID != 3 {
		t.Fatal("SetPreview 后 Last 应为最后一条")
	}
}

func TestChatApplyUpdateAndWindow(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	c.AppendHistory([]*Message{{ID: 1, Date: 100, Text: "a"}})
	changed := c.ApplyUpdate(&Message{ID: 2, Date: 200, Text: "b"})
	if !changed {
		t.Fatal("ApplyUpdate 应返回窗口变更")
	}
	win := c.Window()
	if len(win) != 2 || win[0].ID != 1 || win[1].ID != 2 {
		t.Fatalf("窗口应含两条升序消息: %+v", win)
	}
	if c.Last() == nil || c.Last().ID != 2 {
		t.Fatal("Last 应更新为最新消息")
	}
	if c.SortKey != 200 {
		t.Fatalf("SortKey 应为最后消息日期: %d", c.SortKey)
	}
	if c.IsPinnedAtRead() {
		t.Fatal("非锁定态下 ApplyUpdate 不应保持锁定")
	}
}

func TestChatApplyUpdatePinnedDoesNotChangeWindow(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	c.AppendHistory([]*Message{{ID: 1, Date: 100, Text: "a"}})
	c.PinAtRead(50)
	if !c.IsPinnedAtRead() {
		t.Fatal("PinAtRead 后应处于锁定态")
	}
	// 锁定态下：新消息只更新列表摘要、不追加到窗口，返回 false。
	changed := c.ApplyUpdate(&Message{ID: 2, Date: 200, Text: "b"})
	if changed {
		t.Fatal("锁定态下 ApplyUpdate 不应返回窗口变更")
	}
	if c.IsPinnedAtRead() {
		t.Fatal("实时消息到达应解除已读锁定")
	}
	// 窗口不应包含新消息。
	win := c.Window()
	if len(win) != 1 || win[0].ID != 1 {
		t.Fatalf("锁定态下窗口不应包含新消息: %+v", win)
	}
	// 但列表预览应更新。
	if c.Last() == nil || c.Last().ID != 2 {
		t.Fatal("Last 应更新为最新消息")
	}
	if c.SortKey != 200 {
		t.Fatalf("SortKey 应为最后消息日期: %d", c.SortKey)
	}
}

func TestChatPinnedAtRead(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	c.PinAtRead(10)
	if !c.IsPinnedAtRead() {
		t.Fatal("PinAtRead 后应处于锁定态")
	}
	if c.ReadPosition() != 10 {
		t.Fatalf("ReadPosition 应为 10: %d", c.ReadPosition())
	}
	c.UnpinAtRead()
	if c.IsPinnedAtRead() {
		t.Fatal("UnpinAtRead 后应解锁")
	}
}

func TestChatPendingLifecycle(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	m := c.QueuePending(-1, "hello", time.Unix(1000, 0))
	if m == nil || m.Status != StatusSending {
		t.Fatal("QueuePending 应返回 sending 状态的乐观消息")
	}
	if len(c.Pending()) != 1 {
		t.Fatal("应有一条 pending")
	}
	c.ConfirmSent(-1, &Message{ID: 42, Date: 1000, Text: "hello", Out: true})
	if len(c.Pending()) != 0 {
		t.Fatal("ConfirmSent 后应移除乐观消息")
	}
	if len(c.History()) != 1 || c.History()[0].ID != 42 {
		t.Fatal("ConfirmSent 应把真实消息并入历史")
	}

	c2 := NewChat(2, ChatPrivate, "B")
	c2.QueuePending(-2, "world", time.Unix(1000, 0))
	c2.MarkFailed(-2)
	if c2.Pending()[0].status != StatusFailed {
		t.Fatal("MarkFailed 应标记失败")
	}
	c2.RemovePending(-2)
	if len(c2.Pending()) != 0 {
		t.Fatal("RemovePending 应移除")
	}
}

func TestChatMatches(t *testing.T) {
	c := NewChat(1, ChatGroup, "设计组")
	c.UnreadCount = 3
	if !c.Matches("设计", FilterAll) {
		t.Fatal("标题含查询应匹配")
	}
	if c.Matches("无匹配", FilterAll) {
		t.Fatal("标题不含查询不应匹配")
	}
	if !c.Matches("", FilterUnread) {
		t.Fatal("有未读应匹配未读过滤")
	}
	c2 := NewChat(3, ChatPrivate, "私聊")
	if c2.Matches("", FilterGroups) {
		t.Fatal("私聊不应匹配群组过滤")
	}
}

func TestChatPreview(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	if c.Preview() != "" {
		t.Fatal("无最后消息时 Preview 应为空")
	}
	c.AppendHistory([]*Message{{ID: 1, Kind: KindPhoto}})
	if c.Preview() != "" {
		t.Fatalf("仅加载历史不应改变列表预览: %q", c.Preview())
	}
	c.SetPreview(&Message{ID: 1, Kind: KindPhoto})
	if c.Preview() != "[图片]" {
		t.Fatalf("Preview 应为最后消息摘要: %q", c.Preview())
	}
	c.SetPreview(nil)
	if c.Preview() != "" {
		t.Fatalf("SetPreview(nil) 应清空预览: %q", c.Preview())
	}
}

func TestChatHasMore(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	c.SetHasMore(true)
	c.SetHasMoreNewer(false)
	if !c.HasMore() || c.HasMoreNewer() {
		t.Fatal("分页标记应可设置与读取")
	}
}

func TestChatAvatarPath(t *testing.T) {
	c := NewChat(1, ChatPrivate, "A")
	if c.AvatarPath() != "" {
		t.Fatal("初始头像路径应为空")
	}
	c.SetAvatarPath("/path/to/avatar.jpg")
	if c.AvatarPath() != "/path/to/avatar.jpg" {
		t.Fatal("头像路径应可设置")
	}
}

func TestChatNilSafe(t *testing.T) {
	var c *Chat
	c.AppendHistory(nil)
	c.ApplyUpdate(nil)
	c.QueuePending(0, "", time.Now())
	c.ConfirmSent(0, nil)
	c.MarkFailed(0)
	c.RemovePending(0)
	c.PinAtRead(0)
	c.UnpinAtRead()
	c.IsPinnedAtRead()
	c.ReadPosition()
	c.Window()
	c.Pending()
	c.Matches("", FilterAll)
	c.Preview()
	c.SetPreview(nil)
	c.Last()
	c.History()
	c.SetUnreadCount(0)
	c.SetPinned(false)
	c.SetMuted(false)
	c.SetSortKey(0)
	c.SetAvatarPath("")
	c.SetHasMore(false)
	c.SetHasMoreNewer(false)
	if c.String() != "<nil Chat>" {
		t.Fatal("nil Chat.String 应安全")
	}
}
