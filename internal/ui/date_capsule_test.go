package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDateCapsuleHidesForToday(t *testing.T) {
	today := time.Now()
	msgs := []MessageRow{{ID: 1, ChatID: 2, SenderName: "合成", SenderInitial: "合",
		Text: "今天的消息", TimeLabel: today.Format("15:04"), DayKey: today.Format("2006-01-02"),
		DayLabel: today.Format("2006年1月2日"), Date: today.Unix()}}
	st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats: []ChatRow{{ID: 2, Title: "合成会话", Initial: "合"}}, Messages: msgs, SelectedChatID: 2,
		TodayKey: today.Format("2006-01-02")}
	app := New(st, Callbacks{})
	tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if tester.HasText(today.Format("2006年1月2日")) {
		t.Fatalf("今天的消息不应显示日期胶囊")
	}
	t.Logf("今天不显示胶囊 ✓")
}
