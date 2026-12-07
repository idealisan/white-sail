package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// 用 mygo 的无窗口 Tester 渲染各个界面，确保 view 在任何状态下都不会 panic。
func TestScreensRender(t *testing.T) {
	cases := []struct {
		name string
		st   State
		want string
	}{
		{
			name: "credentials",
			st:   State{Screen: ScreenCredentials, Theme: ThemeLight},
			want: "欢迎使用 White Sail",
		},
		{
			name: "login phone",
			st: State{Screen: ScreenLogin, LoginStep: LoginPhone, Theme: ThemeLight,
				Error: "手机号格式不正确", Busy: false},
			want: "手机号",
		},
		{
			name: "login code app delivery",
			st: State{Screen: ScreenLogin, LoginStep: LoginCode, Theme: ThemeLight,
				CodeDelivery: CodeDeliveryApp,
				CodeHint:     "渠道：Telegram 客户端消息。验证码已发送到你其他已登录的 Telegram 客户端，请在那台设备上查看。",
				Busy:         false},
			want: "渠道：Telegram 客户端消息",
		},
		{
			name: "contacts",
			st: State{Screen: ScreenContacts, Theme: ThemeLight,
				Contacts: []ContactRow{{ID: 1, Title: "Synthetic Contact A", Initial: "A", AvatarColor: 0x4A90D9}}},
			want: "联系人",
		},
		{
			name: "login 2fa",
			st:   State{Screen: ScreenLogin, LoginStep: LoginTwoFactor, Theme: ThemeDark},
			want: "两步验证",
		},
		{
			name: "main no selection",
			st:   State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline},
			want: "从左侧选择一个会话开始聊天",
		},
		{
			name: "main empty chat",
			st: State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
				Chats: []ChatRow{{ID: 1, Title: "张三", Initial: "张"}}, SelectedChatID: 1},
			want: "还没有消息",
		},
		{
			name: "main with messages",
			st: State{
				Screen: ScreenMain, Theme: ThemeDark, Connection: ConnectionOnline,
				Chats:          []ChatRow{{ID: 1, Title: "张三", Initial: "张", LastMessage: "收到"}},
				SelectedChatID: 1,
				Messages: []MessageRow{
					{ID: 10, ChatID: 1, Text: "早上好", DateLabel: "今天", TimeLabel: "09:58", Status: MessageRead},
					{ID: 11, ChatID: 1, Text: "好的", Outgoing: true, TimeLabel: "10:01", Status: MessageSent},
				},
				HasMoreMessages: true,
			},
			want: "早上好",
		},
		{
			name: "settings",
			st: State{Screen: ScreenSettings, Theme: ThemeLight,
				Account: Account{Phone: "+86 **** **** 1234", Username: "@demo"},
				APIID:   "1234567", APIHash: "0123456789ab...", Version: "v0.1.0",
				ProxyEnabled: true,
				Proxies:      []ProxyRow{{ID: "p1", Addr: "127.0.0.1", Port: "10808", Selected: true}}},
			want: "网络代理",
		},
		{
			name: "settings empty proxy list",
			st: State{Screen: ScreenSettings, Theme: ThemeLight,
				SettingsSection: SettingsProxy},
			want: "还没有代理配置",
		},
		{
			name: "proxy panel list",
			st: State{Screen: ScreenSettings, ProxyPanel: true, ProxyEnabled: true,
				Proxies: []ProxyRow{{ID: "p1", Addr: "127.0.0.1", Port: "10808", Selected: true}}},
			want: "添加代理",
		},
		{
			name: "proxy panel edit",
			st: State{Screen: ScreenSettings, ProxyPanel: true,
				ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}},
			want: "保存",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(tc.st, Callbacks{})
			tester := ui.NewTester(a.view, 1100, 720)
			tester.Frame()
			if !tester.HasText(tc.want) {
				t.Fatalf("界面缺少文本 %q，实际文本: %v", tc.want, tester.Texts())
			}
		})
	}
}

func TestFormatCountCompact(t *testing.T) {
	cases := map[int]string{
		0: "0", 99: "99", 9999: "9999", 10000: "10K", 15000: "15K",
		1000000: "1M", 2500000: "2.5M", 1000000000: "1B", -1: "",
	}
	for input, want := range cases {
		if got := formatCount(input); got != want {
			t.Fatalf("formatCount(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestMutedChatRenderHasNoTextBadge(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Muted Chat", Initial: "M", UnreadCount: 3, Muted: true}},
		SelectedChatID: 0}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()
	if tester.HasText("免打扰") {
		t.Fatal("免打扰会话不应再显示文字标记")
	}
}

// 会话行右侧应是上下两行：未读数量在上、时间在下。
func TestChatRowMetaStacking(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats: []ChatRow{{
			ID: 1, Title: "Synthetic Layout", Initial: "S",
			LastMessage: "摘要", TimeLabel: "23:59", UnreadCount: 7, Muted: true,
		}}}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()

	title, ok := tester.Find("Synthetic Layout")
	if !ok {
		t.Fatalf("未找到会话标题，实际文本: %v", tester.Texts())
	}
	count, ok := tester.Find("7")
	if !ok {
		t.Fatalf("未找到未读数量，实际文本: %v", tester.Texts())
	}
	clock, ok := tester.Find("23:59")
	if !ok {
		t.Fatalf("未找到时间标签，实际文本: %v", tester.Texts())
	}
	if count.Y >= clock.Y {
		t.Fatalf("未读数量应位于时间上方：count.y=%v time.y=%v", count.Y, clock.Y)
	}
	if count.X <= title.X {
		t.Fatalf("未读数量应在标题右侧：count.x=%v title.x=%v", count.X, title.X)
	}
	if clock.X <= title.X {
		t.Fatalf("时间应在标题右侧：time.x=%v title.x=%v", clock.X, title.X)
	}
}

