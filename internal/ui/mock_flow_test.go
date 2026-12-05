package ui

// 从 telegram mock 出发的端到端 UI 测试：全部数据合成，不接触真实用户数据。
// 链路：testutil.Store / Cache / Client → domain app 投影 → view.State → mygo Tester 渲染。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/gotd/td/tg"

	domapp "github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/testutil"
	"github.com/idealisan/white-sail/internal/view"
)

// newMockNoSessionApp 创建不带 session 的 app（首屏停在登录页），并绑定 UI 渲染器。
func newMockNoSessionApp(t *testing.T, st *testutil.Store, ca *testutil.Cache, cli *testutil.Client) (*domapp.App, *App) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "TMP", "ui-mock", t.Name(), "no-session",
		time.Now().Format("20060102-150405.000000000"))
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := domapp.New(domapp.Deps{
		Store:   st,
		Cache:   ca,
		DataDir: dataDir, // 项目内空目录：无 telegram.session → 首屏为登录页
		NewClient: func(telegram.Options) (telegram.Client, error) {
			return cli, nil
		},
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	uiApp := New(d.State(), d)
	d.BindRenderer(uiApp)
	return d, uiApp
}

func TestMockDrivenMainScreen(t *testing.T) {
	now := time.Now()
	const chatID int64 = 1001

	// 会话来自 store；最后一条消息放在 cache（含一条纯媒体消息，验证摘要 [图片]）。
	st := &testutil.Store{
		SettingsValue: mockSettings(),
		ChatRecords: []store.ChatRecord{
			{ID: chatID, Type: "private", Title: "合成用户甲", LastMessageID: 2, UnreadCount: 3},
		},
	}
	ca := testutil.NewCache()
	if err := ca.SaveMessages(t.Context(),
		testutil.Msg(1, chatID, "评审改到下午三点", now.Add(-2*time.Minute).Unix()),
		mockPhoto(2, chatID, now.Add(-time.Minute).Unix()),
	); err != nil {
		t.Fatal(err)
	}

	cli := &testutil.Client{
		AvatarResult: syntheticMockPNG(t, 80, 120, 200),
		DialogsResult: []telegram.DialogEntry{
			testutil.PrivateDialog(
				testutil.Dialog(2, 1, 3),
				testutil.User(chatID, "合成用户", "甲", false),
				mockPhoto(2, chatID, now.Add(-time.Minute).Unix()),
			),
		},
		HistoryFn: func(int64, int) ([]*tg.Message, error) {
			return []*tg.Message{
				testutil.Msg(1, chatID, "评审改到下午三点", now.Add(-2*time.Minute).Unix()),
				mockPhoto(2, chatID, now.Add(-time.Minute).Unix()),
			}, nil
		},
	}

	domApp, uiApp := newMockApp(t, st, ca, cli)
	// session 已存在但 New 不会自动 RestoreSession：显式触发恢复登录态，
	// 才会走 Dialogs → 会话列表投影（与真实启动一致）。
	domApp.RestoreSession()
	waitForMock(t, func() bool {
		for _, c := range domApp.State().Chats {
			if c.ID == chatID && c.LastMessage != "" {
				return true
			}
		}
		return false
	})

	// 断言标题、摘要、未读数均来自 mock 经 app 投影后的 State。
	var row ChatRow
	for _, c := range domApp.State().Chats {
		if c.ID == chatID {
			row = c
			break
		}
	}
	// RestoreSession 会用 Client.Dialogs 的 User 重建会话（DisplayName 用空格拼接姓名），
	// 两种来源都是合成 mock，只要标题包含合成姓名即可。
	if !strings.Contains(row.Title, "合成用户") {
		t.Fatalf("会话标题 = %q, want 含 %q", row.Title, "合成用户")
	}
	if row.LastMessage != "[图片]" {
		t.Fatalf("会话摘要 = %q, want %q（domain.Summary 应识别纯媒体）", row.LastMessage, "[图片]")
	}
	if row.UnreadCount != 3 {
		t.Fatalf("未读数 = %d, want 3", row.UnreadCount)
	}
	// 头像由 client mock 的合成 PNG 下载后回填（不读真实媒体）。
	waitForMock(t, func() bool {
		for _, c := range domApp.State().Chats {
			if c.ID == chatID && c.AvatarPath != "" {
				return true
			}
		}
		return false
	})

	tester := ui.NewTesterWith(uiApp.view, 1100, 720, ui.TesterOptions{})
	tester.Frame()
	if !tester.HasText("合成用户") {
		t.Fatalf("界面缺少会话标题，实际文本: %v", tester.Texts())
	}
	if !tester.HasText("[图片]") {
		t.Fatalf("界面缺少媒体摘要 [图片]，实际文本: %v", tester.Texts())
	}
	if !tester.HasText("3") {
		t.Fatalf("界面缺少未读数 3，实际文本: %v", tester.Texts())
	}
	t.Logf("mock 主界面链路：标题/摘要/未读/头像 ✓")
}

func TestMockDrivenLoginHint(t *testing.T) {
	// Client.AuthFlow 默认给出 App 渠道；无 session，首屏就是登录页。
	st := &testutil.Store{SettingsValue: mockSettings()}
	domApp, uiApp := newMockNoSessionApp(t, st, testutil.NewCache(), &testutil.Client{})

	domApp.OnRequestCode("+8613800001234")
	waitForMock(t, func() bool { return domApp.State().LoginStep == view.LoginCode })

	state := domApp.State()
	if state.CodeDelivery != view.CodeDeliveryApp {
		t.Fatalf("验证码渠道 = %s, want %s", state.CodeDelivery, view.CodeDeliveryApp)
	}
	if state.CodeHint == "" {
		t.Fatal("codeHint 不应为空")
	}
	// 文案必须来自 app 的 codeHint 投影（含「已登录」字样），而非测试手填。
	if want := "已登录的 Telegram 客户端"; !strings.Contains(state.CodeHint, want) {
		t.Fatalf("CodeHint = %q, want 含 %q", state.CodeHint, want)
	}

	tester := ui.NewTesterWith(uiApp.view, 1000, 700, ui.TesterOptions{})
	tester.Frame()
	if !tester.HasText(state.CodeHint) {
		t.Fatalf("界面未渲染来自 codeHint 的文案 %q，实际文本: %v", state.CodeHint, tester.Texts())
	}
	t.Logf("mock 登录链路：Client.AuthFlow → app.codeHint → 界面 ✓")
}

func TestMockDrivenSendTextRoundTrip(t *testing.T) {
	const chatID int64 = 1001
	called := make(chan struct{}, 1)
	release := make(chan struct{})

	cli := &testutil.Client{
		SendTextFn: func(chatID int64, text string) (*tg.Message, error) {
			called <- struct{}{}
			<-release
			m := testutil.Msg(99, chatID, text, time.Now().Unix())
			m.Out = true
			return m, nil
		},
	}
	st := &testutil.Store{
		SettingsValue: mockSettings(),
		ChatRecords:   []store.ChatRecord{{ID: chatID, Type: "private", Title: "合成会话"}},
	}
	domApp, uiApp := newMockApp(t, st, testutil.NewCache(), cli)
	// 加载会话列表，让选中会话出现在左侧（与真实启动一致）。
	domApp.OnNavigate(view.ScreenMain)
	// 让 app 停在该会话，发送链路才会把乐观消息投影到消息区。
	domApp.OnSelectChat(chatID)
	waitForMock(t, func() bool { return !domApp.State().Busy })

	// 直接调用 UI 对应的事件处理器 domApp.OnSendText（等价于点击发送后的回抛）：
	// 先乐观显示 MessageSending。
	domApp.OnSendText(chatID, "合成的测试消息")
	if got := domApp.State().Messages; len(got) != 1 || got[0].Status != view.MessageSending {
		t.Fatalf("乐观消息未立即显示: %+v", got)
	}
	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("未调用 mock 的 SendText")
	}
	close(release)

	// SendTextFn 返回后状态应变为 MessageSent，乐观消息被真实消息替换。
	waitForMock(t, func() bool { return hasMockMessage(domApp.State().Messages, 99, view.MessageSent) })
	state := domApp.State()
	if hasMockMessage(state.Messages, -1, view.MessageSending) {
		t.Fatal("乐观消息未在成功后移除")
	}
	if state.Error != "" {
		t.Fatalf("发送不应报错: %s", state.Error)
	}

	// 用与 domApp 绑定的 uiApp 渲染，确认勾与正文来自 app 投影的 State 而非手填。
	tester := ui.NewTesterWith(uiApp.view, 900, 700, ui.TesterOptions{})
	tester.Frame()
	if !tester.HasText("合成的测试消息") {
		t.Fatalf("界面缺少已发送消息，实际文本: %v", tester.Texts())
	}
	t.Logf("mock 发送闭环：app → optimistic → SendText → Sent → 渲染 ✓")
}

