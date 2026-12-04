package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idealisan/white-sail/internal/view"
)

// 富媒体占位渲染单测（018-B / 019 §7）：格式化小函数、各 Kind 占位块、
// messageBlock 按 Kind 分支后的行数/子串/窄宽不溢出。

func TestFormatSize(t *testing.T) {
	want := []struct {
		n    int64
		want string
	}{
		{0, "0 B"}, {512, "512 B"}, {1023, "1023 B"},
		{2048, "2 KB"}, {1536, "1.5 KB"},
		{1258291, "1.2 MB"}, {8400000, "8 MB"},
		{3 * 1024 * 1024 * 1024, "3 GB"},
	}
	for _, c := range want {
		if got := formatSize(c.n); got != c.want {
			t.Fatalf("formatSize(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	want := []struct {
		sec  int
		want string
	}{
		{0, "0:00"}, {42, "0:42"}, {65, "1:05"}, {599, "9:59"},
		{3600, "1:00:00"}, {3661, "1:01:01"},
	}
	for _, c := range want {
		if got := formatDuration(c.sec); got != c.want {
			t.Fatalf("formatDuration(%d) = %q, want %q", c.sec, got, c.want)
		}
	}
}

func TestURLHost(t *testing.T) {
	want := []struct {
		raw  string
		want string
	}{
		{"", ""},
		{"https://example.com/path?q=1#f", "example.com"},
		{"https://sub.example.co.uk:8443/x", "sub.example.co.uk:8443"},
		{"http://192.168.1.10:10808", "192.168.1.10:10808"},
		{"example.com/a/b", "example.com"}, // 无 scheme 时退化处理
	}
	for _, c := range want {
		if got := urlHost(c.raw); got != c.want {
			t.Fatalf("urlHost(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestMediaBlockKinds(t *testing.T) {
	cases := []struct {
		name  string
		kind  view.MessageKind
		md    *view.MessageMedia
		want  []string // 每个元素都应出现在占位块中
		lines int      // 期望行数（-1 表示不校验）
	}{
		{name: "photo", kind: view.KindPhoto,
			md:   &view.MessageMedia{Width: 320, Height: 240},
			want: []string{"[📷 图片 320×240]"}, lines: 1},
		{name: "photo 未知尺寸", kind: view.KindPhoto,
			md:   &view.MessageMedia{SizeBytes: 51200},
			want: []string{"[📷 图片]"}, lines: 1},
		{name: "video", kind: view.KindVideo,
			md:   &view.MessageMedia{DurationSec: 42, Width: 640, Height: 360},
			want: []string{"[▶ 视频 0:42 · 640×360]"}, lines: 1},
		{name: "audio", kind: view.KindAudio,
			md:   &view.MessageMedia{FileName: "voice-note-0042.ogg", DurationSec: 42},
			want: []string{"[▶ 音频 0:42] voice-note-0042.ogg"}, lines: 1},
		{name: "file", kind: view.KindFile,
			md:   &view.MessageMedia{FileName: "白帆-需求评审-v3.docx", SizeBytes: 1258291},
			want: []string{"[📄 白帆-需求评审-v3.docx 1.2 MB]"}, lines: 1},
		{name: "link", kind: view.KindLink,
			md: &view.MessageMedia{
				URL:         "https://example.com/blog/release?from=chat",
				Title:       "White Sail v0.2.0 发布说明",
				Description: "本次更新把 GUI 渲染层拆成可复用组件。",
			},
			want:  []string{"┃ White Sail v0.2.0 发布说明", "┃ 本次更新把 GUI 渲染层拆成可复用组件。", "┃ example.com"},
			lines: 3},
		{name: "other", kind: view.KindOther,
			md:   &view.MessageMedia{},
			want: []string{"[不支持的消息类型]"}, lines: 1},
	}
	for _, c := range cases {
		lines, w := mediaBlock(c.kind, c.md, 40)
		if c.lines >= 0 && len(lines) != c.lines {
			t.Fatalf("%s: 行数 = %d, want %d (%#v)", c.name, len(lines), c.lines, lines)
		}
		joined := strings.Join(lines, "\n")
		for _, want := range c.want {
			if !strings.Contains(joined, want) {
				t.Fatalf("%s: 占位块缺少 %q，实际 %#v", c.name, want, lines)
			}
		}
		for _, l := range lines {
			if dispW(l) > 40 {
				t.Fatalf("%s: 占位行超宽 %q (w=%d)", c.name, l, dispW(l))
			}
		}
		if w > 40 {
			t.Fatalf("%s: 块宽 %d 超限", c.name, w)
		}
	}
	// Media 为 nil 也不应 panic
	if lines, _ := mediaBlock(view.KindPhoto, nil, 40); len(lines) != 1 {
		t.Fatalf("nil Media 应渲染兜底占位行: %#v", lines)
	}
}

func TestMediaBlockLinkNarrow(t *testing.T) {
	md := &view.MessageMedia{
		URL:         "https://example.com/a/very/long/path",
		Title:       "超长标题超长标题超长标题超长标题超长标题超长标题超长标题超长标题",
		Description: "超长描述超长描述超长描述超长描述超长描述超长描述超长描述超长描述超长描述超长描述",
	}
	for _, wrapW := range []int{10, 16, 24, 40} {
		lines, w := mediaBlock(view.KindLink, md, wrapW)
		if len(lines) < 2 {
			t.Fatalf("wrapW=%d: link 块至少应有标题+域名两行: %#v", wrapW, lines)
		}
		for _, l := range lines {
			if dispW(l) > wrapW {
				t.Fatalf("wrapW=%d: 行超宽 %q (w=%d)", wrapW, l, dispW(l))
			}
		}
		if w > wrapW {
			t.Fatalf("wrapW=%d: 块宽 %d 超限", wrapW, w)
		}
		last := lines[len(lines)-1]
		if !strings.HasPrefix(last, "┃ ") {
			t.Fatalf("wrapW=%d: 最后一行应为带竖线的域名行: %#v", wrapW, lines)
		}
		if wrapW >= dispW("┃ example.com") && !strings.Contains(last, "example.com") {
			t.Fatalf("wrapW=%d: 宽度足够时最后一行应完整显示域名: %#v", wrapW, lines)
		}
	}
}

// mediaFixtureRows 各 Kind 一条（含 caption、incoming/outgoing 混合，合成数据）。
func mediaFixtureRows() []view.MessageRow {
	return []view.MessageRow{
		{ID: 1, SenderName: "对方", Kind: view.KindPhoto, TimeLabel: "10:10", DateLabel: "今天",
			Media: &view.MessageMedia{Width: 320, Height: 240}, Text: "看这张照片", Status: view.MessageRead},
		{ID: 2, SenderName: "我", Kind: view.KindAudio, TimeLabel: "10:11", Outgoing: true, Status: view.MessageRead,
			Media: &view.MessageMedia{FileName: "voice-note-0042.ogg", DurationSec: 42}},
		{ID: 3, SenderName: "对方", Kind: view.KindVideo, TimeLabel: "10:12",
			Media: &view.MessageMedia{DurationSec: 42, Width: 640, Height: 360}, Status: view.MessageRead},
		{ID: 4, SenderName: "我", Kind: view.KindFile, TimeLabel: "10:13", Outgoing: true, Status: view.MessageSent,
			Media: &view.MessageMedia{FileName: "白帆-需求评审-v3.docx", SizeBytes: 1258291}},
		{ID: 5, SenderName: "对方", Kind: view.KindLink, TimeLabel: "10:14",
			Media:  &view.MessageMedia{URL: "https://example.com/blog/release", Title: "发布说明", Description: "描述内容"},
			Status: view.MessageRead},
		{ID: 6, SenderName: "我", Kind: view.KindOther, TimeLabel: "10:15", Outgoing: true, Status: view.MessageSending,
			Media: &view.MessageMedia{}},
	}
}

func TestMessageBlockMediaKinds(t *testing.T) {
	m := New(view.State{Screen: view.ScreenMain, Theme: view.ThemeLight}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	wantSub := map[int64][]string{
		1: {"[📷 图片 320×240]", "看这张照片"},
		2: {"[▶ 音频 0:42] voice-note-0042.ogg", "✓✓"},
		3: {"[▶ 视频 0:42 · 640×360]"},
		4: {"[📄 白帆-需求评审-v3.docx 1.2 MB]", "✓"},
		5: {"┃ 发布说明", "┃ example.com"},
		6: {"[不支持的消息类型]", "…"},
	}
	for _, msg := range mediaFixtureRows() {
		lines := m.messageBlock(msg, 100)
		content := stripANSI(strings.Join(lines, "\n"))
		for _, want := range wantSub[msg.ID] {
			if !strings.Contains(content, want) {
				t.Fatalf("msg %d (Kind=%s) 气泡缺少 %q:\n%s", msg.ID, msg.Kind, want, content)
			}
		}
		// 气泡框架不变：有上边框 ╭、末行下边框 ╰、尾部符号
		hasTop := false
		for _, l := range lines {
			if strings.Contains(stripANSI(l), "╭") {
				hasTop = true
				break
			}
		}
		if !hasTop {
			t.Fatalf("msg %d: 缺少气泡上边框", msg.ID)
		}
		last := stripANSI(lines[len(lines)-1])
		if !strings.Contains(last, "╰") {
			t.Fatalf("msg %d: 末行应为气泡下边框: %q", msg.ID, last)
		}
		all := stripANSI(strings.Join(lines, "\n"))
		if msg.Outgoing && !strings.Contains(all, "◗") {
			t.Fatalf("msg %d: outgoing 应有尾部 ◗", msg.ID)
		}
		if !msg.Outgoing && !strings.Contains(all, "◖") {
			t.Fatalf("msg %d: incoming 应有尾部 ◖", msg.ID)
		}
		// 时间在气泡外：含勾/占位的行不允许同时出现时间
		for _, l := range lines {
			ls := stripANSI(l)
			if (strings.Contains(ls, "✓") || strings.Contains(ls, "…")) && strings.Contains(ls, msg.TimeLabel) {
				t.Fatalf("msg %d: 时间应在气泡外，行: %q", msg.ID, ls)
			}
		}
	}
}

// TestMessageBlockMediaNarrow 不溢出：各窄宽下 messageBlock 输出每行显示宽 ≤ 视口宽。
func TestMessageBlockMediaNarrow(t *testing.T) {
	m := New(view.State{Screen: view.ScreenMain, Theme: view.ThemeLight}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	for _, msg := range mediaFixtureRows() {
		// 长 caption + 长文件名，压窄宽
		msg.Text = "这是一段很长很长的 caption 文字，用来验证窄终端下媒体气泡与 caption 折行都不会超出视口宽度。" + msg.Text
		for _, w := range []int{40, 48, 60, 80, 120} {
			lines := m.messageBlock(msg, w)
			for i, l := range lines {
				if dw := dispW(stripANSI(l)); dw > w {
					t.Fatalf("msg %d w=%d: 第 %d 行超宽 %d > %d: %q", msg.ID, w, i, dw, w, stripANSI(l))
				}
			}
		}
	}
}

// TestMessageBlockTextPathUnchanged 纯文本路径不变：零值 Kind 与 KindText 像素/行数一致，
// 且与改动前行为一致（勾/时间/边框位置由既有 TestMessageBubbleLayout 覆盖）。
func TestMessageBlockTextPathUnchanged(t *testing.T) {
	m := New(view.State{Screen: view.ScreenMain, Theme: view.ThemeLight}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	base := view.MessageRow{ID: 1, SenderName: "对方", Text: "你好，这是一条纯文本消息", TimeLabel: "12:20", Status: view.MessageRead}
	zero := m.messageBlock(base, 100)
	withKind := base
	withKind.Kind = view.KindText
	got := m.messageBlock(withKind, 100)
	if len(zero) != len(got) {
		t.Fatalf("KindText 行数应与零值一致: %d vs %d", len(zero), len(got))
	}
	for i := range zero {
		if zero[i] != got[i] {
			t.Fatalf("第 %d 行不一致:\n%q\n%q", i, zero[i], got[i])
		}
	}
	// 零值 Kind 带 Media 也仍走纯文本路径（契约：零值=纯文本）
	withMedia := base
	withMedia.Media = &view.MessageMedia{Width: 320, Height: 240}
	gotMedia := m.messageBlock(withMedia, 100)
	for i := range zero {
		if zero[i] != gotMedia[i] {
			t.Fatalf("零值 Kind 不应渲染媒体占位，第 %d 行:\n%q\n%q", i, zero[i], gotMedia[i])
		}
	}
}

// TestMediaBubbleWidth 富媒体气泡宽取媒体块宽与 maxBubble 的较小值：
// 上边框行宽 = 3（头像位） + bubbleW，据此反推 bubbleW 应贴合媒体块而不超过 maxBubble。
func TestMediaBubbleWidth(t *testing.T) {
	m := New(view.State{Screen: view.ScreenMain, Theme: view.ThemeLight}, view.Callbacks{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	msg := view.MessageRow{ID: 1, SenderName: "对方", Kind: view.KindPhoto, TimeLabel: "10:10",
		Media: &view.MessageMedia{Width: 320, Height: 240}, Status: view.MessageRead}
	lines := m.messageBlock(msg, 100)
	top := -1
	for i, l := range lines {
		if strings.Contains(stripANSI(l), "╭") {
			top = i
			break
		}
	}
	if top < 0 {
		t.Fatal("未找到气泡上边框行")
	}
	bubbleW := dispW(stripANSI(lines[top])) - 3 // incoming 非中线行前缀 3 格
	contentW := dispW("[📷 图片 320×240]")
	if bubbleW != contentW+4 {
		t.Fatalf("气泡宽应贴合媒体块: bubbleW=%d, want %d", bubbleW, contentW+4)
	}
	maxBubble := clamp(100-12, 12, 48)
	if bubbleW > maxBubble {
		t.Fatalf("气泡宽 %d 超过 maxBubble %d", bubbleW, maxBubble)
	}
	// 宽视口下长文件名的 file 气泡也不应超过 maxBubble
	fileMsg := view.MessageRow{ID: 2, SenderName: "对方", Kind: view.KindFile, TimeLabel: "10:11",
		Media:  &view.MessageMedia{FileName: strings.Repeat("很长的文件名", 20) + ".zip", SizeBytes: 1024 * 1024 * 1024 * 3},
		Status: view.MessageRead}
	for _, l := range m.messageBlock(fileMsg, 100) {
		if strings.Contains(stripANSI(l), "╭") {
			if bw := dispW(stripANSI(l)) - 3; bw > maxBubble {
				t.Fatalf("file 气泡宽 %d 超过 maxBubble %d: %q", bw, maxBubble, stripANSI(l))
			}
		}
	}
}