// 四区布局：窄导航在第一列，列表列固定宽度，内容区从列表列右侧开始。
func TestFourColumnLayout(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats: []ChatRow{{ID: 1, Title: "Synthetic Layout", Initial: "S"}}}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()

	nav, ok := tester.Find("会话")
	if !ok {
		t.Fatalf("未找到导航项，实际文本: %v", tester.Texts())
	}
	search, ok := tester.Find("搜索会话")
	if !ok {
		t.Fatalf("未找到第二列搜索框，实际文本: %v", tester.Texts())
	}
	content, ok := tester.Find("从左侧选择一个会话开始聊天")
	if !ok {
		t.Fatalf("未找到第三列空状态，实际文本: %v", tester.Texts())
	}
	if nav.X >= 72 {
		t.Fatalf("第一列导航应在 72 DIP 内：nav.x=%v", nav.X)
	}
	// 2026-12-04 修订：导航格占满整列（x=0、宽=72），内容左对齐（左距 12 DIP，
	// 截图确认）；这里断言格子本身铺满第一列。
	if nav.X != 0 || nav.W != 72 {
		t.Fatalf("导航格应占满第一列（x=0,w=72），实际 x=%v w=%v", nav.X, nav.W)
	}
	if search.X < 72 || search.X >= 412 {
		t.Fatalf("第二列应从导航右侧开始、宽度大于第一列：search.x=%v", search.X)
	}
	if content.X <= search.X {
		t.Fatalf("第三列内容区应在第二列右侧：content.x=%v search.x=%v", content.X, search.X)
	}
}

// 输入区：输入框与发送键等高且垂直对齐（2026-12-04 修订，之前高度不一致）。
func TestComposerInputAndSendAligned(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
		Messages: []MessageRow{{ID: 1, ChatID: 1, Text: "你好", TimeLabel: "13:00", Status: MessageRead}}}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 900, 700)
	tester.Frame()
	input, okIn := tester.Find("消息")
	send, okSend := tester.Find("发送")
	if !okIn || !okSend {
		t.Fatalf("缺少输入框/发送键标签，实际文本: %v", tester.Texts())
	}
	if input.H != send.H {
		t.Fatalf("输入框与发送键应等高: input.h=%v send.h=%v", input.H, send.H)
	}
	inCY, sendCY := input.Y+input.H/2, send.Y+send.H/2
	if inCY-sendCY > 1 || sendCY-inCY > 1 {
		t.Fatalf("输入框与发送键应垂直对齐: input.cy=%v send.cy=%v", inCY, sendCY)
	}
}

// 017 回归测试：incoming/outgoing 气泡都必须是「矩形 + 尖角」一体的闭合路径。
// 逐像素断言：填充中心 = 气泡底色；尖角内 = 气泡底色；尖角外（头像间隔内）= 背景；
// 尖角侧竖边（避开尖角底边处）有描边（≠ 背景）。
// 此前 bubbleShape 的 incoming 分支路径塌陷，只有尖角三角被画出来（docs/017）。
func TestBubblePathFilledAndStroked(t *testing.T) {
	run := func(t *testing.T, dark bool, bg, surface, outgoingBG ui.Color) {
		theme := ThemeLight
		if dark {
			theme = ThemeDark
		}
		st := State{Screen: ScreenMain, Theme: theme, Connection: ConnectionOnline,
			Chats:          []ChatRow{{ID: 1, Title: "林晓", Initial: "林", AvatarColor: 0x4a90d9}},
			SelectedChatID: 1,
			Messages: []MessageRow{
				{ID: 1, ChatID: 1, Text: "对方消息一", TimeLabel: "13:00", Status: MessageRead},
				{ID: 2, ChatID: 1, Text: "我的消息二", TimeLabel: "13:01", Outgoing: true, Status: MessageRead},
			}}
		app := New(st, Callbacks{})
		tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: dark})
		tester.SetScale(2) // 像素 = DIP × 2
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		at := func(x, y float32) ui.Color {
			c := img.RGBAAt(int(x*2), int(y*2))
			return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
		}
		eq := func(name string, got, want ui.Color) {
			if got != want {
				t.Errorf("dark=%v %s: got #%02x%02x%02x want #%02x%02x%02x",
					dark, name, got.R, got.G, got.B, want.R, want.G, want.B)
			}
		}
		in, okIn := tester.Find("对方消息一")
		out, okOut := tester.Find("我的消息二")
		if !okIn || !okOut {
			t.Fatalf("dark=%v 找不到消息文字: %v", dark, tester.Texts())
		}
		// 气泡几何：incoming Padding(9,14,9,14)；outgoing 右 padding 是 34（给内部右下角
		// 的状态勾留位，2026-12-04 时间/勾外置修订）。尖角中心在气泡顶+17、向头像侧伸出
		// 6 DIP，头像间隔 10 DIP。
		inL, inT := in.X-14, in.Y-9
		outR, outT := out.X+out.W+34, out.Y-9
		eq("背景", at(640, 80), bg)
		eq("incoming 填充中心", at(in.X+in.W/2, in.Y+in.H/2), surface)
		eq("incoming 尖角内", at(inL-3, inT+17), surface)
		eq("incoming 尖角外(间隔内)", at(inL-8, inT+17), bg)
		eq("outgoing 填充中心", at(out.X+out.W/2, out.Y+out.H/2), outgoingBG)
		eq("outgoing 尖角内", at(outR+3, outT+17), outgoingBG)
		eq("outgoing 尖角外(间隔内)", at(outR+8, outT+17), bg)
		// 尖角侧竖边描边：取尖角下方一段（cy+12，避开尖角底边 cy±5 与圆角）。
		// 描边仅 1 DIP，单点可能落在填充/背景上，改为在边缘 ±1 DIP 内找描边色。
		edgeStroke := func(x, y float32, fill ui.Color) bool {
			for _, dx := range []float32{-1, -0.5, 0, 0.5, 1} {
				c := at(x+dx, y)
				if colorDist(c.R, c.G, c.B, fill.R, fill.G, fill.B) > 12 &&
					colorDist(c.R, c.G, c.B, bg.R, bg.G, bg.B) > 12 {
					return true
				}
			}
			return false
		}
		if !edgeStroke(inL, inT+12+17, surface) {
			t.Errorf("dark=%v incoming 尖角侧竖边应有描边，但边缘附近只有填充或背景色", dark)
		}
		if !edgeStroke(outR, outT+12+17, outgoingBG) {
			t.Errorf("dark=%v outgoing 尖角侧竖边应有描边，但边缘附近只有填充或背景色", dark)
		}
	}
	run(t, false, ui.Hex("#ffffff"), ui.Hex("#f4f4f5"), ui.LightTheme().Accent)
	run(t, true, ui.Hex("#18181b"), ui.Hex("#27272a"), ui.DarkTheme().Accent)
}

