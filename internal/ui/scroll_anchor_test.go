package ui

// scroll_anchor_test.go 验证两条与滚动紧密相关的规则（用户实测后提出）：
//  1. 加载更早 / 更晚消息时不自己滚动：列表用 Key（消息 ID）锚定，用户当前
//     看到的那条消息保持在原来的屏幕位置，新内容插在视口外；
//  2. 视口之外较远的消息从内存释放（窗口化），滚回边界时再按需加载。
//
// 数据全部为合成消息，不接触真实会话；日志只记录 ID / 条数等元数据。

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/gotd/td/tg"

	domapp "github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/testutil"
	"github.com/idealisan/white-sail/internal/view"
)

const (
	scrollTotal = 160 // 合成消息总数（足够多页）
	scrollPage  = 20  // 首屏返回的条数（与 app 层 pageSize 一致）
	scrollChat  = int64(3003)
)

// scrollMessage 生成第 id 条合成消息（ID 越大越新，Date 随 ID 递增）。
func scrollMessage(id int) *tg.Message {
	return testutil.Msg(id, scrollChat, fmt.Sprintf("合成消息 %03d", id), 1700000000+int64(id))
}

// openScrollChat 用合成数据打开会话：服务端最新一页与缓存历史完全是同一批
// 可控数据，不读取任何真实会话。
func openScrollChat(t *testing.T) (*domapp.App, *App, *ui.Tester) {
	t.Helper()
	ca := testutil.NewCache()
	// 缓存里预置 1..scrollTotal-1 的连续历史，模拟本地已有全部历史：
	// 向上翻页时 LoadBefore 能一路连续取回，窗口可以稳定做长。
	older := make([]*tg.Message, 0, scrollTotal-1)
	for id := 1; id < scrollTotal; id++ {
		older = append(older, scrollMessage(id))
	}
	if err := ca.SaveMessages(t.Context(), older...); err != nil {
		t.Fatal(err)
	}
	firstPage := make([]*tg.Message, 0, scrollPage)
	for id := scrollTotal; id > scrollTotal-scrollPage; id-- {
		firstPage = append(firstPage, scrollMessage(id))
	}
	st := &testutil.Store{
		SettingsValue: mockSettings(),
		ChatRecords: []store.ChatRecord{{
			ID: scrollChat, Type: "private", Title: "合成滚动会话", LastMessageID: scrollTotal,
		}},
	}
	cli := &testutil.Client{
		HistoryFn: func(int64, int) ([]*tg.Message, error) { return firstPage, nil },
	}
	domApp, uiApp := newMockApp(t, st, ca, cli)
	domApp.OnNavigate(view.ScreenMain)
	domApp.OnSelectChat(scrollChat)
	waitForMock(t, func() bool {
		return len(domApp.State().Messages) >= scrollPage
	})
	tester := ui.NewTesterWith(uiApp.view, 900, 620, ui.TesterOptions{})
	// 只跑首屏布局所需的几帧：跑太多会让界面的自动加载 / 窗口回收也介入，
	// 把窗口压到测试控制之外；这两个用例都自己驱动 app 构造窗口。
	for i := 0; i < 4; i++ {
		uiApp.state = domApp.State()
		tester.Frame()
	}
	return domApp, uiApp, tester
}

