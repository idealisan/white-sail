package components

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 组件级测试（docs/019 §6）：用合成数据单独渲染一个组件，断言文本、像素与回调。

var shotContact = view.ContactRow{ID: 7, Title: "Synthetic Contact", Initial: "S", AvatarColor: 0x4A90D9}

// hasColor 报告 img 中是否存在与 col 完全相同的像素（不透明颜色直比较 RGBA）。
func hasColor(img *image.RGBA, col ui.Color) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R == col.R && c.G == col.G && c.B == col.B && c.A == col.A {
				return true
			}
		}
	}
	return false
}

// 选中行底色为主题 Accent，未选中行没有 Accent 底色（hover 在 Tester 中不触发）。
func TestContactListItemSelectedUsesAccent(t *testing.T) {
	var th *ui.Theme
	render := func(selected bool) *ui.Tester {
		tester := ui.NewTesterWith(func(c *ui.Context) {
			th = c.Theme()
			ContactListItem(c, ContactListItemProps{Contact: shotContact, Selected: selected})
		}, 300, 100, ui.TesterOptions{})
		tester.Frame()
		return tester
	}
	if !hasColor(render(true).Image(), th.Accent) {
		t.Fatal("选中行应填充主题 Accent 底色")
	}
	if hasColor(render(false).Image(), th.Accent) {
		t.Fatal("未选中行不应出现 Accent 底色")
	}
}

// TestContactListItemNoDivider 联系人 item 底部不应绘制分隔线。
func TestContactListItemNoDivider(t *testing.T) {
	th := themeOf(false)
	tester := renderComponent(func(c *ui.Context) {
		ContactListItem(c, ContactListItemProps{Contact: shotContact})
	}, false)
	_, n := scanPixels(tester.Image(), ui.Rect{X: 0, Y: 62, W: 400, H: 2}, 2,
		func(r, g, b uint8) bool {
			return colorDist(r, g, b, th.Border.R, th.Border.G, th.Border.B) <= 2
		})
	if n != 0 {
		t.Fatalf("联系人 item 底部仍有 %d 个分隔线像素", n)
	}
}

// 点击联系人行触发 OnSelect(id)，且行内展示名称与类型。
func TestContactListItemClickFiresOnSelect(t *testing.T) {
	var got int64
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ContactListItem(c, ContactListItemProps{
			Contact:  shotContact,
			Selected: false,
			OnSelect: func(id int64) { got = id },
		})
	}, 300, 100, ui.TesterOptions{})
	tester.Frame()
	if !tester.HasText("Synthetic Contact") || !tester.HasText("私聊") {
		t.Fatalf("联系人行应显示名称与类型，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("Synthetic Contact"); err != nil {
		t.Fatalf("点击联系人行失败: %v", err)
	}
	if got != 7 {
		t.Fatalf("OnSelect 应收到联系人 ID 7，实际 %d", got)
	}

	group := ui.NewTesterWith(func(c *ui.Context) {
		ContactListItem(c, ContactListItemProps{
			Contact: view.ContactRow{ID: 8, Title: "Synthetic Group", Initial: "G", IsGroup: true},
		})
	}, 300, 100, ui.TesterOptions{})
	group.Frame()
	if !group.HasText("群组") {
		t.Fatalf("群组联系人应显示「群组」，实际文本: %v", group.Texts())
	}
}

// 面板渲染标题与列表，点击列表行冒泡 OnSelect；List 状态由调用方持有。
func TestContactListPanelRendersListAndSelects(t *testing.T) {
	var got int64
	list := &ui.ListState{}
	contacts := []view.ContactRow{
		{ID: 7, Title: "Synthetic Contact A", Initial: "A", AvatarColor: 0x2563eb},
		{ID: 8, Title: "Synthetic Contact B", Initial: "B", AvatarColor: 0x16a34a, IsGroup: true},
	}
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ContactListPanel(c, ContactListPanelProps{
			Width:      340,
			Contacts:   contacts,
			SelectedID: 7,
			List:       list,
			OnSelect:   func(id int64) { got = id },
		})
	}, 340, 700, ui.TesterOptions{})
	tester.Frame()
	for _, want := range []string{"联系人", "已缓存会话中的联系人", "Synthetic Contact A", "Synthetic Contact B"} {
		if !tester.HasText(want) {
			t.Fatalf("面板缺少文本 %q，实际文本: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("Synthetic Contact B"); err != nil {
		t.Fatalf("点击列表行失败: %v", err)
	}
	if got != 8 {
		t.Fatalf("OnSelect 应收到 8，实际 %d", got)
	}
	if list.Key == nil {
		t.Fatal("面板应设置虚拟列表的 Key 函数")
	}
	if k := list.Key(1); k != any(int64(8)) {
		t.Fatalf("Key(1) 应为联系人 ID 8，实际 %v", k)
	}
}

// 未选中联系人时详情面板显示提示，不渲染「发消息」。
func TestContactInfoPanelEmpty(t *testing.T) {
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ContactInfoPanel(c, ContactInfoPanelProps{Contact: nil})
	}, 400, 700, ui.TesterOptions{})
	tester.Frame()
	if !tester.HasText("从左侧选择一个联系人查看详情") {
		t.Fatalf("空面板应显示选择提示，实际文本: %v", tester.Texts())
	}
	if tester.HasText("发消息") {
		t.Fatal("未选中联系人时不应渲染「发消息」")
	}
}

// 详情面板渲染资料与「发消息」，点击按钮触发 OnSendMessage(id)。
func TestContactInfoPanelSendMessage(t *testing.T) {
	var got int64
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ContactInfoPanel(c, ContactInfoPanelProps{
			Contact:       &shotContact,
			OnSendMessage: func(id int64) { got = id },
		})
	}, 400, 700, ui.TesterOptions{})
	tester.Frame()
	for _, want := range []string{"联系人详情", "Synthetic Contact", "私聊联系人", "发消息", "类型", "私聊"} {
		if !tester.HasText(want) {
			t.Fatalf("详情面板缺少文本 %q，实际文本: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("发消息"); err != nil {
		t.Fatalf("点击发消息失败: %v", err)
	}
	if got != 7 {
		t.Fatalf("OnSendMessage 应收到联系人 ID 7，实际 %d", got)
	}
}

// 窄屏覆盖页（Stacked）顶部显示返回箭头，点击触发 OnClose。
func TestContactInfoPanelStackedBackButton(t *testing.T) {
	closed := false
	tester := ui.NewTesterWith(func(c *ui.Context) {
		ContactInfoPanel(c, ContactInfoPanelProps{
			Contact: &shotContact,
			Stacked: true,
			OnClose: func() { closed = true },
		})
	}, 400, 700, ui.TesterOptions{})
	tester.Frame()
	if err := tester.Click("返回联系人"); err != nil {
		t.Fatalf("点击返回箭头失败: %v", err)
	}
	if !closed {
		t.Fatal("点击返回箭头应触发 OnClose")
	}
}
