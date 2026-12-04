package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// TestInputPanelAlignment 输入框与发送键应等高（40 DIP）且垂直居中对齐（019 §5-4 验收）。
func TestInputPanelAlignment(t *testing.T) {
	draft := "非空草稿"
	tester := renderComponent(func(c *ui.Context) {
		InputPanel(c, InputPanelProps{Value: &draft})
	}, false)
	in, ok := tester.Find("消息")
	if !ok {
		t.Fatalf("找不到输入框: %v", tester.Texts())
	}
	send, ok := tester.Find("发送")
	if !ok {
		t.Fatalf("找不到发送按钮: %v", tester.Texts())
	}
	if in.H < 39 || in.H > 41 {
		t.Fatalf("输入框高度应为 40 DIP，实际 %.2f", in.H)
	}
	if send.H < 39 || send.H > 41 {
		t.Fatalf("发送键高度应为 40 DIP，实际 %.2f", send.H)
	}
	dy := (in.Y + in.H/2) - (send.Y + send.H/2)
	if dy < -0.75 || dy > 0.75 {
		t.Fatalf("输入框与发送键垂直中心应对齐 ±0.75 DIP，实测 dy=%.2f: in=%+v send=%+v", dy, in, send)
	}
}

// TestSendArrowCentered 发送按钮箭头应在按钮内横向居中 ±0.75 DIP
// （2026-12-04 像素回归：Padding(6,12) 修复箭头右偏 2 DIP 的问题，019 §5-4 验收）。
func TestSendArrowCentered(t *testing.T) {
	for _, dark := range []bool{false, true} {
		draft := "非空，让发送按钮启用"
		tester := renderComponent(func(c *ui.Context) {
			InputPanel(c, InputPanelProps{Value: &draft})
		}, dark)
		img := tester.Image()
		btn, ok := tester.Find("发送")
		if !ok {
			t.Fatalf("dark=%v 找不到发送按钮: %v", dark, tester.Texts())
		}
		base := img.RGBAAt(int((btn.X+3)*2), int((btn.Y+btn.H/2)*2))
		inner := ui.Rect{X: btn.X + 5, Y: btn.Y + 5, W: btn.W - 10, H: btn.H - 10}
		arrow, n := scanPixels(img, inner, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, base.R, base.G, base.B) > 90
		})
		if n == 0 {
			t.Fatalf("dark=%v 按钮内找不到箭头像素", dark)
		}
		dx := (arrow.X + arrow.W/2) - (btn.X + btn.W/2)
		if dx < -0.75 || dx > 0.75 {
			t.Fatalf("dark=%v 箭头横向偏移 %.2f DIP（应居中 ±0.75 内）: btn=%+v arrow=%+v", dark, dx, btn, arrow)
		}
	}
}

// TestInputPanelSend 点击发送应以去空格后的文本触发 OnSend；空草稿时按钮禁用。
func TestInputPanelSend(t *testing.T) {
	draft := "  你好世界  "
	var got string
	tester := renderComponent(func(c *ui.Context) {
		InputPanel(c, InputPanelProps{Value: &draft, OnSend: func(text string) { got = text }})
	}, false)
	if err := tester.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	tester.Frame()
	if got != "你好世界" {
		t.Fatalf("OnSend 应收到去空格后的文本，实际 %q", got)
	}
}

// TestConversationHeaderRenders 头部应渲染标题、连接状态文案与菜单按钮；
// 窄屏（Stacked）时渲染返回箭头，点击分别触发 OnBack / OnOpenInfo。
func TestConversationHeaderRenders(t *testing.T) {
	backFired, infoFired := 0, 0
	tester := renderComponent(func(c *ui.Context) {
		ConversationHeader(c, ConversationHeaderProps{
			Stacked:     true,
			BackLabel:   "返回会话列表",
			OnBack:      func() { backFired++ },
			AvatarColor: 0x4A90D9,
			Initial:     "合",
			Title:       "合成会话",
			Connection:  view.ConnectionOnline,
			OnOpenInfo:  func() { infoFired++ },
		})
	}, false)
	for _, want := range []string{"合成会话", "在线", "聊天信息菜单", "返回会话列表", "合"} {
		if !tester.HasText(want) {
			t.Fatalf("头部缺少文本 %q: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("返回会话列表"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	tester.Frame()
	if err := tester.Click("聊天信息菜单"); err != nil {
		t.Fatalf("点击菜单失败: %v", err)
	}
	tester.Frame()
	if backFired != 1 {
		t.Fatalf("OnBack 应触发 1 次，实际 %d", backFired)
	}
	if infoFired != 1 {
		t.Fatalf("OnOpenInfo 应触发 1 次，实际 %d", infoFired)
	}
}

// TestConversationHeaderConnectionLabel 连接状态文案与颜色分支：离线显示「离线」。
func TestConversationHeaderConnectionLabel(t *testing.T) {
	for s, want := range map[view.ConnectionState]string{
		view.ConnectionOnline:     "在线",
		view.ConnectionConnecting: "连接中",
		view.ConnectionOffline:    "离线",
	} {
		tester := renderComponent(func(c *ui.Context) {
			ConversationHeader(c, ConversationHeaderProps{Title: "t", Connection: s, Initial: "?"})
		}, false)
		if !tester.HasText(want) {
			t.Fatalf("连接状态 %v 应显示 %q: %v", s, want, tester.Texts())
		}
	}
}