// 016 修订（2026-12-04）：状态勾只出现在自己发出的消息上；已读显示两个「✓」
// （第二个负左 Margin -13，像素上重叠 1/2，见 TestReadTicksOverlap），
// 已发送一个「✓」，对方消息不显示勾。
func TestStatusTicksOnlyOnOutgoing(t *testing.T) {
	countTicks := func(msgs ...MessageRow) int {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
			Messages: msgs}
		app := New(st, Callbacks{})
		tester := ui.NewTester(app.view, 900, 700)
		tester.Frame()
		n := 0
		for _, s := range tester.Texts() {
			if s == "✓" {
				n++
			}
		}
		return n
	}
	if n := countTicks(MessageRow{ID: 1, ChatID: 1, Text: "对方消息", TimeLabel: "13:00", Status: MessageRead}); n != 0 {
		t.Fatalf("对方消息不应显示状态勾，实际 %d 个", n)
	}
	if n := countTicks(MessageRow{ID: 1, ChatID: 1, Text: "我的消息", TimeLabel: "13:01", Outgoing: true, Status: MessageRead}); n != 2 {
		t.Fatalf("自己消息已读应显示两个勾，实际 %d 个", n)
	}
	if n := countTicks(MessageRow{ID: 1, ChatID: 1, Text: "我的消息", TimeLabel: "13:01", Outgoing: true, Status: MessageSent}); n != 1 {
		t.Fatalf("自己消息已发送应显示一个勾，实际 %d 个", n)
	}
}

// scanPixels 在 img 中扫描 DIP 矩形 r（scale 为 tester scale）内满足 pred 的像素，
// 返回命中 bbox（DIP）与命中数。
func scanPixels(img *image.RGBA, r ui.Rect, scale float32, pred func(r, g, b uint8) bool) (ui.Rect, int) {
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	x1, y1 := int((r.X+r.W)*scale), int((r.Y+r.H)*scale)
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if pred(c.R, c.G, c.B) {
				n++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if n == 0 {
		return ui.Rect{}, 0
	}
	return ui.Rect{X: float32(minX) / scale, Y: float32(minY) / scale,
		W: float32(maxX-minX+1) / scale, H: float32(maxY-minY+1) / scale}, n
}

func colorDist(r1, g1, b1, r2, g2, b2 uint8) int {
	d := int(r1) - int(r2)
	if d < 0 {
		d = -d
	}
	d2 := int(g1) - int(g2)
	if d2 < 0 {
		d2 = -d2
	}
	d3 := int(b1) - int(b2)
	if d3 < 0 {
		d3 = -d3
	}
	return d + d2 + d3
}

// 2026-12-04 像素回归：发送按钮箭头在按钮内横向居中。
// 根因记录：默认 Padding 左右 14 使内容区只剩 16 DIP，20px 箭头溢出，
// justify center 溢出时退化为 start，箭头右偏 2 DIP（实测 dx=+2.00）。
// 修复为 Padding(6,12) 后断言 |dx| <= 0.75 DIP。
func TestSendArrowCentered(t *testing.T) {
	for _, dark := range []bool{false, true} {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
			Messages: []MessageRow{{ID: 1, ChatID: 1, Text: "消息", TimeLabel: "13:00", Outgoing: true, Status: MessageSent}}}
		app := New(st, Callbacks{})
		app.d.message = "非空，让发送按钮启用"
		tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: dark})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		btn, ok := tester.Find("发送")
		if !ok {
			t.Fatalf("dark=%v 找不到发送按钮: %v", dark, tester.Texts())
		}
		// 底色取按钮内左缘 3 DIP 处（避开圆角与箭头）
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

// 2026-12-04 像素回归：搜索框 placeholder 文字纵向居中。
// 根因记录：TextInput 默认 Padding 上下 6/6 时，line box 居中但文字墨水中心偏下
// 1 DIP（实测 dy=+1.00）；改为 Padding(5,10,7,10) 抵消后断言 |dy| <= 0.75 DIP。
func TestSearchInputTextCentered(t *testing.T) {
	for _, dark := range []bool{false, true} {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1}
		app := New(st, Callbacks{})
		tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: dark})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		box, ok := tester.Find("搜索会话")
		if !ok {
			t.Fatalf("dark=%v 找不到搜索框: %v", dark, tester.Texts())
		}
		// 底色取框内左上 inset 3 DIP 处（表面填充）
		base := img.RGBAAt(int((box.X+3)*2), int((box.Y+3)*2))
		text, n := scanPixels(img, box, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, base.R, base.G, base.B) > 90
		})
		if n == 0 {
			t.Fatalf("dark=%v 搜索框内找不到文字像素", dark)
		}
		dy := (text.Y + text.H/2) - (box.Y + box.H/2)
		if dy < -0.75 || dy > 0.75 {
			t.Fatalf("dark=%v 搜索框文字纵向偏移 %.2f DIP（应居中 ±0.75 内）: box=%+v text=%+v", dark, dy, box, text)
		}
	}
}

