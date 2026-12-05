package app

// drafts.go 的回归测试（docs/026 §3）：草稿回填与保存、发送失败落 outbox、
// 重启后恢复为失败消息、重试与丢弃。全部使用合成文本，不涉及真实会话。

import (
	"errors"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/view"
)

// TestDraftSavedAndRestored 草稿写入主库后，打开会话能回填到 DraftText。
func TestDraftSavedAndRestored(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{
		{ID: 7001, Type: "user", Title: "合成甲", SortKey: 2},
		{ID: 7002, Type: "user", Title: "合成乙", SortKey: 1},
	}
	a := newTestApp(t, st, &fakeClient{history: emptyHistory})
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	a.loadChats()

	a.OnSelectChat(7001)
	a.OnDraftChanged(7001, "草稿甲")
	a.OnSelectChat(7002)
	if got := a.State().DraftText; got != "" {
		t.Fatalf("新会话不应带出别的草稿: %q", got)
	}
	a.OnDraftChanged(7002, "草稿乙")
	// 回到第一个会话应回填它的草稿。
	a.OnSelectChat(7001)
	if got := a.State().DraftText; got != "草稿甲" {
		t.Fatalf("切换会话后未回填草稿: %q", got)
	}
	if st.drafts[7001] != "草稿甲" || st.drafts[7002] != "草稿乙" {
		t.Fatalf("草稿未写入主库: %+v", st.drafts)
	}
	// 清空文本等于删除草稿。
	a.OnDraftChanged(7001, "")
	if _, ok := st.drafts[7001]; ok {
		t.Fatal("空草稿应删除记录")
	}
}

// TestSendFailurePersistedToOutbox 发送失败时 outbox 留下 failed，重试成功后删除。
func TestSendFailurePersistedToOutbox(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 7101, Type: "user", Title: "合成甲", SortKey: 1}}
	fail := true
	client := &fakeClient{
		history: emptyHistory,
		send: func(chatID int64, text string) (*tg.Message, error) {
			if fail {
				return nil, errors.New("synthetic send failure")
			}
			return &tg.Message{ID: 900, Message: text, Date: 1700000001,
				Out: true, PeerID: &tg.PeerUser{UserID: chatID}}, nil
		},
	}
	a := newTestApp(t, st, client)
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	a.loadChats()
	a.OnSelectChat(7101)

	a.OnSendText(7101, "合成内容")
	waitFor(t, func() bool {
		for _, row := range a.State().Messages {
			if row.Status == view.MessageFailed {
				return true
			}
		}
		return false
	})
	if len(st.outbox) != 1 || st.outbox[0].Status != store.OutboxFailed || st.outbox[0].Text != "合成内容" {
		t.Fatalf("发送失败应落 outbox failed: %+v", st.outbox)
	}

	fail = false
	var failedID int64
	for _, row := range a.State().Messages {
		if row.Status == view.MessageFailed {
			failedID = row.ID
		}
	}
	a.OnRetrySend(7101, failedID)
	waitFor(t, func() bool {
		for _, row := range a.State().Messages {
			if row.ID == 900 {
				return true
			}
		}
		return false
	})
	if len(st.outbox) != 0 {
		t.Fatalf("发送成功后应删除 outbox: %+v", st.outbox)
	}
}

// TestOutboxRestoredOnStart 重启后主库里的 failed 消息恢复为可重试的失败气泡。
func TestOutboxRestoredOnStart(t *testing.T) {
	st := newFakeStore()
	st.settings.APIID = 1
	st.settings.APIHash = "h"
	st.chats = []store.ChatRecord{{ID: 7201, Type: "user", Title: "合成甲", SortKey: 1}}
	// 模拟上次退出时留下的未发消息（sending 会被恢复为 failed）。
	st.outbox = []store.OutboxMessage{{LocalID: 7, ChatID: 7201, Text: "旧草稿消息",
		Status: store.OutboxSending, CreatedAt: 1700000000}}

	a := newTestApp(t, st, &fakeClient{history: emptyHistory})
	a.setState(func(s *view.State) { s.Screen = view.ScreenMain })
	a.loadChats()
	a.OnSelectChat(7201)
	found := false
	for _, row := range a.State().Messages {
		if row.ID == -7 && row.Status == view.MessageFailed {
			found = true
		}
	}
	if !found {
		t.Fatalf("重启后应恢复失败消息: %+v", a.State().Messages)
	}

	a.OnDiscardSend(7201, -7)
	if len(st.outbox) != 0 {
		t.Fatalf("丢弃后应删除 outbox 记录: %+v", st.outbox)
	}
	for _, row := range a.State().Messages {
		if row.ID == -7 {
			t.Fatal("丢弃后不应再有该消息")
		}
	}
}

// emptyHistory 返回空历史。
func emptyHistory(int64, int) ([]*tg.Message, error) { return nil, nil }
