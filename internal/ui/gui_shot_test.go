package ui

// TestRenderScreens 离线 GUI 截图回归：用 mygo 的软件渲染 Tester 把真实视图渲染成 PNG。
// 运行方式（docs/023）：WS_SHOT_OUT=TMP/uigen/gui go test ./internal/ui -run TestRenderScreens -count=1
// 未设置 WS_SHOT_OUT 时 skip，不影响 CI。输出 200% DPI 的 24 张 PNG（主窗口/会话信息/联系人/
// 设置/代理/登录/凭据/窄屏 + 多样文本、长文本与富媒体样例）。
// 所有会话、联系人、消息均为合成数据，绝不含真实用户数据。

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

func TestRenderScreens(t *testing.T) {
	out := os.Getenv("WS_SHOT_OUT")
	if out == "" {
		t.Skip("WS_SHOT_OUT 未设置")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}

	chats, contacts := shotFixtures()
	// 两个专门放多样化文本样例的会话（合成数据），排在列表末尾。
	varietyChat := shotChat{id: 2001, title: "样例·多样文本", initial: "样", color: 0x0d9488,
		lastMsg: "emoji 混杂 🎉", timeLbl: "10:01", messages: shotVarietyMessages()}
	longChat := shotChat{id: 2002, title: "样例·长文本", initial: "长", color: 0xdb2777,
		lastMsg: "1000 字长消息…", timeLbl: "10:02", messages: shotLongMessages()}
	mediaChat := shotChat{id: 2003, title: "样例·富媒体", initial: "媒", color: 0x7c3aed,
		lastMsg: "🔗 链接预览", timeLbl: "10:26", messages: shotMediaMessages()}
	chats = append(chats, varietyChat, longChat, mediaChat)
	base := State{
		Screen:            ScreenMain,
		Theme:             ThemeLight,
		Connection:        ConnectionOnline,
		Account:           Account{Phone: "+86 **** **** 1234", Username: "whitesail_demo", AvatarColor: 0x4A90D9},
		Chats:             shotChatRows(chats),
		Contacts:          shotContactRows(contacts),
		Messages:          chats[0].messages,
		SelectedChatID:    chats[0].id,
		SelectedContactID: contacts[0].id,
		HasMoreMessages:   true,
		Version:           "v0.2.0",
		ProxyEnabled:      true,
		Proxies: []ProxyRow{
			{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", Selected: true},
			{ID: "p2", Type: "http", Addr: "10.0.0.8", Port: "7890"},
		},
		NotificationsEnabled: true,
	}

	variety := base
	variety.SelectedChatID = varietyChat.id
	variety.Messages = varietyChat.messages

	longText := base
	longText.SelectedChatID = longChat.id
	longText.Messages = longChat.messages

	media := base
	media.SelectedChatID = mediaChat.id
	media.Messages = mediaChat.messages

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
		// 文本样例：多样化的消息内容（全部为合成数据）。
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

type shotChat struct {
	id       int64
	title    string
	initial  string
	color    uint32
	group    bool
	muted    bool
	pinned   bool
	unread   int
	lastMsg  string
	timeLbl  string
	messages []MessageRow
}

func shotChatRows(chats []shotChat) []ChatRow {
	rows := make([]ChatRow, 0, len(chats))
	for _, c := range chats {
		rows = append(rows, ChatRow{
			ID: c.id, Title: c.title, Initial: c.initial, AvatarColor: c.color,
			LastMessage: c.lastMsg, TimeLabel: c.timeLbl, UnreadCount: c.unread,
			IsGroup: c.group, Muted: c.muted, Pinned: c.pinned,
		})
	}
	return rows
}

func shotContactRows(chats []shotChat) []ContactRow {
	rows := make([]ContactRow, 0, len(chats))
	for _, c := range chats {
		rows = append(rows, ContactRow{
			ID: c.id, Title: c.title, Initial: c.initial,
			AvatarColor: c.color, IsGroup: c.group,
		})
	}
	return rows
}

func shotFixtures() ([]shotChat, []shotChat) {
	names := []string{
		"林晓", "陈默", "设计组", "产品周会", "Alex Chen", "赵雨桐", "白帆开发",
		"周航", "市场协作", "吴思远", "前端小组", "孙悦", "运维告警", "郑凯",
		"读书会", "何静", "海外客户群", "马可", "咖啡搭子", "测试反馈",
	}
	initials := []string{"林", "陈", "设", "产", "A", "赵", "白", "周", "市", "吴",
		"前", "孙", "运", "郑", "读", "何", "海", "马", "咖", "测"}
	previews := []string{
		"评审改到下午三点", "收到，我看下排期", "新图标稿已上传", "会议纪要已发群里",
		"Thanks, will check.", "第 3 节措辞再确认", "打包脚本已跑通", "数据看板补完了",
		"客户催周五方案", "登录兜底已加上", "升级后样式回归", "晚点把截图发你",
		"夜间构建成功", "周末球局差一人", "先看前两章", "合同附件整理好了",
		"ETA next Monday.", "咖啡店换地址了", "两条可复现路径", "先修最急的那条",
	}
	times := []string{"09:42", "09:31", "09:18", "08:56", "08:40", "昨天", "昨天",
		"昨天", "昨天", "周三", "周三", "周二", "周二", "周一", "周一", "周日",
		"周日", "周六", "周五", "周四"}
	roundsList := []int{30, 12, 24, 8, 20, 1, 16, 5, 28, 2, 10, 6, 26, 4, 14, 9, 18, 7, 22, 11}

	chats := make([]shotChat, 0, len(names))
	avatarPalette := []uint32{
		0x2563eb, 0x16a34a, 0x9333ea, 0xea580c, 0x0891b2,
		0xdc2626, 0x4f46e5, 0x0d9488, 0xca8a04, 0xdb2777,
	}
	for i, name := range names {
		group := i == 2 || i == 3 || i == 6 || i == 8 || i == 10 || i == 12 || i == 16
		chats = append(chats, shotChat{
			id:       int64(1000 + i),
			title:    name,
			initial:  initials[i],
			color:    avatarPalette[i%len(avatarPalette)],
			group:    group,
			muted:    i == 5 || i == 12,
			pinned:   i < 2,
			unread:   []int{3, 0, 12, 128, 0, 0, 1, 0, 2400, 0}[i%10],
			lastMsg:  previews[i],
			timeLbl:  times[i],
			messages: shotConversation(name, group, roundsList[i], i),
		})
	}
	return chats, chats
}

// shotVarietyMessages 生成多样化的短文本样例（全部合成数据）：中英混杂、纯英文、
// emoji 混杂、超长 URL、无空格长串、多行换行、日韩文、RTL 阿拉伯文、代码片段。
func shotVarietyMessages() []MessageRow {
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
	rows := make([]MessageRow, 0, len(texts))
	for i, x := range texts {
		row := MessageRow{
			ID: int64(9000 + i), ChatID: 2001, SenderID: 7,
			SenderName: "样例·多样文本", Text: x.t,
			TimeLabel: fmt.Sprintf("10:%02d", i),
		}
		if i == 0 {
			row.DateLabel = "今天"
		}
		if x.out {
			row.SenderID = 1
			row.SenderName = "我"
			row.Outgoing = true
			row.Status = MessageRead
			if i == len(texts)-1 {
				row.Status = MessageSent
			}
		} else {
			row.Status = MessageRead
		}
		rows = append(rows, row)
	}
	return rows
}

// shotLongMessages 生成长文本样例（合成数据）：对方 300 字中文、自己 1000 字中文。
func shotLongMessages() []MessageRow {
	return []MessageRow{
		{ID: 9100, ChatID: 2002, SenderID: 7, SenderName: "样例·长文本",
			Text: cnRepeat(300), TimeLabel: "10:10", DateLabel: "今天", Status: MessageRead},
		{ID: 9101, ChatID: 2002, SenderID: 1, SenderName: "我",
			Text: cnRepeat(1000), TimeLabel: "10:11", Outgoing: true, Status: MessageRead},
	}
}

// shotMediaMessages 生成富媒体样例（全部合成数据，018-B / 019 §7）：
// photo（带 caption）、audio、video、file、link、other 各一条，incoming/outgoing 混合。
// 缩略图尚未下载，渲染为占位卡片（灰色块 + 图标 + ThumbHint）。
func shotMediaMessages() []MessageRow {
	return []MessageRow{
		{ID: 9200, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind: view.KindPhoto, DateLabel: "今天", Text: "周末爬山拍的照片 🏔️ 海拔 2400 米",
			TimeLabel: "10:20", Status: MessageRead,
			Media: &view.MessageMedia{
				FileName: "IMG_2041.jpg", MimeType: "image/jpeg", SizeBytes: 245760,
				Width: 1280, Height: 960, ThumbHint: "📷 1280×960"}},
		{ID: 9201, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind: view.KindAudio, TimeLabel: "10:21", Outgoing: true, Status: MessageRead,
			Media: &view.MessageMedia{
				FileName: "语音消息.ogg", MimeType: "audio/ogg", SizeBytes: 83412, DurationSec: 42}},
		{ID: 9202, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind: view.KindVideo, Text: "徒步路线视频", TimeLabel: "10:22", Status: MessageRead,
			Media: &view.MessageMedia{
				FileName: "hike-clip.mp4", MimeType: "video/mp4", SizeBytes: 5767168,
				DurationSec: 95, Width: 640, Height: 360, ThumbHint: "▶ 640×360"}},
		{ID: 9203, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind: view.KindFile, TimeLabel: "10:24", Outgoing: true, Status: MessageSent,
			Media: &view.MessageMedia{
				FileName:  "白帆需求文档-v3.docx",
				MimeType:  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
				SizeBytes: 1258291}},
		{ID: 9204, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind: view.KindLink, TimeLabel: "10:25", Status: MessageRead,
			Media: &view.MessageMedia{
				URL:         "https://example.com/blog/white-sail-0.3-media",
				Title:       "White Sail 0.3 发布：富媒体消息上线",
				Description: "新版本支持图片、视频、音频、文件与链接预览，全部本地渲染，不上传任何服务器，欢迎体验并反馈问题。",
				ThumbHint:   "🔗 封面图 320×180"}},
		{ID: 9205, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind: view.KindOther, TimeLabel: "10:26", Outgoing: true, Status: MessageSent,
			Media: &view.MessageMedia{}},
	}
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

func shotConversation(title string, group bool, rounds, seed int) []MessageRow {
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
	members := []string{"林晓", "陈默", "赵雨桐", "周航", "Alex"}
	rows := make([]MessageRow, 0, rounds*2)
	prevDay := ""
	for r := 0; r < rounds; r++ {
		day := "今天"
		if r < rounds-6 {
			day = "昨天"
		}
		if r < rounds-12 {
			day = "周一"
		}
		dateLabel := ""
		if day != prevDay {
			dateLabel = day
			prevDay = day
		}
		peerName := title
		if group {
			peerName = members[(r+seed)%len(members)]
		}
		rows = append(rows, MessageRow{
			ID: int64(r*2 + 1), ChatID: int64(1000 + seed), SenderID: 7,
			SenderName: peerName, Text: peerLines[(r+seed)%len(peerLines)],
			TimeLabel: fmt.Sprintf("%02d:%02d", 9+r/6, (r*7)%60),
			DateLabel: dateLabel, Status: MessageRead,
		})
		status := MessageRead
		if r == rounds-1 {
			status = MessageSent
		}
		rows = append(rows, MessageRow{
			ID: int64(r*2 + 2), ChatID: int64(1000 + seed), SenderID: 1,
			SenderName: "我", Text: meLines[(r*3+seed)%len(meLines)],
			TimeLabel: fmt.Sprintf("%02d:%02d", 9+r/6, (r*7+3)%60),
			Outgoing:  true, Status: status,
		})
	}
	return rows
}