// 2026-12-04 像素回归：已读双勾渲染为重叠的一团绿色（第二个勾负左 Margin -13，
// 中心距 = 勾宽一半），而不是两个分开的勾（修复前实测两段间隙 11 DIP、跨度 19 DIP）。
// 勾在气泡内部右下角（2026-12-04 时间/勾外置修订），扫描区取气泡范围。
// 断言绿色像素连成 1 段且总跨度 <= 10 DIP。
func TestReadTicksOverlap(t *testing.T) {
	for _, dark := range []bool{false, true} {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
			Messages: []MessageRow{{ID: 1, ChatID: 1, Text: "我的消息", TimeLabel: "13:01", Outgoing: true, Status: MessageRead}}}
		app := New(st, Callbacks{})
		tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: dark})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		mt, ok := tester.Find("我的消息")
		if !ok {
			t.Fatalf("dark=%v 找不到消息文字: %v", dark, tester.Texts())
		}
		// outgoing 气泡 = 文字 rect 外扩 padding(9, 34, 9, 14)
		zone := ui.Rect{X: mt.X - 14, Y: mt.Y - 9, W: mt.W + 14 + 34, H: mt.H + 18}
		green := func(r, g, b uint8) bool {
			return g > 150 && int(g)-int(r) > 60 && int(g)-int(b) > 30
		}
		gb, n := scanPixels(img, zone, 2, green)
		if n == 0 {
			t.Fatalf("dark=%v 时间行右侧找不到绿色勾像素", dark)
		}
		// 按 x 列分段，间隙 > 3px（1.5 DIP）断开
		x0, x1 := int(zone.X*2), int((zone.X+zone.W)*2)
		y0, y1 := int(zone.Y*2), int((zone.Y+zone.H)*2)
		colHit := map[int]bool{}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				if green(c.R, c.G, c.B) {
					colHit[x] = true
				}
			}
		}
		segs, start, last := 0, -1, -1
		for x := x0; x <= x1; x++ {
			hit := colHit[x]
			if hit && start < 0 {
				start = x
			}
			if !hit && start >= 0 && (last < 0 || x-last > 3) {
				segs++
				start = -1
			}
			if hit {
				last = x
			}
		}
		if start >= 0 {
			segs++
		}
		if segs != 1 || gb.W > 10 {
			t.Fatalf("dark=%v 双勾应重叠成 1 段且跨度<=10 DIP，实际段数=%d 跨度=%.2f bbox=%+v", dark, segs, gb.W, gb)
		}
	}
}

// 2026-12-04 像素回归：第四列（会话信息）顶部不应有横线。
// 根因记录：chatInfoColumn 原 BorderWidth(1,0,0,0)，mygo 边框是 CSS 顺序
// (top,right,bottom,left)，画出来的是顶部 1px 线；改为 (0,0,0,1) 左侧竖边框。
// 断言：宽屏下第四列顶部 3 DIP 条带内与背景色差异>25 的像素 < 50 个
// （修复前一条 1 DIP 线在 scale 2 下约 1300+ 像素）。
func TestChatInfoColumnNoTopLine(t *testing.T) {
	for _, dark := range []bool{false, true} {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline, ChatInfoPanel: true,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
			Messages: []MessageRow{{ID: 1, ChatID: 1, Text: "消息", TimeLabel: "13:00", Status: MessageSent}}}
		app := New(st, Callbacks{})
		tester := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Dark: dark}) // W≥1112 且详情打开，第四列出现
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		title, ok := tester.Find("会话信息")
		if !ok {
			t.Fatalf("dark=%v 找不到「会话信息」标题（第四列未出现？）: %v", dark, tester.Texts())
		}
		// 第四列左缘 ≈ 标题 X - 左 padding(24)，宽 detailW=340
		strip := ui.Rect{X: title.X - 24, Y: 0, W: 340, H: 3}
		base := img.RGBAAt(int((strip.X+2)*2), int(1*2)) // 条带内背景色
		_, n := scanPixels(img, strip, 2, func(r, g, b uint8) bool {
			return colorDist(r, g, b, base.R, base.G, base.B) > 25
		})
		if n >= 50 {
			t.Fatalf("dark=%v 第四列顶部 3 DIP 条带内出现 %d 个异于背景的像素，疑似仍有顶部横线: strip=%+v base=#%02x%02x%02x", dark, n, strip, base.R, base.G, base.B)
		}
	}
}

// 2026-12-04 像素回归：深色模式下时间放在气泡外部（2026-12-04 时间/勾外置修订），
// 落在消息区深色背景 #18181b 上，文字要足够亮。TextMuted(#a1a1aa) 与背景距离约 417。
// 断言时间文字框内与背景色距离最大的像素 > 300。
func TestDarkOutgoingTimeLegible(t *testing.T) {
	st := State{Screen: ScreenMain, Theme: ThemeDark, Connection: ConnectionOnline,
		Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
		Messages: []MessageRow{{ID: 1, ChatID: 1, Text: "我的消息", TimeLabel: "13:01", Outgoing: true, Status: MessageSent}}}
	app := New(st, Callbacks{})
	tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: true})
	tester.SetScale(2)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	img := tester.Image()
	tm, ok := tester.Find("13:01")
	if !ok {
		t.Fatalf("找不到时间文本: %v", tester.Texts())
	}
	maxD := 0
	x0, y0 := int(tm.X*2), int(tm.Y*2)
	x1, y1 := int((tm.X+tm.W)*2), int((tm.Y+tm.H)*2)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if d := colorDist(c.R, c.G, c.B, 24, 24, 27); d > maxD { // 深色消息区背景 #18181b
				maxD = d
			}
		}
	}
	if maxD <= 300 {
		t.Fatalf("深色下气泡外时间文字与背景最大距离仅 %d（应>300），时间颜色太暗: timeRect=%+v", maxD, tm)
	}
}

