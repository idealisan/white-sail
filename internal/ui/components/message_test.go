package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 渲染单个组件的小助手：开一个 400×240 的 tester，scale=2，画两帧拿稳定帧。
func renderComponent(viewFn func(c *ui.Context), dark bool) *ui.Tester {
	tester := ui.NewTesterWith(viewFn, 400, 240, ui.TesterOptions{Dark: dark})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return tester
}

// TestBubbleFillAndStroke 断言气泡是「填充 + 描边」两层：outgoing 气泡跟随
// 主题强调色（Accent / AccentHover），描边色也能扫到（019 §5-2 验收）。
func TestBubbleFillAndStroke(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := themeOf(dark)
		fill, border := th.Accent, th.AccentHover
		tester := renderComponent(func(c *ui.Context) {
			Bubble(c, BubbleProps{Text: "你好", Outgoing: true, Status: view.MessageSent})
		}, dark)
		img := tester.Image()
		whole := ui.Rect{X: 0, Y: 0, W: 400, H: 240}
		bbox, n := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, fill.R, fill.G, fill.B) <= 6
		})
		if n < 100 {
			t.Fatalf("dark=%v 气泡填充像素太少: %d", dark, n)
		}
		wr, wg, wb := border.R, border.G, border.B
		_, nStroke := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, wr, wg, wb) <= 6
		})
		if nStroke < 20 {
			t.Fatalf("dark=%v 气泡描边像素太少: %d（bubbleShape 应整体闭合描边）", dark, nStroke)
		}
		_ = bbox
	}
}

// TestTicksOnlyOnOutgoing 状态勾只出现在 outgoing 消息上（2026-12-04 用户要求）：
// incoming 已读 = 0 个勾；outgoing 已读 = 2 个勾（双勾重叠 1/2），已发送 = 1 个。
func TestTicksOnlyOnOutgoing(t *testing.T) {
	cases := []struct {
		msg  view.MessageRow
		want int
	}{
		{view.MessageRow{ID: 1, ChatID: 1, Text: "对方", TimeLabel: "13:00", Status: view.MessageRead}, 0},
		{view.MessageRow{ID: 1, ChatID: 1, Text: "我的", TimeLabel: "13:01", Outgoing: true, Status: view.MessageRead}, 2},
		{view.MessageRow{ID: 1, ChatID: 1, Text: "我的", TimeLabel: "13:01", Outgoing: true, Status: view.MessageSent}, 1},
		{view.MessageRow{ID: 1, ChatID: 1, Text: "我的", TimeLabel: "13:01", Outgoing: true, Status: view.MessageSending}, 0},
	}
	for _, tc := range cases {
		tester := renderComponent(func(c *ui.Context) {
			MessageItem(c, MessageItemProps{Msg: tc.msg})
		}, false)
		if n := countTextInTester(tester, "✓"); n != tc.want {
			t.Fatalf("msg=%+v 勾数量 = %d, want %d", tc.msg, n, tc.want)
		}
	}
}

// TestDoubleTickOverlap 已读双勾应相互重叠 1/2（第二个勾负左 Margin -13 DIP）。
// 像素断言：浅色主题勾色 #22c55e 的墨水 bbox 宽度应明显小于两个独立勾的宽度
// （2 × 约 11 DIP advance + Gap 4），即两勾发生了重叠。
func TestDoubleTickOverlap(t *testing.T) {
	msg := view.MessageRow{ID: 1, ChatID: 1, Text: "已读消息正文", TimeLabel: "13:01", Outgoing: true, Status: view.MessageRead}
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg})
	}, false)
	if n := countTextInTester(tester, "✓"); n != 2 {
		t.Fatalf("已读应有两个勾，实际 %d", n)
	}
	img := tester.Image()
	whole := ui.Rect{X: 0, Y: 0, W: 400, H: 240}
	bbox, n := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
		return colorDist(r, g, b, 0x22, 0xc5, 0x5e) <= 30
	})
	if n == 0 {
		t.Fatalf("扫不到勾的绿色像素")
	}
	// 两个独立勾的墨水宽 ≈ 2×4 + gap 4 + advance 差 ≈ 19 DIP；重叠 1/2 后 ≈ 11~13 DIP。
	if bbox.W > 16 {
		t.Fatalf("双勾墨水宽 %.2f DIP，超过 16 说明没有重叠（bbox=%+v n=%d）", bbox.W, bbox, n)
	}
}

