package app

// 群聊发送者解析（docs/026 S6）：昵称与头像优先来自缓存的 tg.User，
// 缓存里已有时完全不调用网络。测试数据均为合成用户。

import (
	"context"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/view"
)

// TestSendersResolvedFromCache 缓存的用户能直接解析出发送者昵称，不发起网络请求。
func TestSendersResolvedFromCache(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 4001, Type: "group", Title: "合成群", SortKey: 1}}

	fc := newFakeCache()
	sender := &tg.User{ID: 4002, FirstName: "合成", LastName: "成员"}
	if err := fc.SaveUsers(context.Background(), sender); err != nil {
		t.Fatal(err)
	}

	msg := &tg.Message{ID: 11, Date: 1700000000, Message: "hello",
		PeerID: &tg.PeerChat{ChatID: 4001}}
	msg.SetFromID(&tg.PeerUser{UserID: sender.ID})

	networkCalls := 0
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) { return []*tg.Message{msg}, nil },
		users: func([]int64) ([]*tg.User, error) {
			networkCalls++
			return nil, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 4001 })
	a.loadChats()
	a.OnSelectChat(4001)

	// 等历史拉取完成（消息行出现）后再断言：发送者补齐走的是同步的缓存查询。
	waitFor(t, func() bool {
		for _, row := range a.State().Messages {
			if row.ID == 11 {
				return true
			}
		}
		return false
	})
	for _, row := range a.State().Messages {
		if row.ID == 11 && row.SenderName != "合成 成员" {
			t.Fatalf("发送者昵称应来自缓存: %q", row.SenderName)
		}
	}
	if networkCalls != 0 {
		t.Fatalf("缓存命中时不应拉取用户资料，实际调用 %d 次", networkCalls)
	}
}

// TestSendersFallbackToNetwork 缓存缺失时才走网络，并把结果写回缓存。
func TestSendersFallbackToNetwork(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 4100, Type: "group", Title: "合成群", SortKey: 1}}
	fc := newFakeCache()

	msg := &tg.Message{ID: 12, Date: 1700000000, PeerID: &tg.PeerChat{ChatID: 4100}}
	msg.SetFromID(&tg.PeerUser{UserID: 4101})
	remote := &tg.User{ID: 4101, FirstName: "远端", LastName: "成员"}

	networkCalls := 0
	client := &fakeClient{
		history: func(int64, int) ([]*tg.Message, error) { return []*tg.Message{msg}, nil },
		users: func([]int64) ([]*tg.User, error) {
			networkCalls++
			return []*tg.User{remote}, nil
		},
	}
	a := newTestAppWithCache(t, st, client, fc)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain; s.SelectedChatID = 4100 })
	a.loadChats()
	a.OnSelectChat(4100)

	waitFor(t, func() bool {
		_, ok, _ := fc.FindUser(context.Background(), 4101)
		return ok
	})
	if networkCalls == 0 {
		t.Fatal("缓存缺失时应拉取一次用户资料")
	}
}