// 2026-12-04 几何回归：时间放在气泡外部且下对齐——对方消息时间在气泡右侧，
// 我的消息时间在气泡左侧；两者底边与气泡底边对齐（±2.5 DIP 内）。
func TestTimeOutsideBubbleBottomAligned(t *testing.T) {
	for _, dark := range []bool{false, true} {
		st := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic", Initial: "S"}}, SelectedChatID: 1,
			Messages: []MessageRow{
				{ID: 1, ChatID: 1, Text: "对方消息", TimeLabel: "13:00", Status: MessageRead},
				{ID: 2, ChatID: 1, Text: "我的消息", TimeLabel: "13:01", Outgoing: true, Status: MessageSent},
			}}
		app := New(st, Callbacks{})
		tester := ui.NewTesterWith(app.view, 900, 700, ui.TesterOptions{Dark: dark})
		tester.SetScale(2)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		tester.Frame()

		inText, ok1 := tester.Find("对方消息")
		outText, ok2 := tester.Find("我的消息")
		inTime, ok3 := tester.Find("13:00")
		outTime, ok4 := tester.Find("13:01")
		if !ok1 || !ok2 || !ok3 || !ok4 {
			t.Fatalf("dark=%v 找不到消息/时间文本: %v", dark, tester.Texts())
		}
		// 气泡 rect = 文字 rect 外扩 padding(9, padR, 9, 14)；incoming padR=14, outgoing padR=34
		inBubble := ui.Rect{X: inText.X - 14, Y: inText.Y - 9, W: inText.W + 28, H: inText.H + 18}
		outBubble := ui.Rect{X: outText.X - 14, Y: outText.Y - 9, W: outText.W + 48, H: outText.H + 18}

		// 对方消息：时间在气泡右侧外部、下对齐
		if inTime.X < inBubble.X+inBubble.W-1 {
			t.Fatalf("dark=%v 对方消息时间应在气泡右侧外部: time=%+v bubble=%+v", dark, inTime, inBubble)
		}
		if d := (inTime.Y + inTime.H) - (inBubble.Y + inBubble.H); d < -2.5 || d > 2.5 {
			t.Fatalf("dark=%v 对方消息时间应与气泡底对齐，偏差 %.2f DIP: time=%+v bubble=%+v", dark, d, inTime, inBubble)
		}
		// 我的消息：时间在气泡左侧外部、下对齐
		if outTime.X+outTime.W > outBubble.X+1 {
			t.Fatalf("dark=%v 自己消息时间应在气泡左侧外部: time=%+v bubble=%+v", dark, outTime, outBubble)
		}
		if d := (outTime.Y + outTime.H) - (outBubble.Y + outBubble.H); d < -2.5 || d > 2.5 {
			t.Fatalf("dark=%v 自己消息时间应与气泡底对齐，偏差 %.2f DIP: time=%+v bubble=%+v", dark, d, outTime, outBubble)
		}
	}
}

// 点击联系人只更新详情，不自动打开会话；「发消息」才进入会话。
func TestContactSelectionDoesNotOpenChat(t *testing.T) {
	var selectedContact, selectedChat int64
	navigated := Screen("")
	state := State{Screen: ScreenContacts, Theme: ThemeLight,
		Contacts: []ContactRow{{ID: 7, Title: "Synthetic Contact", Initial: "S"}}}
	app := New(state, Callbacks{
		OnSelectContactFn: func(id int64) { selectedContact = id },
		OnSelectChatFn:    func(id int64) { selectedChat = id },
		OnNavigateFn:      func(screen Screen) { navigated = screen },
	})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()
	if err := tester.Click("Synthetic Contact"); err != nil {
		t.Fatalf("点击联系人失败: %v", err)
	}
	if selectedContact != 7 {
		t.Fatalf("应只选中联系人 7，实际 %d", selectedContact)
	}
	if selectedChat != 0 || navigated != "" {
		t.Fatalf("点击联系人不应打开会话：chat=%d screen=%q", selectedChat, navigated)
	}
}

func TestContactMessageButtonStartsChat(t *testing.T) {
	var selectedChat int64
	navigated := Screen("")
	state := State{Screen: ScreenContacts, Theme: ThemeLight, SelectedContactID: 7,
		Contacts: []ContactRow{{ID: 7, Title: "Synthetic Contact", Initial: "S"}}}
	app := New(state, Callbacks{
		OnSelectChatFn: func(id int64) { selectedChat = id },
		OnNavigateFn:   func(screen Screen) { navigated = screen },
	})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("发消息") {
		t.Fatalf("联系人详情缺少发消息按钮，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("发消息"); err != nil {
		t.Fatalf("点击发消息失败: %v", err)
	}
	if selectedChat != 7 || navigated != ScreenMain {
		t.Fatalf("发消息应选中会话并回到主界面：chat=%d screen=%q", selectedChat, navigated)
	}
}

// 设置第二列是菜单，点击只切换设置项（AC-32）。
func TestSettingsMenuSwitchesSectionOnly(t *testing.T) {
	var got SettingsSection
	app := New(State{Screen: ScreenSettings, Theme: ThemeLight}, Callbacks{
		OnSettingsSectionFn: func(section SettingsSection) { got = section },
	})
	tester := ui.NewTester(app.view, 1100, 720)
	tester.Frame()
	if err := tester.Click("外观"); err != nil {
		t.Fatalf("点击设置菜单失败: %v", err)
	}
	if got != SettingsAppearance {
		t.Fatalf("设置项 = %q, 期望 %q", got, SettingsAppearance)
	}

	proxy := New(State{Screen: ScreenSettings, Theme: ThemeLight,
		SettingsSection: SettingsProxy}, Callbacks{})
	proxyTester := ui.NewTester(proxy.view, 1100, 720)
	proxyTester.Frame()
	if !proxyTester.HasText("还没有代理配置") {
		t.Fatalf("网络代理设置项应显示代理内容，实际文本: %v", proxyTester.Texts())
	}
	if proxyTester.HasText("退出登录") {
		t.Fatal("网络代理设置项不应混入账号内容")
	}
}

// 第四列详情层默认隐藏（AC-37/AC-38）。
func TestChatInfoPanelHiddenByDefault(t *testing.T) {
	base := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Synthetic Chat", Initial: "S"}},
		SelectedChatID: 1}
	for _, w := range []float32{600, 1000, 1280} {
		closed := New(base, Callbacks{})
		tester := ui.NewTester(closed.view, int(w), 720)
		tester.Frame()
		if tester.HasText("会话信息") {
			t.Fatalf("宽度 %v 下详情层默认不应显示", w)
		}
	}
}

