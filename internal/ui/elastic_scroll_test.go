package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestElasticContactPull(t *testing.T) {
	contacts := make([]ContactRow, 0, 50)
	for i := 0; i < 50; i++ {
		contacts = append(contacts, ContactRow{ID: int64(i + 1), Title: fmt.Sprintf("联系人%02d", i), Initial: "联"})
	}
	st := State{Screen: ScreenContacts, Theme: ThemeLight, Connection: ConnectionOnline,
		Contacts: contacts, SelectedContactID: 1}
	app := New(st, Callbacks{})
	tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	r0, ok := tester.Find("联系人00")
	if !ok {
		t.Fatal("找不到第一行联系人")
	}
	t.Logf("初始 联系人00 Y=%.1f scrollY=%.1f", r0.Y, app.contactScroll.Y)

	// 在联系人区域中心向上滚（越界到顶）：模拟鼠标滚轮一格向上。
	cx := float32(72 + 340/2)
	cy := float32(400)
	for i := 0; i < 3; i++ {
		tester.Wheel(cx, cy, 0, -30)
		tester.Frame()
	}
	r1, _ := tester.Find("联系人00")
	t.Logf("越界滚动后 联系人00 Y=%.1f (应 > %.1f，即内容被向下拽出)", r1.Y, r0.Y)
	if r1.Y <= r0.Y+1 {
		t.Fatalf("顶部继续上滚应产生向下回弹位移，实际未变或上移：%.1f -> %.1f", r0.Y, r1.Y)
	}
}

func TestElasticSettle(t *testing.T) {
	contacts := make([]ContactRow, 0, 50)
	for i := 0; i < 50; i++ {
		contacts = append(contacts, ContactRow{ID: int64(i + 1), Title: fmt.Sprintf("联系人%02d", i), Initial: "联"})
	}
	st := State{Screen: ScreenContacts, Theme: ThemeLight, Connection: ConnectionOnline, Contacts: contacts, SelectedContactID: 1}
	app := New(st, Callbacks{})
	tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	r0, _ := tester.Find("联系人00")
	tester.Wheel(242, 400, 0, -30)
	tester.Frame()
	r1, _ := tester.Find("联系人00")
	if r1.Y <= r0.Y+1 {
		t.Fatalf("应越界下移: %.1f -> %.1f", r0.Y, r1.Y)
	}
	// 停手，多帧推进让弹簧弹回。
	for i := 0; i < 40; i++ {
		tester.Advance(16 * time.Millisecond)
		tester.Frame()
	}
	r2, _ := tester.Find("联系人00")
	t.Logf("弹回: 初始 %.1f 越界 %.1f 回弹后 %.1f", r0.Y, r1.Y, r2.Y)
	if r2.Y > r0.Y+2 || r2.Y < r0.Y-2 {
		t.Fatalf("停手后应弹回原位 %.1f，实际 %.1f", r0.Y, r2.Y)
	}
}