// TestMockDrivenMediaKinds 八类媒体从 tg mock 经 domain 投影到 view，
// GUI 应按 Kind 分发到各自的媒体组件（用无障碍 label 断言，不碰真实数据）。
func TestMockDrivenMediaKinds(t *testing.T) {
	now := time.Now()
	const chatID int64 = 2002
	msgs := []*tg.Message{
		testutil.NewMsg(1, chatID, "周末爬山照片", now.Add(-9*time.Minute).Unix(), testutil.PhotoMsg(320, 240)),
		testutil.NewMsg(2, chatID, "", now.Add(-8*time.Minute).Unix(), testutil.Outgoing, testutil.GIFMsg(320, 180, 15)),
		testutil.NewMsg(3, chatID, "徒步视频", now.Add(-7*time.Minute).Unix(), testutil.VideoMsg(640, 360, 95)),
		testutil.NewMsg(4, chatID, "", now.Add(-6*time.Minute).Unix(), testutil.Outgoing, testutil.VideoNoteMsg(15)),
		testutil.NewMsg(5, chatID, "", now.Add(-5*time.Minute).Unix(), testutil.Outgoing, testutil.VoiceMsg(42)),
		testutil.NewMsg(6, chatID, "", now.Add(-4*time.Minute).Unix(), testutil.AudioMsg("合成歌曲", 204)),
		testutil.NewMsg(7, chatID, "季度报告", now.Add(-3*time.Minute).Unix(), testutil.Outgoing, testutil.FileMsg("合成报告.pdf", 2<<20)),
		testutil.NewMsg(8, chatID, "", now.Add(-2*time.Minute).Unix(), testutil.StickerMsg(200, 200)),
	}
	wantKinds := map[int64]view.MessageKind{
		1: view.KindPhoto, 2: view.KindGIF, 3: view.KindVideo, 4: view.KindVideoNote,
		5: view.KindVoice, 6: view.KindAudio, 7: view.KindFile, 8: view.KindSticker,
	}
	cli := &testutil.Client{
		HistoryFn: func(int64, int) ([]*tg.Message, error) { return msgs, nil },
	}
	st := &testutil.Store{
		SettingsValue: mockSettings(),
		ChatRecords:   []store.ChatRecord{{ID: chatID, Type: "private", Title: "合成媒体会话", LastMessageID: 8}},
	}
	domApp, uiApp := newMockApp(t, st, testutil.NewCache(), cli)
	// 加载会话列表并进入主界面，选中会话才会同时投影到列表与消息区。
	domApp.OnNavigate(view.ScreenMain)
	domApp.OnSelectChat(chatID)
	waitForMock(t, func() bool { return len(domApp.State().Messages) == len(msgs) })

	for _, row := range domApp.State().Messages {
		if want := wantKinds[row.ID]; row.Kind != want {
			t.Fatalf("消息 %d Kind = %q, want %q", row.ID, row.Kind, want)
		}
	}

	tester := ui.NewTesterWith(uiApp.view, 1000, 2000, ui.TesterOptions{})
	tester.SetScale(1)
	tester.Frame()
	labels := []string{
		"媒体卡片：图片", "媒体卡片：GIF", "媒体卡片：视频", "媒体卡片：视频消息",
		"媒体卡片：语音", "媒体卡片：音乐", "媒体卡片：文件", "媒体卡片：贴纸",
		"媒体波形", "音乐封面", "文件图标", "角标：GIF", "视频消息画面",
	}
	for _, label := range labels {
		if _, ok := tester.Find(label); !ok {
			t.Fatalf("界面缺少媒体控件 %q，实际文本: %v", label, tester.Texts())
		}
	}
	t.Logf("mock 八类媒体链路：tg → domain.Kind → view.Kind → GUI 组件 ✓")
}
