// 命令 tui-shot 用合成数据驱动 TUI，把若干界面的 ANSI 渲染结果写入输出目录
// （默认 TMP/uigen/out，可用 -out 修改），再用同目录的 ansi2png.py 转成 PNG 截图。
// 运行方式（docs/023）：go run ./cmd/tui-shot && python cmd/tui-shot/ansi2png.py
// 所有数据均为虚构合成数据，绝不含真实用户数据。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/idealisan/white-sail/internal/tui"
	"github.com/idealisan/white-sail/internal/view"
)

type chatFixture struct {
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
	messages []view.MessageRow
}

func main() {
	lipgloss.SetColorProfile(termenv.TrueColor)

	outDir := flag.String("out", filepath.Join("TMP", "uigen", "out"), "ANSI 输出目录")
	flag.Parse()
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		panic(err)
	}

	chats, contacts := fixtures()
	// 两个专门放多样化文本样例的会话（合成数据），排在列表末尾。
	varietyChat := chatFixture{id: 2001, title: "样例·多样文本", initial: "样", color: 0x0d9488,
		lastMsg: "emoji 混杂 🎉", timeLbl: "10:01", messages: varietyMessages()}
	longChat := chatFixture{id: 2002, title: "样例·长文本", initial: "长", color: 0xdb2777,
		lastMsg: "1000 字长消息…", timeLbl: "10:02", messages: longMessages()}
	mediaChat := chatFixture{id: 2003, title: "样例·富媒体", initial: "媒", color: 0x7c3aed,
		lastMsg: "[📷 图片 320×240]", timeLbl: "10:03", messages: mediaMessages()}
	chats = append(chats, varietyChat, longChat, mediaChat)
	selected := chats[0] // 30 轮对话的私聊

	base := view.State{
		Screen:            view.ScreenMain,
		Theme:             view.ThemeLight,
		Connection:        view.ConnectionOnline,
		Account:           view.Account{Phone: "+86 **** **** 1234", Username: "whitesail_demo"},
		Chats:             chatRows(chats),
		Contacts:          contactRows(contacts),
		Messages:          selected.messages,
		SelectedChatID:    selected.id,
		SelectedContactID: contacts[0].id,
		HasMoreMessages:   true,
		Version:           "v0.2.0",
		ProxyEnabled:      true,
		Proxies: []view.ProxyRow{
			{ID: "p1", Addr: "127.0.0.1", Port: "10808", Selected: true},
			{ID: "p2", Addr: "10.0.0.8", Port: "7890"},
		},
		NotificationsEnabled: true,
	}

	screens := []struct {
		name   string
		state  view.State
		width  int
		height int
		keys   []tea.KeyMsg
	}{
		{name: "01-main-light", state: base, width: 120, height: 50, keys: []tea.KeyMsg{
			{Type: tea.KeyTab}, {Type: tea.KeyTab},
		}},
		{name: "02-main-dark", state: withTheme(base, view.ThemeDark), width: 120, height: 50, keys: []tea.KeyMsg{
			{Type: tea.KeyTab}, {Type: tea.KeyTab},
		}},
		{name: "03-contacts", state: withScreen(base, view.ScreenContacts), width: 120, height: 50},
		{name: "04-settings", state: withScreen(base, view.ScreenSettings), width: 120, height: 50},
		{name: "05-chat-group", state: withChat(base, chats[2]), width: 120, height: 50, keys: []tea.KeyMsg{
			{Type: tea.KeyTab}, {Type: tea.KeyTab},
		}},
		{name: "05-chat-short", state: withChat(base, chats[7]), width: 120, height: 50, keys: []tea.KeyMsg{
			{Type: tea.KeyTab}, {Type: tea.KeyTab},
		}},
		{name: "06-login-code", state: loginState(base, view.LoginCode), width: 100, height: 32},
		{name: "07-proxy", state: proxyState(base), width: 100, height: 32},
		{name: "08-credentials", state: credentialsState(base), width: 100, height: 32},
		// 文本样例：多样化消息内容 + 长文本（全部合成数据）。
		{name: "09-variety-light", state: withChat(base, varietyChat), width: 120, height: 50},
		{name: "10-variety-dark", state: withTheme(withChat(base, varietyChat), view.ThemeDark), width: 120, height: 50},
		{name: "11-longtext-light", state: withChat(base, longChat), width: 120, height: 60},
		// 富媒体样例：photo 带 caption、audio、video、file、link、other（全部合成数据）。
		{name: "12-media-light", state: withChat(base, mediaChat), width: 120, height: 50},
		{name: "13-media-dark", state: withTheme(withChat(base, mediaChat), view.ThemeDark), width: 120, height: 50},
	}

	for _, sc := range screens {
		m := tui.New(sc.state, view.Callbacks{})
		m.Update(tea.WindowSizeMsg{Width: sc.width, Height: sc.height})
		for _, k := range sc.keys {
			m.Update(k)
		}
		body := m.View()
		path := filepath.Join(*outDir, sc.name+".ansi")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			panic(err)
		}
		fmt.Printf("wrote %s (%d lines, %d cols)\n", path, len(strings.Split(body, "\n")),
			lipgloss.Width(body))
	}
}