// TestTimeOutsideBubble 时间在气泡外部且下对齐（016 第二轮布局，019 §5-2 验收）：
// outgoing 消息的时间在气泡左侧、底边与气泡底边平齐（±1 DIP）。
func TestTimeOutsideBubble(t *testing.T) {
	msg := view.MessageRow{ID: 1, ChatID: 1, Text: "我的消息正文", TimeLabel: "13:01", Outgoing: true, Status: view.MessageSent}
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg})
	}, false)
	timeR, ok := tester.Find("13:01")
	if !ok {
		t.Fatalf("找不到时间文本: %v", tester.Texts())
	}
	img := tester.Image()
	whole := ui.Rect{X: 0, Y: 0, W: 400, H: 240}
	accent := themeOf(false).Accent
	bubbleBBox, n := scanPixels(img, whole, 2, func(r, g, b uint8) bool {
		return colorDist(r, g, b, accent.R, accent.G, accent.B) <= 6
	})
	if n < 100 {
		t.Fatalf("扫不到 outgoing 气泡填充，n=%d", n)
	}
	// 时间在气泡左侧（外部）
	if timeR.X+timeR.W > bubbleBBox.X+0.5 {
		t.Fatalf("时间应在气泡左侧外部: time=%+v bubble=%+v", timeR, bubbleBBox)
	}
	// 底边对齐 ±2.5 DIP（016 记录的容差；字体行高在 2x 渲染下有 1~2 DIP 取整误差）。
	dy := (timeR.Y + timeR.H) - (bubbleBBox.Y + bubbleBBox.H)
	if dy < -2.5 || dy > 2.5 {
		t.Fatalf("时间应与气泡底边对齐 ±2.5 DIP，实测 dy=%.2f: time=%+v bubble=%+v", dy, timeR, bubbleBBox)
	}
}

// TestMessageListRendersRows 消息列表应渲染日期分隔行与每条消息。
func TestMessageListRendersRows(t *testing.T) {
	msgs := []view.MessageRow{
		{ID: 1, ChatID: 1, Text: "第一条", TimeLabel: "13:00", DateLabel: "今天"},
		{ID: 2, ChatID: 1, Text: "第二条", TimeLabel: "13:01", Outgoing: true, Status: view.MessageRead},
	}
	tester := renderComponent(func(c *ui.Context) {
		MessageList(c, MessageListProps{Msgs: msgs})
	}, false)
	for _, want := range []string{"今天", "第一条", "第二条", "13:00", "13:01"} {
		if !tester.HasText(want) {
			t.Fatalf("列表缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// 群聊头像验证：对方消息应渲染发送者昵称首字（不再画空位）。
func TestGroupMessageShowsSenderAvatar(t *testing.T) {
	msg := view.MessageRow{
		ID: 1, ChatID: 7, SenderID: 8,
		SenderName: "张 三", SenderInitial: "张", SenderColor: 0x4A90D9,
		Text: "群聊消息", TimeLabel: "13:00",
	}
	tester := renderComponent(func(c *ui.Context) {
		MessageItem(c, MessageItemProps{Msg: msg})
	}, false)
	if !tester.HasText("张") {
		t.Fatalf("群聊消息应显示发送者头像首字，实际文本: %v", tester.Texts())
	}
}

// TestMessageAvatarDeletedUser 已注销用户应绘制空白头像，不显示“我”或“？”占位。
func TestMessageAvatarDeletedUser(t *testing.T) {
	msg := view.MessageRow{
		ID: 1, ChatID: 7, SenderID: 9,
		SenderName: "", SenderInitial: "", SenderColor: 0,
		SenderDeleted: true,
		Text:          "", TimeLabel: "",
	}
	tester := renderComponent(func(c *ui.Context) {
		MessageAvatar(c, MessageItemProps{Msg: msg})
	}, false)
	if tester.HasText("?") {
		t.Fatalf("已注销用户头像不应显示 ? 占位，实际文本: %v", tester.Texts())
	}
	if tester.HasText("我") {
		t.Fatalf("已注销用户头像不应显示 我，实际文本: %v", tester.Texts())
	}
}

// TestMessageAvatarChannelViaFindChat 频道消息通过 FindChat 回退到频道头像首字。
func TestMessageAvatarChannelViaFindChat(t *testing.T) {
	msg := view.MessageRow{
		ID: 1, ChatID: 7, SenderID: 0,
		SenderName: "", SenderInitial: "", SenderColor: 0,
		SenderDeleted: false,
		Text:          "", TimeLabel: "",
	}
	findChat := func(chatID int64) *view.ChatRow {
		if chatID == 7 {
			return &view.ChatRow{ID: 7, Title: "频道", Initial: "频", AvatarColor: 0x4A90D9}
		}
		return nil
	}
	tester := renderComponent(func(c *ui.Context) {
		MessageAvatar(c, MessageItemProps{Msg: msg, FindChat: findChat})
	}, false)
	if !tester.HasText("频") {
		t.Fatalf("频道消息应显示频道首字，实际文本: %v", tester.Texts())
	}
}