// 宽屏（W ≥ 1112）打开详情为四列并排：第四列固定 340 贴右，第三列仍在（AC-37）。
func TestChatInfoPanelWideFourColumns(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Synthetic Chat", Initial: "S"}},
		SelectedChatID: 1, ChatInfoPanel: true}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1280, 720)
	tester.Frame()
	info, ok := tester.Find("会话信息")
	if !ok {
		t.Fatalf("详情层缺少标题，实际文本: %v", tester.Texts())
	}
	if info.X < 1280-components.DetailW-1 {
		t.Fatalf("宽屏第四列应贴右固定 340：x=%v", info.X)
	}
	if !tester.HasText("关闭") {
		t.Fatal("宽屏第四列应保留「关闭」按钮（AC-39）")
	}
}

// 中宽（772 ≤ W < 1112）打开详情时第四列覆盖第三列，第二列仍在（AC-38）。
func TestChatInfoPanelMidWidthStacksOverContent(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Synthetic Chat", Initial: "S"}},
		SelectedChatID: 1, ChatInfoPanel: true}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 1000, 720)
	tester.Frame()
	info, ok := tester.Find("会话信息")
	if !ok {
		t.Fatalf("详情层缺少标题，实际文本: %v", tester.Texts())
	}
	if info.X < components.NavW+components.ListW-1 {
		t.Fatalf("中宽第四列应从第二列右侧开始覆盖：x=%v", info.X)
	}
	if _, ok := tester.Find("搜索会话"); !ok {
		t.Fatal("中宽第二列应仍然可见")
	}
}

// 窄屏（W < 772）打开详情时第四列覆盖第二、第三列，只留导航（AC-38）。
func TestChatInfoPanelNarrowCoversAll(t *testing.T) {
	state := State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
		Chats:          []ChatRow{{ID: 1, Title: "Synthetic Chat", Initial: "S"}},
		SelectedChatID: 1, ChatInfoPanel: true}
	app := New(state, Callbacks{})
	tester := ui.NewTester(app.view, 600, 720)
	tester.Frame()
	info, ok := tester.Find("会话信息")
	if !ok {
		t.Fatalf("详情层缺少标题，实际文本: %v", tester.Texts())
	}
	if info.X < components.NavW-1 {
		t.Fatalf("窄屏第四列应只留导航列：x=%v", info.X)
	}
	if tester.HasText("搜索会话") {
		t.Fatal("窄屏打开详情后第二列应被覆盖")
	}
}

// 布局阈值与 8 DIP 迟滞（AC-38）。
func TestLayoutModeThresholdsAndHysteresis(t *testing.T) {
	app := New(State{Screen: ScreenMain}, Callbacks{})
	cases := []struct {
		w     float32
		panel bool
		want  components.LayoutMode
	}{
		{600, false, components.ModeNarrow},
		{771, false, components.ModeNarrow},
		{772, false, components.ModeThree},
		{1111, false, components.ModeThree},
		{1112, true, components.ModeFour},
		{1000, true, components.ModeListDetail},
		{600, true, components.ModeDetail},
	}
	for _, tc := range cases {
		app.state.ChatInfoPanel = tc.panel
		app.d.mode = components.RawMode(tc.w, tc.panel)
		if got := app.currentMode(tc.w); got != tc.want {
			t.Fatalf("w=%v panel=%v 期望模式 %v，实际 %v", tc.w, tc.panel, tc.want, got)
		}
	}
	// 迟滞：从 modeThree 收窄到 772+4 仍保持三列，到 772-8 才切回窄屏。
	app.state.ChatInfoPanel = false
	app.d.mode = components.ModeThree
	if got := app.currentMode(components.WideThree + 4); got != components.ModeThree {
		t.Fatalf("迟滞内不应切换：got=%v", got)
	}
	if got := app.currentMode(components.WideThree - components.HystDIP); got != components.ModeNarrow {
		t.Fatalf("越过迟滞下界应切换：got=%v", got)
	}
}

// 未读徽标宽度随数量文字自适应，长数量不贴边（AC-29）。
func TestUnreadBadgeWidthFollowsCount(t *testing.T) {
	render := func(count int, text string) (ui.Rect, ui.Rect) {
		app := New(State{Screen: ScreenMain, Theme: ThemeLight, Connection: ConnectionOnline,
			Chats: []ChatRow{{ID: 1, Title: "Synthetic Badge", Initial: "S",
				UnreadCount: count, TimeLabel: "23:59"}}}, Callbacks{})
		tester := ui.NewTester(app.view, 1100, 720)
		tester.Frame()
		badge, ok := tester.Find("未读数量")
		if !ok {
			t.Fatalf("未找到未读徽标，实际文本: %v", tester.Texts())
		}
		label, ok := tester.Find(text)
		if !ok {
			t.Fatalf("未找到未读数量 %q，实际文本: %v", text, tester.Texts())
		}
		return badge, label
	}

	short, shortText := render(7, "7")
	long, longText := render(123456789, "123M")
	if long.W <= short.W {
		t.Fatalf("长数量徽标应更宽：short=%v long=%v", short.W, long.W)
	}
	if shortText.W > short.W || longText.W > long.W {
		t.Fatalf("数量文字超出徽标：shortText=%v short=%v longText=%v long=%v",
			shortText, short, longText, long)
	}
	if longText.W > long.W {
		t.Fatalf("数量文字超出徽标：text=%v badge=%v", longText, long)
	}
	if longText.X < long.X || longText.X+longText.W > long.X+long.W+0.5 {
		t.Fatalf("数量文字应位于徽标内：text=%v badge=%v", longText, long)
	}
}

func TestMaskPhone(t *testing.T) {
	got := maskPhone("+86 138 0000 1234")
	if got != "*********1234" {
		t.Fatalf("maskPhone = %q", got)
	}
}