func withTheme(s view.State, t view.ThemeMode) view.State { s.Theme = t; return s }

func withScreen(s view.State, screen view.Screen) view.State {
	s.Screen = screen
	return s
}

func withChat(s view.State, c chatFixture) view.State {
	s.Messages = c.messages
	s.SelectedChatID = c.id
	return s
}

func loginState(s view.State, step view.LoginStep) view.State {
	s.Screen = view.ScreenLogin
	s.LoginStep = step
	s.Account = view.Account{}
	s.Connection = view.ConnectionConnecting
	s.CodeSentTo = "+86 **** **** 1234"
	s.CodeDelivery = view.CodeDeliveryApp
	s.CodeHint = "验证码已发送到你的其他 Telegram 客户端，请在已登录设备上查看。"
	s.CodeTimeout = 60
	return s
}

func proxyState(s view.State) view.State {
	s.ProxyPanel = true
	return s
}

func credentialsState(s view.State) view.State {
	s.Screen = view.ScreenCredentials
	s.Account = view.Account{}
	s.Connection = view.ConnectionOffline
	s.APIID = "12345678"
	s.APIHash = "0123456789abcdef0123456789abcdef"
	return s
}

func chatRows(chats []chatFixture) []view.ChatRow {
	rows := make([]view.ChatRow, 0, len(chats))
	for _, c := range chats {
		rows = append(rows, view.ChatRow{
			ID: c.id, Title: c.title, Initial: c.initial, AvatarColor: c.color,
			LastMessage: c.lastMsg, TimeLabel: c.timeLbl, UnreadCount: c.unread,
			IsGroup: c.group, Muted: c.muted, Pinned: c.pinned,
		})
	}
	return rows
}

func contactRows(chats []chatFixture) []view.ContactRow {
	rows := make([]view.ContactRow, 0, len(chats))
	for _, c := range chats {
		rows = append(rows, view.ContactRow{
			ID: c.id, Title: c.title, Initial: c.initial,
			AvatarColor: c.color, IsGroup: c.group,
		})
	}
	return rows
}