// TestLoadEarlierKeepsScrollAnchor 加载更早消息后画面不动：列表按消息 ID
// 锚定，原来看到的那条消息位置不变，新消息只插到视口上方。
func TestLoadEarlierKeepsScrollAnchor(t *testing.T) {
	domApp, uiApp, tester := openScrollChat(t)
	// 本用例只验证「加载更早时 Key 锚定让画面不动」：期间关掉界面的自动窗口
	// 回收（它会在每帧把窗口压回缓冲大小，干扰锚点位置断言），验证完恢复。
	uiApp.trimHistoryEnabled = false
	defer func() { uiApp.trimHistoryEnabled = true }()

	// 通过 app 层直接向上翻几页，把窗口做长（真实会话里内容远多于一屏）。
	// 不在翻页之间跑 UI 帧：自动窗口回收会把刚拼起来的窗口压回去，干扰锚定
	// 测试；这里只验证「加载更早时 Key 锚定让画面不动」这一条。
	for i := 0; i < 4; i++ {
		before := len(domApp.State().Messages)
		domApp.OnLoadEarlier(scrollChat)
		waitForMock(t, func() bool {
			return len(domApp.State().Messages) > before
		})
	}
	uiApp.state = domApp.State()
	tester.Frame()
	full := len(uiApp.state.Messages)
	if full < 60 {
		t.Fatalf("窗口太小，无法验证锚定：%d 条", full)
	}

	// 停在窗口中部，记下当时视口里某条可见消息的屏幕位置。
	uiApp.messageScroll.Y = float32(uiApp.messageScroll.MaxY) * 0.5
	for j := 0; j < 4; j++ {
		tester.Frame()
		uiApp.state = domApp.State()
	}
	first, _ := uiApp.messageList.Visible()
	if first < 0 || first >= len(uiApp.state.Messages) {
		t.Fatalf("视口首行无效：%d / %d", first, len(uiApp.state.Messages))
	}
	anchorID := uiApp.state.Messages[first+3].ID
	anchorText := fmt.Sprintf("合成消息 %03d", anchorID)
	before, ok := tester.Find(anchorText)
	if !ok {
		t.Fatalf("找不到锚点消息 %q：%v", anchorText, tester.Texts())
	}

	// 再加载一页更早消息：不主动滚动，靠 Key 锚定让画面停在原处。
	beforeCount := len(domApp.State().Messages)
	domApp.OnLoadEarlier(scrollChat)
	waitForMock(t, func() bool {
		return len(domApp.State().Messages) > beforeCount
	})
	for j := 0; j < 6; j++ {
		uiApp.state = domApp.State()
		tester.Frame()
	}

	after, ok := tester.Find(anchorText)
	if !ok {
		t.Fatalf("加载更早消息后锚点消息 %q 被滚出视口（应停在原处）", anchorText)
	}
	if d := after.Y - before.Y; d < -2 || d > 2 {
		t.Fatalf("加载更早消息后画面跳动了：%q 顶边 %.1f -> %.1f",
			anchorText, before.Y, after.Y)
	}
	// 新加载的消息 ID 更小，应出现在窗口更前面（时间升序）。
	if got := domApp.State().Messages[0].ID; got >= anchorID {
		t.Fatalf("新加载的更早消息没有插到窗口前面：首条 ID=%d，锚点 ID=%d", got, anchorID)
	}
}

// TestTrimHistoryKeepsWindow 视口之外较远的消息从内存释放（窗口化），只保留
// 视口附近的一段；回收后界面状态随之刷新（State.Messages 变短）。
//
// 这里直接驱动 app.TrimHistory 验证裁剪规则本身；UI 的 maybeTrimHistory 只是
// 把同一函数接到视口上，不再在测试里手动逐帧同步 state（会与自动回收错位）。
func TestTrimHistoryKeepsWindow(t *testing.T) {
	domApp, uiApp, tester := openScrollChat(t)

	// 把窗口做长到足够回收（> historyMinWindow + 上下保留区）：每次向上翻
	// 一页都会把窗口加长，直到超过最小窗口 + 视口上下保留区。
	for i := 0; i < 20 && len(domApp.State().Messages) < historyMinWindow+60; i++ {
		cur := len(domApp.State().Messages)
		domApp.OnLoadEarlier(scrollChat)
		waitForMock(t, func() bool {
			return len(domApp.State().Messages) > cur
		})
	}
	full := len(domApp.State().Messages)
	if full < historyMinWindow+10 {
		t.Fatalf("窗口太小，无法验证回收：%d 条", full)
	}
	oldest := domApp.State().Messages[0].ID

	// 视口放在窗口中部（8 行可见），上下各保留 bufferScreens 屏。
	first, last := full/2, full/2+8
	keep := bufferRows(last - first + 1)
	domApp.TrimHistory(scrollChat, first, last, keep, keep)
	waitForMock(t, func() bool {
		return len(domApp.State().Messages) < full
	})
	kept := len(domApp.State().Messages)
	if kept >= full {
		t.Fatalf("视口外较远的消息应被释放，仍有 %d 条（原 %d 条）", kept, full)
	}
	// 保留窗口 = 上方 keep + 视口 + 下方 keep 附近，至少不小于最小窗口，
	// 且明显小于原窗口。
	windowMax := keep + (last - first + 1) + keep + 2
	if kept < historyMinWindow || kept > windowMax {
		t.Fatalf("保留窗口应约为视口上下各若干行，实际 %d 条（期望 %d..%d）",
			kept, historyMinWindow, windowMax)
	}
	// 上方较远的消息确实被释放：窗口首条 ID 比原来更靠后。
	if got := domApp.State().Messages[0].ID; got <= oldest {
		t.Fatalf("上方较远的消息没有被释放：首条 ID=%d（原 %d）", got, oldest)
	}
	// 回收后 app 已把新窗口推给界面，state 同步后视口行号仍落在窗口内。
	uiApp.state = domApp.State()
	tester.Frame()
	f, l := uiApp.messageList.Visible()
	if l < f || l >= kept {
		t.Fatalf("视口范围 %d..%d 超出回收后的窗口 %d 条", f, l, kept)
	}
}
