package ui

// TestRenderScreens 离线 GUI 截图回归：用 mygo 的软件渲染 Tester 把真实视图渲染成 PNG。
// 运行方式（docs/023）：WS_SHOT_OUT=TMP/uigen/gui go test ./internal/ui -run TestRenderScreens -count=1
// 未设置 WS_SHOT_OUT 时 skip，不影响 CI。输出 200% DPI 的 24 张 PNG（主窗口/会话信息/联系人/
// 设置/代理/登录/凭据/窄屏 + 多样文本、长文本与富媒体样例）。
//
// 所有会话、联系人、消息均为合成数据：先构造 testutil 的 domain.Message / ChatRecord
// 与合成 client，再经 domain app 投影得到 view.State，UI 只消费投影结果。
// 代理面板 / 登录 / 凭据等非 tg 投影的 UI 状态仍在本文件手工设置。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/testutil"
)

func TestRenderScreens(t *testing.T) {
	out := os.Getenv("WS_SHOT_OUT")
	if out == "" {
		t.Skip("WS_SHOT_OUT 未设置")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}

	base, states, ids := shotProjectedStates(t)
	// 多样化文本 / 长文本 / 富媒体三个样例会话的状态同样来自 app 投影。
	variety := base
	variety.SelectedChatID = ids.variety
	variety.Messages = states[ids.variety].Messages

	longText := base
	longText.SelectedChatID = ids.longText
	longText.Messages = states[ids.longText].Messages

	media := base
	media.SelectedChatID = ids.media
	media.Messages = states[ids.media].Messages

	// 以下均为非 tg 投影的 UI 状态，沿用手工设置。
	login := base
	login.Screen = ScreenLogin
	login.LoginStep = LoginCode
	login.Account = Account{}
	login.Connection = ConnectionConnecting
	login.CodeSentTo = "+86 **** **** 1234"
	login.CodeDelivery = CodeDeliveryApp
	login.CodeHint = "验证码已发送到你的其他 Telegram 客户端，请在已登录设备上查看。"
	login.CodeTimeout = 60

	credentials := base
	credentials.Screen = ScreenCredentials
	credentials.Account = Account{}
	credentials.Connection = ConnectionOffline
	credentials.APIID = "12345678"
	credentials.APIHash = "0123456789abcdef0123456789abcdef"

	proxyEdit := base
	proxyEdit.ProxyPanel = true
	proxyEdit.ProxyEditing = &ProxyEdit{
		ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", User: "demo",
	}

	proxyPanel := base
	proxyPanel.ProxyPanel = true

	proxyTest := base
	proxyTest.ProxyPanel = true
	proxyTest.ProxyEditing = &ProxyEdit{
		ID: "p2", Type: "http", Addr: "10.0.0.8", Port: "7890", User: "demo",
	}
	proxyTest.ProxyTest = &ProxyTestResult{Status: ProxyTestOK, LatencyMs: 236}

	proxyPanelNarrow := base
	proxyPanelNarrow.ProxyPanel = true

	chatInfo := base
	chatInfo.ChatInfoPanel = true

	settingsAccount := base
	settingsAccount.Screen = ScreenSettings
	settingsAccount.SettingsSection = SettingsAccount

	settingsProxy := base
	settingsProxy.Screen = ScreenSettings
	settingsProxy.SettingsSection = SettingsProxy

	cases := []struct {
		name  string
		st    State
		dark  bool
		stack bool // 窄屏下模拟第三列覆盖页已滑入
		w, h  int
	}{
		{name: "gui-01-main-light", st: base, w: 1280, h: 800},
		{name: "gui-02-main-dark", st: base, dark: true, w: 1280, h: 800},
		{name: "gui-03-chat-info", st: chatInfo, w: 1280, h: 800},
		{name: "gui-04-contacts", st: withShotScreen(base, ScreenContacts), w: 1280, h: 800},
		{name: "gui-05-settings-account", st: settingsAccount, w: 1280, h: 800},
		{name: "gui-06-settings-proxy", st: settingsProxy, w: 1280, h: 800},
		{name: "gui-07-proxy-panel", st: proxyPanel, w: 1000, h: 700},
		{name: "gui-08-proxy-edit", st: proxyEdit, w: 1000, h: 760},
		{name: "gui-17-proxy-test-result", st: proxyTest, w: 1000, h: 760},
		{name: "gui-18-proxy-panel-narrow", st: proxyPanelNarrow, w: 420, h: 700},
		{name: "gui-09-login-code", st: login, w: 1000, h: 700},
		{name: "gui-10-credentials", st: credentials, w: 1000, h: 700},
		{name: "gui-11-chat-info-wide", st: chatInfo, w: 1120, h: 760},
		{name: "gui-12-chat-info-mid", st: chatInfo, w: 1000, h: 720},
		{name: "gui-13-chat-info-narrow", st: chatInfo, w: 600, h: 720},
		{name: "gui-14-main-mid", st: base, w: 900, h: 700},
		{name: "gui-15-main-narrow-list", st: base, w: 620, h: 720},
		{name: "gui-16-main-narrow-stack", st: base, stack: true, w: 620, h: 720},
		// 文本样例：多样化的消息内容（全部为合成数据，经 app 投影）。
		{name: "gui-19-variety-light", st: variety, w: 1280, h: 800},
		{name: "gui-20-variety-dark", st: variety, dark: true, w: 1280, h: 800},
		{name: "gui-21-longtext-light", st: longText, w: 1280, h: 1200},
		{name: "gui-22-longtext-dark", st: longText, dark: true, w: 1280, h: 1200},
		// 富媒体样例：photo(带 caption) / audio / video / file / link / other 各一条（合成数据，018-B）。
		{name: "gui-23-media-light", st: media, w: 1280, h: 900},
		{name: "gui-24-media-dark", st: media, dark: true, w: 1280, h: 900},
	}

	for _, c := range cases {
		app := New(c.st, Callbacks{})
		if c.name == "gui-01-main-light" {
			// 预填一条草稿，展示发送键可用时的样子。
			app.d.message = "好的，我这就改"
		}
		if c.stack {
			app.d.stackContent = true
		}
		tester := ui.NewTesterWith(app.view, c.w, c.h, ui.TesterOptions{Dark: c.dark})
		// 200% DPI 渲染截图（2026-12-04 用户要求），图片像素为窗口 DIP 的 2 倍。
		tester.SetScale(2)
		tester.Frame()
		// 推进时间让 013 的滑入/宽度过渡动画播完，再渲染最终帧。
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		path := filepath.Join(out, c.name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("wrote %s (%d DIP, %dx%d px)", path, c.w, img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func withShotScreen(s State, screen Screen) State {
	s.Screen = screen
	return s
}

// shotChatSpec 是一条合成会话的原始素材（domain.Message + 列表元数据），
// 不是 view.ChatRow：真正的 ChatRow 由 domain app 投影得到。
type shotChatSpec struct {
	id     int64
	title  string
	group  bool
	muted  bool
	pinned bool
	unread int
	msgs   []*domain.Message
}

type shotChatIDs struct {
	first    int64
	variety  int64
	longText int64
	media    int64
}

// shotProjectedStates 构造全部合成素材，经 domain app 投影出每个会话的 State。
// 所有 domain.Message 均由 testutil 合成 helper 生成，client 只提供合成 PNG 头像与用户资料。
func shotProjectedStates(t *testing.T) (State, map[int64]State, shotChatIDs) {
	t.Helper()
	now := time.Now()
	specs := shotChatSpecs(now)
	ids := shotChatIDs{first: specs[0].id, variety: 2001, longText: 2002, media: 2003}

	msgsByID := make(map[int64][]*domain.Message, len(specs))
	records := make([]store.ChatRecord, 0, len(specs))
	users := map[int64]*domain.User{
		1: testutil.User(1, "合成", "本人", true),
	}
	members := []string{"林晓", "陈默", "赵雨桐", "周航", "Alex"}
	for i, name := range members {
		users[int64(10+i)] = testutil.User(int64(10+i), name, "", false)
	}
	for _, c := range specs {
		msgsByID[c.id] = c.msgs
		chatType := "private"
		if c.group {
			chatType = "group"
		} else {
			users[c.id] = testutil.User(c.id, c.title, "", false)
		}
		lastID := int64(0)
		if len(c.msgs) > 0 {
			lastID = int64(c.msgs[len(c.msgs)-1].ID)
		}
		records = append(records, store.ChatRecord{
			ID: c.id, Type: chatType, Title: c.title,
			LastMessageID: lastID, UnreadCount: c.unread,
			Pinned: c.pinned, Muted: c.muted,
		})
	}

	cli := &testutil.Client{
		AvatarResult:  shotAvatarPNG(t),
		UsersResult:   users,
		DialogsResult: shotDialogs(specs, msgsByID),
		HistoryFn: func(chatID int64, _ int) ([]*domain.Message, error) {
			return msgsByID[chatID], nil
		},
	}

	st := &testutil.Store{
		SettingsValue: domain.Settings{
			APIID: 1, APIHash: mockAPIHash, NotificationsEnabled: true,
		},
		ChatRecords: records,
	}
	domApp, _ := newMockApp(t, st, testutil.NewCache(), cli)
	// 走真实的恢复登录态链路：Client.Dialogs → store.ChatRecord → view.ChatRow。
	domApp.RestoreSession()
	waitForMock(t, func() bool { return len(domApp.State().Chats) == len(specs) })

	// 头像下载是异步的，截图不能依赖其完成时机。基线主窗口使用首字母占位头像：
	// 先抓首个状态，再显式等待后续状态所需头像全部到位，避免运行间抖动。
	domApp.OnSelectChat(ids.first)
	waitForMock(t, func() bool { return len(domApp.State().Messages) == len(specs[0].msgs) })
	firstState := domApp.State()
	for i := range firstState.Chats {
		firstState.Chats[i].AvatarPath = ""
	}
	for i := range firstState.Contacts {
		firstState.Contacts[i].AvatarPath = ""
	}
	for i := range firstState.Messages {
		firstState.Messages[i].AvatarPath = ""
	}
	waitForMock(t, func() bool {
		s := domApp.State()
		if len(s.Chats) != len(specs) {
			return false
		}
		for _, c := range s.Chats {
			if c.AvatarPath == "" {
				return false
			}
		}
		for _, c := range s.Contacts {
			if c.AvatarPath == "" {
				return false
			}
		}
		return true
	})

	states := make(map[int64]State, len(specs))
	for _, c := range specs {
		domApp.OnSelectChat(c.id)
		want := len(c.msgs)
		waitForMock(t, func() bool {
			s := domApp.State()
			if len(s.Messages) != want {
				return false
			}
			for _, m := range s.Messages {
				if m.SenderID > 0 && m.AvatarPath == "" {
					return false
				}
			}
			return true
		})
		states[c.id] = domApp.State()
	}
	states[ids.first] = firstState

	// 断言关键投影结果：合成会话标题、媒体种类、未读数都确实来自 mock → app。
	// 会话列表顺序由 app 投影决定，不能假设 specs[0] 排第一。
	first := states[ids.first]
	titleFound := false
	for _, ch := range first.Chats {
		if strings.Contains(ch.Title, specs[0].title) {
			titleFound = true
			break
		}
	}
	if len(first.Chats) == 0 || !titleFound {
		t.Fatalf("投影后会话标题缺失: %+v", first.Chats)
	}
	mediaMsgs := states[ids.media].Messages
	wantKinds := []string{"photo", "audio", "video", "file", "link", "other"}
	if len(mediaMsgs) != len(wantKinds) {
		t.Fatalf("富媒体消息数 = %d, want %d", len(mediaMsgs), len(wantKinds))
	}
	for i, k := range wantKinds {
		if got := string(mediaMsgs[i].Kind); got != k {
			t.Fatalf("富媒体消息 %d 种类 = %s, want %s", i, got, k)
		}
	}

	base := states[ids.first]
	// 非 tg 投影的展示字段沿用原截图设定。
	base.Account = Account{Phone: "+86 **** **** 1234", Username: "whitesail_demo", AvatarColor: 0x4A90D9}
	base.ProxyEnabled = true
	base.Proxies = []ProxyRow{
		{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", Selected: true},
		{ID: "p2", Type: "http", Addr: "10.0.0.8", Port: "7890"},
	}
	if len(base.Chats) > 0 {
		base.SelectedContactID = base.Chats[0].ID
	}
	base.Contacts = shotContactRows(base.Chats)
	return base, states, ids
}

// shotDialogs 把合成会话元数据投影成 domain.Dialog，交给 Client.Dialogs。
func shotDialogs(specs []shotChatSpec, msgsByID map[int64][]*domain.Message) []domain.Dialog {
	entries := make([]domain.Dialog, 0, len(specs))
	for _, c := range specs {
		var top int64
		var last *domain.Message
		if msgs := msgsByID[c.id]; len(msgs) > 0 {
			last = msgs[len(msgs)-1]
			top = int64(last.ID)
		}
		d := testutil.Dialog(int(top), 0, c.unread)
		d.Pinned = c.pinned
		if c.muted {
			d.MuteUntil = time.Now().Add(time.Hour).Unix()
		}
		if c.group {
			entries = append(entries, testutil.ChannelDialog(d, c.id, c.title, last))
		} else {
			entries = append(entries, testutil.PrivateDialog(d,
				testutil.User(c.id, c.title, "", false), last))
		}
	}
	return entries
}

// shotAvatarPNG 生成合成头像 PNG（纯色），不读取任何真实媒体。
func shotAvatarPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{74, 144, 217, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// shotContactRows 从 app 投影出的 ChatRow 生成联系人行，不再手填 view.ContactRow。
func shotContactRows(rows []ChatRow) []ContactRow {
	out := make([]ContactRow, 0, len(rows))
	for _, c := range rows {
		out = append(out, ContactRow{
			ID: c.ID, Title: c.Title, Initial: c.Initial,
			AvatarColor: c.AvatarColor, AvatarPath: c.AvatarPath, IsGroup: c.IsGroup,
		})
	}
	return out
}

func shotChatSpecs(now time.Time) []shotChatSpec {
	names := []string{
		"林晓", "陈默", "设计组", "产品周会", "Alex Chen", "赵雨桐", "白帆开发",
		"周航", "市场协作", "吴思远", "前端小组", "孙悦", "运维告警", "郑凯",
		"读书会", "何静", "海外客户群", "马可", "咖啡搭子", "测试反馈",
	}
	roundsList := []int{30, 12, 24, 8, 20, 1, 16, 5, 28, 2, 10, 6, 26, 4, 14, 9, 18, 7, 22, 11}

	specs := make([]shotChatSpec, 0, len(names)+3)
	for i, name := range names {
		group := i == 2 || i == 3 || i == 6 || i == 8 || i == 10 || i == 12 || i == 16
		id := int64(1000 + i)
		specs = append(specs, shotChatSpec{
			id: id, title: name, group: group,
			muted:  i == 5 || i == 12,
			pinned: i < 2,
			unread: []int{3, 0, 12, 128, 0, 0, 1, 0, 2400, 0}[i%10],
			msgs:   shotConversation(id, name, group, roundsList[i], i, now),
		})
	}
	specs = append(specs,
		shotChatSpec{id: 2001, title: "样例·多样文本", msgs: shotVarietyMessages(2001, now)},
		shotChatSpec{id: 2002, title: "样例·长文本", msgs: shotLongMessages(2002, now)},
		shotChatSpec{id: 2003, title: "样例·富媒体", msgs: shotMediaMessages(2003, now)},
	)
	return specs
}

// shotTime 把「第几天 + 时分」换算成合成 Unix 时间。
func shotTime(now time.Time, dayOffset, hour, min int) int64 {
	return time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, time.Local).
		AddDate(0, 0, dayOffset).Unix()
}

// shotVarietyMessages 生成多样化的短文本样例 domain.Message（全部合成数据）：
// 中英混杂、纯英文、emoji 混杂、超长 URL、无空格长串、多行换行、日韩文、RTL、代码片段。
func shotVarietyMessages(chatID int64, now time.Time) []*domain.Message {
	texts := []struct {
		out bool
		t   string
	}{
		{out: false, t: "中英混杂：这个 PR 的 review 我已经看完了，整体 LGTM 👍，不过有几个 nit：第 3 行的命名可以更语义化一点，error handling 那块建议 wrap 一下 context，方便后面排查。另外记得更新 README 里的 usage 示例。"},
		{out: true, t: "纯英文：Could you take a look at the failing CI job when you have a minute? The integration test on Linux seems flaky — it passed twice locally but timed out on the runner. Happy to pair on it."},
		{out: false, t: "emoji 混杂：今晚聚餐安排好了 🍜 地点在老地方，7 点半见～记得带伞 🌧️ 明天可能下雨。生日蛋糕已经订了 🎂🎉，大家记得带肚子来 😂👍🔥"},
		{out: true, t: "超长 URL：https://example.com/white-sail/docs/very/long/path/segment/that/should/not/break/the/bubble/layout/because/we/want/to/see/how/it/wraps/or/overflows/0123456789"},
		{out: false, t: "无空格长串：" + strings.Repeat("a", 200)},
		{out: true, t: "多行换行：第一行\n第二行\n\n空行分隔的第四行\n最后一行"},
		{out: false, t: "日韩文混合：日本語のテストです。한국어 테스트도 해봅니다。中文字符夹杂其中。"},
		{out: true, t: "RTL 阿拉伯文：مرحبا بالعالم، هذا اختبار للنص العربي من اليمين إلى اليسار."},
		{out: false, t: "代码片段：\nfunc main() {\n\tfmt.Println(\"hello, white sail\")\n}"},
		{out: true, t: "数字与符号：价格 ¥1,299.00，折扣 8.5 折，税率 13%，电话 +86 138-0000-0000，邮箱 demo@example.com，版本 v0.1.0，SHA256: 0123abcd…"},
	}
	msgs := make([]*domain.Message, 0, len(texts))
	for i, x := range texts {
		opts := []testutil.MsgOption{testutil.From(chatID)}
		if x.out {
			opts = []testutil.MsgOption{testutil.Outgoing}
		}
		msgs = append(msgs, testutil.NewMsg(9000+i, chatID, x.t, shotTime(now, 0, 10, i), opts...))
	}
	return msgs
}

// shotLongMessages 生成长文本样例 domain.Message（合成数据）：对方 300 字、自己 1000 字。
func shotLongMessages(chatID int64, now time.Time) []*domain.Message {
	a := testutil.NewMsg(9100, chatID, cnRepeat(300), shotTime(now, 0, 10, 10), testutil.From(chatID))
	b := testutil.NewMsg(9101, chatID, cnRepeat(1000), shotTime(now, 0, 10, 11), testutil.Outgoing)
	return []*domain.Message{a, b}
}

// shotMediaMessages 生成富媒体样例 domain.Message（全部合成数据，018-B / 019 §7）：
// photo（带 caption）、audio、video、file、link、other 各一条，incoming/outgoing 混合。
// 缩略图未下载，媒体元数据经 app 投影为 ThumbHint 占位文案。
func shotMediaMessages(chatID int64, now time.Time) []*domain.Message {
	photo := testutil.NewMsg(9200, chatID, "周末爬山拍的照片 🏔️ 海拔 2400 米", shotTime(now, 0, 10, 20),
		testutil.From(chatID),
		testutil.Media(domain.KindPhoto, &domain.MessageMedia{Width: 1280, Height: 960}))

	audio := testutil.NewMsg(9201, chatID, "", shotTime(now, 0, 10, 21),
		testutil.Outgoing,
		testutil.Media(domain.KindAudio, &domain.MessageMedia{
			FileName: "语音消息.ogg", MimeType: "audio/ogg", SizeBytes: 83412, DurationSec: 42,
		}))

	video := testutil.NewMsg(9202, chatID, "徒步路线视频", shotTime(now, 0, 10, 22),
		testutil.From(chatID),
		testutil.Media(domain.KindVideo, &domain.MessageMedia{
			FileName: "hike-clip.mp4", MimeType: "video/mp4", SizeBytes: 5767168,
			DurationSec: 95, Width: 640, Height: 360,
		}))

	file := testutil.NewMsg(9203, chatID, "", shotTime(now, 0, 10, 24),
		testutil.Outgoing,
		testutil.Media(domain.KindFile, &domain.MessageMedia{
			FileName:  "白帆需求文档-v3.docx",
			MimeType:  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			SizeBytes: 1258291,
		}))

	link := testutil.NewMsg(9204, chatID, "", shotTime(now, 0, 10, 25),
		testutil.From(chatID),
		testutil.Media(domain.KindLink, &domain.MessageMedia{
			URL:         "https://example.com/blog/white-sail-0.3-media",
			Title:       "White Sail 0.3 发布：富媒体消息上线",
			Description: "新版本支持图片、视频、音频、文件与链接预览，全部本地渲染，不上传任何服务器，欢迎体验并反馈问题。",
		}))

	// raw 是权威副本：Media=nil 会被编码成普通文本，需非 nil 空媒体才能
	// 编成 MessageMediaUnsupported，解码后保留 KindOther。
	other := testutil.NewMsg(9205, chatID, "", shotTime(now, 0, 10, 26),
		testutil.Outgoing, testutil.Media(domain.KindOther, &domain.MessageMedia{}))

	return []*domain.Message{photo, audio, video, file, link, other}
}

// cnRepeat 生成约 n 个汉字的合成长文（重复同一段落到目标字数）。
func cnRepeat(n int) string {
	unit := "白帆是一款 Telegram 第三方客户端，主打轻量、快速、省电。界面分为导航栏、会话列表、消息区和输入区四块，浅色与深色两套主题可以随时切换，所有数据都只保存在本机，不会上传任何服务器。"
	var sb strings.Builder
	for len([]rune(sb.String())) < n {
		sb.WriteString(unit)
	}
	s := []rune(sb.String())
	if len(s) > n {
		s = s[:n]
	}
	return string(s)
}

// shotConversation 生成一条合成会话的全部 domain.Message（按 Date 升序）。
// 日期用真实 Unix 时间：今天的 DateLabel 投影为时间串，历史投影为「昨天 / MM-DD」。
func shotConversation(chatID int64, title string, group bool, rounds, seed int, now time.Time) []*domain.Message {
	peerLines := []string{
		"在吗？想和你确认一下今天的安排。",
		"我看过你昨天发的版本了，整体没问题。",
		"第三页的间距是不是可以再收一点？",
		"这个改动会影响到其他页面吗？",
		"我这边排期比较紧，可能要周四才能给。",
		"截图我贴在下面了，你看下是不是这个位置。",
		"好的，那就按这个方案先推进。",
		"有个边界情况需要一起看下。",
		"刚才的会议里提到的点我补充一下。",
		"辛苦啦，今晚应该能收尾。",
	}
	meLines := []string{
		"在的，你说。",
		"好，我记下了，稍后一起改。",
		"可以，我把间距从 16 调到 12 试试。",
		"影响面我梳理一下，晚点同步。",
		"没问题，周四之前给你初版。",
		"看到了，是右下角那块，我调一下。",
		"收到，我这边同步给相关同学。",
		"嗯，这个我昨天也碰到了。",
		"好的，会议结论我整理进文档。",
		"一起加油，收尾了。",
	}
	msgs := make([]*domain.Message, 0, rounds*2)
	for r := 0; r < rounds; r++ {
		dayOffset := 0
		if r < rounds-6 {
			dayOffset = -1
		}
		if r < rounds-12 {
			dayOffset = -2
		}
		fromID := chatID
		if group {
			fromID = int64(10 + (r+seed)%5)
		}
		peer := testutil.NewMsg(r*2+1, chatID, peerLines[(r+seed)%len(peerLines)],
			shotTime(now, dayOffset, 9+r/6, (r*7)%60), testutil.From(fromID))
		msgs = append(msgs, peer)

		me := testutil.NewMsg(r*2+2, chatID, meLines[(r*3+seed)%len(meLines)],
			shotTime(now, dayOffset, 9+r/6, (r*7+3)%60), testutil.Outgoing)
		msgs = append(msgs, me)
	}
	return msgs
}