// fixtures 生成 20 个会话 / 联系人，消息轮数在 1~30 之间轮转。
func fixtures() ([]chatFixture, []chatFixture) {
	names := []string{
		"林晓", "陈默", "设计组", "产品周会", "Alex Chen", "赵雨桐", "白帆开发",
		"周航", "市场协作", "吴思远", "前端小组", "孙悦", "运维告警", "郑凯",
		"读书会", "何静", "海外客户群", "马可", "咖啡搭子", "测试反馈",
	}
	initials := []string{"林", "陈", "设", "产", "A", "赵", "白", "周", "市", "吴",
		"前", "孙", "运", "郑", "读", "何", "海", "马", "咖", "测"}
	previews := []string{
		"评审改到下午三点",
		"收到，我看下排期",
		"新图标稿已上传",
		"会议纪要已发群里",
		"Thanks, will check.",
		"第 3 节措辞再确认",
		"打包脚本已跑通",
		"数据看板补完了",
		"客户催周五方案",
		"登录兜底已加上",
		"升级后样式回归",
		"晚点把截图发你",
		"夜间构建成功",
		"周末球局差一人",
		"先看前两章",
		"合同附件整理好了",
		"ETA next Monday.",
		"咖啡店换地址了",
		"两条可复现路径",
		"先修最急的那条",
	}
	times := []string{"09:42", "09:31", "09:18", "08:56", "08:40", "昨天", "昨天",
		"昨天", "昨天", "周三", "周三", "周二", "周二", "周一", "周一", "周日",
		"周日", "周六", "周五", "周四"}

	chats := make([]chatFixture, 0, len(names))
	for i, name := range names {
		roundsList := []int{30, 12, 24, 8, 20, 1, 16, 5, 28, 2, 10, 6, 26, 4, 14, 9, 18, 7, 22, 11}
		rounds := roundsList[i] // 1..30 轮
		group := i == 2 || i == 3 || i == 6 || i == 8 || i == 10 || i == 12 || i == 16
		chats = append(chats, chatFixture{
			id:       int64(1000 + i),
			title:    name,
			initial:  initials[i],
			color:    uint32(0x3b82f6 + i*0x001a0f),
			group:    group,
			muted:    i == 5 || i == 12,
			pinned:   i < 2,
			unread:   []int{3, 0, 12, 128, 0, 0, 1, 0, 2400, 0}[i%10],
			lastMsg:  previews[i],
			timeLbl:  times[i],
			messages: conversation(name, group, rounds, i),
		})
	}
	return chats, chats
}

// conversation 生成合成的对话内容；发送者按轮次在双方之间交替。
func conversation(title string, group bool, rounds, seed int) []view.MessageRow {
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
	rows := make([]view.MessageRow, 0, rounds*2)
	members := []string{"林晓", "陈默", "赵雨桐", "周航", "Alex"}
	for r := 0; r < rounds; r++ {
		day := "今天"
		if r < rounds-6 {
			day = "昨天"
		}
		if r < rounds-12 {
			day = "周一"
		}
		peerName := title
		if group {
			peerName = members[(r+seed)%len(members)]
		}
		peerText := peerLines[(r+seed)%len(peerLines)]
		meText := meLines[(r*3+seed)%len(meLines)]
		if r == 0 {
			rows = append(rows, view.MessageRow{
				ID: int64(r*2 + 1), ChatID: int64(1000 + seed), SenderID: 7,
				SenderName: peerName, Text: peerText, TimeLabel: "09:02",
				DateLabel: day, Status: view.MessageRead,
			})
		} else {
			rows = append(rows, view.MessageRow{
				ID: int64(r*2 + 1), ChatID: int64(1000 + seed), SenderID: 7,
				SenderName: peerName, Text: peerText, TimeLabel: fmt.Sprintf("%02d:%02d", 9+r/6, (r*7)%60),
				DateLabel: day, Status: view.MessageRead,
			})
		}
		status := view.MessageRead
		if r == rounds-1 {
			status = view.MessageSent
		}
		rows = append(rows, view.MessageRow{
			ID: int64(r*2 + 2), ChatID: int64(1000 + seed), SenderID: 1,
			SenderName: "我", Text: meText, TimeLabel: fmt.Sprintf("%02d:%02d", 9+r/6, (r*7+3)%60),
			Outgoing: true, Status: status,
		})
	}
	return rows
}