// 首屏与登录页的 Proxy 按钮都应打开独立代理面板。
func TestProxyEntryButtons(t *testing.T) {
	cases := []struct {
		name string
		st   State
	}{
		{name: "credentials", st: State{Screen: ScreenCredentials, Theme: ThemeLight}},
		{name: "login", st: State{Screen: ScreenLogin, LoginStep: LoginPhone, Theme: ThemeLight}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opened := false
			a := New(tc.st, Callbacks{OnProxyOpenFn: func() { opened = true }})
			tester := ui.NewTester(a.view, 1100, 720)
			tester.Frame()
			if err := tester.Click("代理"); err != nil {
				t.Fatalf("点击代理入口失败: %v", err)
			}
			if !opened {
				t.Fatal("点击 Proxy 未触发 OnProxyOpen")
			}
		})
	}
}

// 代理面板空列表时显示占位提示，且不应出现任何代理条目（015 AC-45）。
func TestProxyPanelEmptyList(t *testing.T) {
	a := New(State{ProxyPanel: true, ProxyEnabled: true}, Callbacks{})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("还没有代理配置") {
		t.Fatalf("空列表缺少占位提示，实际文本: %v", tester.Texts())
	}
	if !tester.HasText("启用代理") || !tester.HasText("添加代理") {
		t.Fatalf("列表视图缺少总开关或添加按钮，实际文本: %v", tester.Texts())
	}
}

// 015 AC-46：点行身只触发选中（真单选），点右侧编辑按钮才进入编辑，两者互不混淆。
func TestProxyPanelRowSelectsOnlyEditButtonEdits(t *testing.T) {
	var calls []string
	a := New(State{ProxyPanel: true, ProxyEnabled: true,
		Proxies: []ProxyRow{{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}}}, Callbacks{
		OnProxySelectedFn: func(id string) { calls = append(calls, "select:"+id) },
		OnEditProxyFn:     func(id string) { calls = append(calls, "edit:"+id) },
	})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("127.0.0.1:10808") || !tester.HasText("SOCKS5") {
		t.Fatalf("列表缺少代理条目或类型徽标，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("代理 127.0.0.1:10808"); err != nil {
		t.Fatalf("点击代理行失败: %v", err)
	}
	if strings.Join(calls, ",") != "select:p1" {
		t.Fatalf("点行身的回调 = %v, 期望只选中 [select:p1]", calls)
	}
	if err := tester.Click("编辑代理 127.0.0.1:10808"); err != nil {
		t.Fatalf("点击编辑按钮失败: %v", err)
	}
	want := []string{"select:p1", "edit:p1"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("点击编辑按钮后的回调 = %v, 期望 %v", calls, want)
	}
}

// 015 AC-47/AC-48/8.4/8.12：编辑视图有返回箭头、删除二次确认、保存与测试连接；
// 无「取消」按钮（标题行返回箭头 + Esc 是退出入口，2026-12-04 用户要求去掉冗余取消）。
func TestProxyEditFormButtons(t *testing.T) {
	deleted, cancelled, saved := "", false, false
	a := New(State{ProxyPanel: true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}}, Callbacks{
		OnDeleteProxyFn:     func(id string) { deleted = id },
		OnProxyCancelEditFn: func() { cancelled = true },
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) {
			saved = true
		},
	})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	for _, label := range []string{"测试连接", "删除", "保存"} {
		if !tester.HasText(label) {
			t.Fatalf("编辑表单缺少按钮 %q，实际文本: %v", label, tester.Texts())
		}
	}
	if tester.HasText("取消") {
		t.Fatalf("编辑视图不应再有「取消」按钮，实际文本: %v", tester.Texts())
	}
	// 删除按钮在底部按钮行最左、保存的左侧同一行（2026-12-04 用户要求）。
	delRect, okDel := tester.Find("删除代理")
	saveRect, okSave := tester.Find("保存")
	if !okDel || !okSave {
		t.Fatalf("缺少删除/保存按钮标签，实际文本: %v", tester.Texts())
	}
	delCY, saveCY := delRect.Y+delRect.H/2, saveRect.Y+saveRect.H/2
	if delRect.X >= saveRect.X || delCY-saveCY > 2 || saveCY-delCY > 2 {
		t.Fatalf("删除按钮应在保存左边同一行: del=(%v,%v) save=(%v,%v)",
			delRect.X, delCY, saveRect.X, saveCY)
	}
	// 删除为二次点击确认：第一次只变文案，第二次才真删。
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("点击删除失败: %v", err)
	}
	if deleted != "" {
		t.Fatalf("第一次点击删除就触发了回调: %q", deleted)
	}
	if !tester.HasText("确认删除？") {
		t.Fatalf("第一次点击后应显示「确认删除？」，实际文本: %v", tester.Texts())
	}
	if err := tester.Click("确认删除？"); err != nil {
		t.Fatalf("点击确认删除失败: %v", err)
	}
	if deleted != "p1" {
		t.Fatalf("删除回调 id = %q, 期望 p1", deleted)
	}
	// 标题行返回箭头触发 OnProxyCancelEdit（无取消按钮时的唯一退出入口之一，另一个是 Esc）。
	if err := tester.Click("返回代理列表"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	if !cancelled {
		t.Fatal("点击返回未触发 OnProxyCancelEdit")
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	if !saved {
		t.Fatal("点击保存未触发 OnSaveProxy")
	}
}

// 015 AC-45/8.5：类型徽标是包裹文本的小胶囊，宽度远小于代理行。
func TestProxyRowTypeBadgeIsPill(t *testing.T) {
	a := New(State{ProxyPanel: true, ProxyEnabled: true,
		Proxies: []ProxyRow{{ID: "p1", Type: "http", Addr: "10.0.0.8", Port: "7890"}}}, Callbacks{})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	badge, ok1 := tester.Find("类型徽标 HTTP")
	row, ok2 := tester.Find("代理 10.0.0.8:7890")
	if !ok1 || !ok2 {
		t.Fatalf("缺少徽标或代理行标签，实际文本: %v", tester.Texts())
	}
	if badge.W >= row.W/3 {
		t.Fatalf("类型徽标应为小胶囊: badge.W=%v, row.W=%v", badge.W, row.W)
	}
}

// 015 AC-49：地址与端口同一行（端口更窄），用户名、密码各占一行且等宽。
func TestProxyEditFormLayout(t *testing.T) {
	a := New(State{ProxyPanel: true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"}}, Callbacks{})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	addr, ok1 := tester.Find("代理地址")
	port, ok2 := tester.Find("代理端口")
	user, ok3 := tester.Find("代理用户名")
	pass, ok4 := tester.Find("代理密码")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("表单缺少输入框标签，实际文本: %v", tester.Texts())
	}
	if addr.Y != port.Y {
		t.Fatalf("地址与端口应在同一行: addr.Y=%v port.Y=%v", addr.Y, port.Y)
	}
	if addr.W <= port.W {
		t.Fatalf("地址框应比端口框宽: addr.W=%v port.W=%v", addr.W, port.W)
	}
	if user.Y == pass.Y {
		t.Fatal("用户名与密码应分两行")
	}
	if user.W != pass.W {
		t.Fatalf("用户名与密码输入框应等宽: user.W=%v pass.W=%v", user.W, pass.W)
	}
}

// 015 AC-48：地址为空或端口非法时显示行内错误且禁用保存。
func TestProxyEditFormValidationDisablesSave(t *testing.T) {
	saved := false
	a := New(State{ProxyPanel: true,
		ProxyEditing: &ProxyEdit{IsNew: true}}, Callbacks{
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) { saved = true },
	})
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if !tester.HasText("请输入代理地址") || !tester.HasText("端口应为 1–65535 的数字") {
		t.Fatalf("缺少行内校验错误，实际文本: %v", tester.Texts())
	}
	_ = tester.Click("保存") // 禁用状态下点不到也没关系，关键是回调不触发
	if saved {
		t.Fatal("校验未通过时不应触发 OnSaveProxy")
	}
	if !tester.HasText("测试连接") {
		t.Fatalf("编辑表单应有测试连接按钮，实际文本: %v", tester.Texts())
	}
}

// 015 AC-52：点「测试连接」用表单草稿回调 OnTestProxy；结果经 State.ProxyTest 行内渲染。
func TestProxyTestConnectionFlow(t *testing.T) {
	var gotType, gotAddr, gotPort, gotUser, gotPass string
	called := false
	a := New(State{ProxyPanel: true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "http", Addr: "127.0.0.1", Port: "8080", User: "demo"}}, Callbacks{
		OnTestProxyFn: func(proxyType, addr, port, user, pass string) {
			called = true
			gotType, gotAddr, gotPort, gotUser, gotPass = proxyType, addr, port, user, pass
		},
	})
	a.d.proxyPass = "s3cret"
	tester := ui.NewTester(a.view, 1100, 720)
	tester.Frame()
	if err := tester.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接失败: %v", err)
	}
	if !called || gotType != "http" || gotAddr != "127.0.0.1" || gotPort != "8080" ||
		gotUser != "demo" || gotPass != "s3cret" {
		t.Fatalf("OnTestProxy 参数不符: called=%v type=%q addr=%q port=%q user=%q pass=%q",
			called, gotType, gotAddr, gotPort, gotUser, gotPass)
	}
	if strings.Contains(fmt.Sprint(a.State()), "s3cret") {
		t.Fatal("代理密码泄漏到 view.State")
	}

	// 结果渲染：testing / ok / fail 三种状态。
	for _, tc := range []struct {
		name string
		res  *ProxyTestResult
		want string
	}{
		{"testing", &ProxyTestResult{Status: ProxyTestRunning}, "测试中…"},
		{"ok", &ProxyTestResult{Status: ProxyTestOK, LatencyMs: 120}, "连接成功，延迟 120 ms"},
		{"fail", &ProxyTestResult{Status: ProxyTestFail, Reason: "timeout"}, "连接失败：超时"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := New(State{ProxyPanel: true,
				ProxyEditing: &ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"},
				ProxyTest:    tc.res}, Callbacks{})
			tt := ui.NewTester(b.view, 1100, 720)
			tt.Frame()
			if !tt.HasText(tc.want) {
				t.Fatalf("缺少结果文案 %q，实际文本: %v", tc.want, tt.Texts())
			}
		})
	}
}

