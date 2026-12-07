package ui

// 日期胶囊测试从 telegram mock 出发：消息来自 domain.Message.Date，经 app 投影
// 生成 MessageRow.DayKey/DayLabel 与 State.TodayKey，再交给 UI 渲染。
// 不再手填 DayKey / DayLabel / TodayKey。

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/testutil"
)

func TestDateCapsuleHidesForToday(t *testing.T) {
	now := time.Now()
	const chatID int64 = 2
	cli := &testutil.Client{
		HistoryFn: func(int64, int) ([]*domain.Message, error) {
			return []*domain.Message{
				testutil.Msg(2, chatID, "两天前的消息", now.AddDate(0, 0, -2).Unix()),
				testutil.Msg(1, chatID, "今天的消息", now.Unix()),
			}, nil
		},
	}
	st := &testutil.Store{
		SettingsValue: mockSettings(),
		ChatRecords:   []store.ChatRecord{{ID: chatID, Type: "private", Title: "合成会话", LastMessageID: 1}},
	}
	domApp, uiApp := newMockApp(t, st, testutil.NewCache(), cli)

	domApp.OnSelectChat(chatID)
	waitForMock(t, func() bool { return len(domApp.State().Messages) == 2 })

	state := domApp.State()
	if len(state.Messages) != 2 {
		t.Fatalf("投影后消息数 = %d, want 2", len(state.Messages))
	}
	// 关键断言：DayKey/DayLabel 必须来自 app 投影（tg.Message.Date），而非手填。
	latest := state.Messages[len(state.Messages)-1]
	if got, want := latest.DayKey, now.Format("2006-01-02"); got != want {
		t.Fatalf("最新消息 DayKey = %q, want %q", got, want)
	}
	if got, want := latest.DayLabel, now.Format("2006年1月2日"); got != want {
		t.Fatalf("最新消息 DayLabel = %q, want %q", got, want)
	}
	if state.TodayKey != latest.DayKey {
		t.Fatalf("TodayKey = %q, want %q", state.TodayKey, latest.DayKey)
	}
	// 历史消息的胶囊文案同样来自 Date 投影。
	older := state.Messages[0]
	if got, want := older.DayLabel, now.AddDate(0, 0, -2).Format("2006年1月2日"); got != want {
		t.Fatalf("历史消息 DayLabel = %q, want %q", got, want)
	}

	tester := ui.NewTesterWith(uiApp.view, 900, 700, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if tester.HasText(latest.DayLabel) {
		t.Fatalf("今天的消息不应显示日期胶囊: %q", latest.DayLabel)
	}
	t.Logf("tg.Message.Date → 投影 → 今天不显示胶囊 ✓")
}