// varietyMessages 生成多样化的短文本样例（全部合成数据，与 internal/ui/gui_shot_test.go
// 的 GUI 样例保持同一批内容）：中英混杂、纯英文、emoji 混杂、超长 URL、无空格长串、
// 多行换行、日韩文、RTL 阿拉伯文、代码片段、数字与符号。
func varietyMessages() []view.MessageRow {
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
	rows := make([]view.MessageRow, 0, len(texts))
	for i, x := range texts {
		row := view.MessageRow{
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
			row.Status = view.MessageRead
			if i == len(texts)-1 {
				row.Status = view.MessageSent
			}
		} else {
			row.Status = view.MessageRead
		}
		rows = append(rows, row)
	}
	return rows
}

// longMessages 生成长文本样例（合成数据）：对方 300 字中文、自己 1000 字中文。
func longMessages() []view.MessageRow {
	return []view.MessageRow{
		{ID: 9100, ChatID: 2002, SenderID: 7, SenderName: "样例·长文本",
			Text: cnRepeat(300), TimeLabel: "10:10", DateLabel: "今天", Status: view.MessageRead},
		{ID: 9101, ChatID: 2002, SenderID: 1, SenderName: "我",
			Text: cnRepeat(1000), TimeLabel: "10:11", Outgoing: true, Status: view.MessageRead},
	}
}

// mediaMessages 生成富媒体样例消息（全部合成数据，与 GUI 代理同一批内容）：
// photo 带 caption、audio、video、file、link、other，incoming/outgoing 混合。
func mediaMessages() []view.MessageRow {
	return []view.MessageRow{
		{ID: 9200, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind:  view.KindPhoto,
			Media: &view.MessageMedia{MimeType: "image/jpeg", SizeBytes: 184320, Width: 320, Height: 240},
			Text:  "昨晚拍的海上日落，原图发你 👀", TimeLabel: "10:10",
			DateLabel: "今天", Status: view.MessageRead},
		{ID: 9201, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind:      view.KindAudio,
			Media:     &view.MessageMedia{FileName: "voice-note-0042.ogg", MimeType: "audio/ogg", DurationSec: 42, SizeBytes: 96400},
			TimeLabel: "10:11", Outgoing: true, Status: view.MessageRead},
		{ID: 9202, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind:  view.KindVideo,
			Media: &view.MessageMedia{FileName: "sunset-clip.mp4", MimeType: "video/mp4", DurationSec: 42, Width: 640, Height: 360, SizeBytes: 8400000},
			Text:  "完整版在这儿", TimeLabel: "10:12", Status: view.MessageRead},
		{ID: 9203, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind:      view.KindFile,
			Media:     &view.MessageMedia{FileName: "白帆-需求评审-v3.docx", MimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", SizeBytes: 1258291},
			TimeLabel: "10:13", Outgoing: true, Status: view.MessageSent},
		{ID: 9204, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind: view.KindLink,
			Media: &view.MessageMedia{
				URL:         "https://example.com/blog/white-sail-v0.2-release-notes?from=chat",
				Title:       "White Sail v0.2.0 发布说明：GUI 组件化、代理面板与 TUI 富媒体占位渲染",
				Description: "本次更新把 GUI 渲染层拆成可复用组件，新增代理列表与一键测试连接，TUI 侧开始按 Kind 渲染富媒体消息的文字占位块（缩略图下载是后续任务），欢迎试用并反馈……这段描述会超宽截断。",
			},
			TimeLabel: "10:14", Status: view.MessageRead},
		{ID: 9205, ChatID: 2003, SenderID: 1, SenderName: "我",
			Kind:      view.KindOther, // 贴纸等未支持类型，占位文案兜底
			Media:     &view.MessageMedia{},
			TimeLabel: "10:15", Outgoing: true, Status: view.MessageSending},
		{ID: 9206, ChatID: 2003, SenderID: 7, SenderName: "样例·富媒体",
			Kind:      view.KindPhoto, // 尺寸未知时只显示「图片」
			Media:     &view.MessageMedia{MimeType: "image/png", SizeBytes: 51200},
			TimeLabel: "10:16", Status: view.MessageRead},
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