// 代理密码只在草稿里，绝不进入 State。
func TestProxyPasswordStaysInDraft(t *testing.T) {
	a := New(State{
		ProxyPanel:   true,
		ProxyEditing: &ProxyEdit{ID: "p1", Type: "http", Addr: "127.0.0.1", Port: "8080"},
	}, Callbacks{})
	a.d.proxyPass = "s3cret"
	if strings.Contains(fmt.Sprint(a.State()), "s3cret") {
		t.Fatal("代理密码泄漏到 view.State")
	}
}

func TestSaveProxyCallback(t *testing.T) {
	var gotID, gotType, gotAddr, gotPort, gotUser, gotPass string
	called := false
	a := New(State{Screen: ScreenSettings}, Callbacks{
		OnSaveProxyFn: func(id, proxyType, addr, port, user, pass string) {
			called = true
			gotID, gotType, gotAddr, gotPort, gotUser, gotPass = id, proxyType, addr, port, user, pass
		},
	})
	a.d.proxyType = "http"
	a.d.proxyAddr = "127.0.0.1"
	a.d.proxyPort = "8080"
	a.d.proxyUser = "demo"
	a.d.proxyPass = "s3cret"
	a.handler.OnSaveProxy("p1", "http", a.d.proxyAddr, a.d.proxyPort, a.d.proxyUser, a.d.proxyPass)
	if !called || gotID != "p1" || gotType != "http" || gotAddr != "127.0.0.1" ||
		gotPort != "8080" || gotUser != "demo" || gotPass != "s3cret" {
		t.Fatalf("回调参数不符: called=%v id=%q type=%q addr=%q port=%q user=%q pass=%q",
			called, gotID, gotType, gotAddr, gotPort, gotUser, gotPass)
	}
	if strings.Contains(fmt.Sprint(a.State()), "s3cret") {
		t.Fatal("代理字段不应因草稿保存而写入 State")
	}
}
