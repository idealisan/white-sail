package ui

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// TestChatInfoCloseButtonClickable 回归 AC-37：宽屏下点击第四列「关闭」按钮
// 必须立即收起第四列并让第三列恢复宽度；8 DIP 迟滞只用于窗口缩放。
func TestChatInfoCloseButtonClickable(t *testing.T) {
	for _, width := range []int{1280, components.WideFour + 3} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			var app *App
			state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
				Chats:          []ChatRow{{ID: 1, Title: "Synthetic Chat", Initial: "S"}},
				SelectedChatID: 1}
			app = New(state, Callbacks{
				OnCloseChatInfoFn: func() { app.state.ChatInfoPanel = false },
			})
			tester := ui.NewTester(app.view, width, 720)
			tester.Frame()

			// 先模拟用户打开详情（等价于 OnOpenChatInfo）。
			app.state.ChatInfoPanel = true
			tester.Frame()
			if !tester.HasText("会话信息") {
				t.Fatalf("宽度 %d 下打开详情后第四列未出现: %v", width, tester.Texts())
			}

			if err := tester.Click("关闭"); err != nil {
				t.Fatalf("宽度 %d 下「关闭」按钮不可点击: %v", width, err)
			}
			tester.Frame()
			if app.state.ChatInfoPanel {
				t.Fatalf("宽度 %d 下点击「关闭」后状态仍为打开", width)
			}
			if tester.HasText("会话信息") {
				t.Fatalf("宽度 %d 下点击「关闭」后第四列仍显示: %v", width, tester.Texts())
			}
		})
	}
}
