package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// TestChatListItemRenders 断言会话行渲染标题、摘要、未读徽标与时间。
func TestChatListItemRenders(t *testing.T) {
	chat := view.ChatRow{ID: 7, Title: "合成会话", Initial: "合", LastMessage: "最后一条摘要",
		TimeLabel: "12:00", UnreadCount: 5, IsGroup: true, Muted: true}
	tester := renderComponent(func(c *ui.Context) {
		ChatListItem(c, ChatListItemProps{Chat: chat, Selected: true})
	}, false)
	for _, want := range []string{"合成会话", "最后一条摘要", "5", "12:00", "群"} {
		if !tester.HasText(want) {
			t.Fatalf("会话行缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// TestChatListItemNoDivider 会话 item 底部不应绘制分隔线。
func TestChatListItemNoDivider(t *testing.T) {
	th := themeOf(false)
	chat := view.ChatRow{ID: 7, Title: "合成会话", Initial: "合", LastMessage: "摘要", TimeLabel: "12:00"}
	tester := renderComponent(func(c *ui.Context) {
		ChatListItem(c, ChatListItemProps{Chat: chat})
	}, false)
	_, n := scanPixels(tester.Image(), ui.Rect{X: 0, Y: 62, W: 400, H: 2}, 2,
		func(r, g, b uint8) bool {
			return colorDist(r, g, b, th.Border.R, th.Border.G, th.Border.B) <= 2
		})
	if n != 0 {
		t.Fatalf("会话 item 底部仍有 %d 个分隔线像素", n)
	}
}

// TestChatListItemMetaStacking 右侧元信息应上下两行堆叠：未读徽标在上、时间在下，
// 且两行右缘对齐（019 §5-3 验收）。
func TestChatListItemMetaStacking(t *testing.T) {
	chat := view.ChatRow{ID: 7, Title: "合成会话", Initial: "合", LastMessage: "摘要",
		TimeLabel: "12:00", UnreadCount: 12345}
	tester := renderComponent(func(c *ui.Context) {
		ChatListItem(c, ChatListItemProps{Chat: chat})
	}, false)
	badge, ok := tester.Find("未读数量")
	if !ok {
		t.Fatalf("找不到未读徽标: %v", tester.Texts())
	}
	timeR, ok := tester.Find("12:00")
	if !ok {
		t.Fatalf("找不到时间文本: %v", tester.Texts())
	}
	// 徽标在时间上方
	if badge.Y+badge.H > timeR.Y+1 {
		t.Fatalf("未读徽标应在时间上方: badge=%+v time=%+v", badge, timeR)
	}
	// 两行右缘对齐 ±1 DIP
	dr := (badge.X + badge.W) - (timeR.X + timeR.W)
	if dr < -1 || dr > 1 {
		t.Fatalf("徽标与时间右缘应对齐 ±1 DIP，实测 dr=%.2f: badge=%+v time=%+v", dr, badge, timeR)
	}
	// 长数量应格式化为紧凑文案
	if !tester.HasText("12K") {
		t.Fatalf("12345 应显示为 12K: %v", tester.Texts())
	}
}

// TestChatListItemClick 点击行应触发 OnSelect。
func TestChatListItemClick(t *testing.T) {
	chat := view.ChatRow{ID: 9, Title: "点击我", Initial: "点"}
	clicked := 0
	tester := renderComponent(func(c *ui.Context) {
		ChatListItem(c, ChatListItemProps{Chat: chat, OnSelect: func() { clicked++ }})
	}, false)
	if err := tester.Click("点击我"); err != nil {
		t.Fatalf("点击失败: %v", err)
	}
	tester.Frame()
	if clicked != 1 {
		t.Fatalf("OnSelect 应触发 1 次，实际 %d", clicked)
	}
}

// TestChatListPanelRenders 面板应渲染搜索框、过滤段与全部会话行。
func TestChatListPanelRenders(t *testing.T) {
	chats := []view.ChatRow{
		{ID: 1, Title: "会话甲", Initial: "甲", LastMessage: "甲的摘要", TimeLabel: "11:00"},
		{ID: 2, Title: "会话乙", Initial: "乙", LastMessage: "乙的摘要", TimeLabel: "12:00", UnreadCount: 3},
	}
	query := ""
	filter := 0
	tester := renderComponent(func(c *ui.Context) {
		ChatListPanel(c, ChatListPanelProps{
			Width: 340, Chats: chats, SelectedID: 2,
			Query: &query, Filter: &filter,
		})
	}, false)
	for _, want := range []string{"搜索会话", "会话过滤", "全部", "未读", "群组", "会话甲", "会话乙", "3"} {
		if !tester.HasText(want) {
			t.Fatalf("面板缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// TestSearchBarChange 搜索框输入变化应触发 OnChange 并写入 *Value。
func TestSearchBarChange(t *testing.T) {
	query := ""
	var got string
	tester := renderComponent(func(c *ui.Context) {
		SearchBar(c, SearchBarProps{Value: &query, OnChange: func(q string) { got = q }})
	}, false)
	if err := tester.Click("搜索会话"); err != nil {
		t.Fatalf("聚焦搜索框失败: %v", err)
	}
	tester.Type("abc")
	tester.Frame()
	if query != "abc" {
		t.Fatalf("Value 应被写成 abc，实际 %q", query)
	}
	if got != "abc" {
		t.Fatalf("OnChange 应收到 abc，实际 %q", got)
	}
}
