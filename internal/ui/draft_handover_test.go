package ui

// 会话切换时草稿交接（docs/026 §3）：从会话列表切换时，先把当前输入框文本交给
// app 持久化，再回填目标会话草稿。全部使用合成的领域 app 与假客户端。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	domapp "github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/testutil"
	"github.com/idealisan/white-sail/internal/view"
)

// errClient 只用于切换会话的草稿测试：所有接口返回空或失败，不接触网络。
// 内嵌接口置 nil，未用到的方法被调用会直接 panic，避免静默通过。
type errClient struct {
	telegram.Client
}

func (errClient) Start(context.Context) error { return errors.New("synthetic: no network") }
func (errClient) Dialogs(context.Context) ([]telegram.DialogEntry, error) {
	return nil, errors.New("synthetic: no network")
}
func (errClient) History(context.Context, int64, int) ([]*tg.Message, error) {
	return nil, errors.New("synthetic: no network")
}
func (errClient) Users(context.Context, []int64) ([]*tg.User, error) {
	return nil, errors.New("synthetic: no network")
}

// TestDraftHandoverOnChatSelect 切换会话时草稿保存并回填。
func TestDraftHandoverOnChatSelect(t *testing.T) {
	st := &testutil.Store{SettingsValue: mockSettings(), ChatRecords: []store.ChatRecord{
		{ID: 8101, Type: "user", Title: "合成甲", SortKey: 2},
		{ID: 8102, Type: "user", Title: "合成乙", SortKey: 1},
	}}
	ca := testutil.NewCache()
	dir := mockSessionDir(t)
	d, err := domapp.New(domapp.Deps{
		Store:   st,
		Cache:   ca,
		DataDir: dir,
		NewClient: func(telegram.Options) (telegram.Client, error) {
			return errClient{}, nil
		},
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	defer d.Close()
	d.OnSelectChat(8101)
	app := New(d.State(), d)
	d.BindRenderer(app)
	app.state = d.State() // ui.New 拿的是绑定前的快照，这里与 app 对齐
	app.d.draftChatID = 8101
	app.d.message = "正在输入甲"
	app.selectChat(8102)
	if d.State().SelectedChatID != 8102 {
		t.Fatalf("app 未切换选中会话: %d", d.State().SelectedChatID)
	}
	if app.d.message != "" {
		t.Fatalf("新会话输入框应为空，实际 %q", app.d.message)
	}
	if st.DraftMap[8101] != "正在输入甲" {
		t.Fatalf("切换前应保存当前会话草稿: %+v", st.DraftMap)
	}
	app.d.message = "正在输入乙"
	// 等待 app 在切换后完成推送，模拟事件循环把状态交给界面。
	waitUIState(t, d, func(s view.State) bool {
		return s.SelectedChatID == 8102 && !s.MessagesLoading
	})
	app.SetState(d.State())
	app.selectChat(8101)
	if app.d.message != "正在输入甲" {
		t.Fatalf("切回后应回填草稿，实际 %q", app.d.message)
	}
	if st.DraftMap[8102] != "正在输入乙" {
		t.Fatalf("第二次切换应保存乙的草稿: %+v", st.DraftMap)
	}
}

// waitUIState 等待领域 app 推送满足条件的状态（模拟生产里的事件循环）。
func waitUIState(t *testing.T, d *domapp.App, cond func(view.State) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond(d.State()) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待 app 状态超时")
}
