package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

// rebuildMessages 把消息重建成气泡内容（016/017）写入消息视口。
func (m *Model) rebuildMessages() {
	p := m.colors()
	w := m.messages.Width
	if w < 10 {
		w = 60
	}
	if len(m.state.Messages) == 0 {
		m.messages.SetContent(lipgloss.NewStyle().Foreground(p.muted).Render(centerText("暂无消息", w)))
		return
	}
	var lines []string
	prevDate := ""
	for _, msg := range m.state.Messages {
		if msg.DateLabel != "" && msg.DateLabel != prevDate {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render(centerText("── "+msg.DateLabel+" ──", w)))
			prevDate = msg.DateLabel
		} else if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, m.messageBlock(msg, w)...)
		if msg.Status == view.MessageFailed {
			// 失败消息已落 outbox（docs/026 §3）：提示可重试或丢弃。
			hint := "发送失败：ctrl+r 重试 / ctrl+d 丢弃"
			lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render(centerText(hint, w)))
		}
	}
	m.messages.SetContent(strings.Join(lines, "\n"))
	m.messages.GotoBottom()
}

// messageBlock 渲染一条消息气泡（016/017，富媒体占位 018-B / 019 §7）：
//   - 时间在气泡外、底部对齐：incoming 在气泡右侧，outgoing 在气泡左侧；
//   - 状态勾在气泡内右下角（仅 outgoing）：… / ✓ / ✓✓(绿) / !（红）；
//   - 尾部画在头像一侧边缘的中线（incoming ◖，outgoing ◗）；
//   - 气泡最大宽 460px 的终端等价（不超过视口）；
//   - 纯文本（Kind 零值/KindText）走原有路径，像素与行数不变；
//     富媒体 Kind 先渲染媒体占位块，caption（Text）在其下方正常折行。
func (m *Model) messageBlock(msg view.MessageRow, w int) []string {
	p := m.colors()
	// 给头像(3)+尾部(1)+气泡外时间(≤6)留位，避免视口裁行
	maxBubble := clamp(w-12, 12, 48)
	tick, tickStyle := m.tickFor(msg)
	tickW := dispW(tick)

	wrapW := maxBubble - 4 // 边框 2 + 两侧 padding 2
	if msg.Outgoing && tickW > 0 {
		wrapW -= tickW + 1 // 给气泡内右下的勾留位
	}
	if wrapW < 4 {
		wrapW = 4
	}
	var contentLines []string
	contentW := 0
	if isMediaKind(msg.Kind) {
		// 媒体占位块宽度不超过 maxBubble（018-B）
		var mediaW int
		contentLines, mediaW = mediaBlock(msg.Kind, msg.Media, wrapW)
		contentW = mediaW
		if msg.Text != "" { // caption：媒体块下方正常折行
			for _, l := range wrapText(msg.Text, wrapW) {
				contentLines = append(contentLines, l)
				contentW = max(contentW, dispW(l))
			}
		}
	} else {
		contentLines = wrapText(msg.Text, wrapW)
		for _, l := range contentLines {
			contentW = max(contentW, dispW(l))
		}
	}
	bubbleW := contentW + 4
	if msg.Outgoing && tickW > 0 {
		bubbleW = contentW + tickW + 5
	}
	if bubbleW > w {
		bubbleW = w
	}

	var bgC, bdC lipgloss.Color
	if msg.Outgoing {
		bgC, bdC = p.bubbleOut, p.bubbleOutBorder
	} else {
		bgC, bdC = p.surface, p.border
	}
	bg := lipgloss.NewStyle().Background(bgC)
	bd := lipgloss.NewStyle().Foreground(bdC).Background(bgC)

	bubble := make([]string, 0, len(contentLines)+2)
	bubble = append(bubble, bd.Render("╭"+strings.Repeat("─", bubbleW-2)+"╮"))
	for i, l := range contentLines {
		inner := " " + l + strings.Repeat(" ", contentW-dispW(l))
		if msg.Outgoing && i == len(contentLines)-1 && tick != "" {
			inner += " " + tickStyle.Render(tick) + " "
		} else {
			inner += " "
		}
		bubble = append(bubble, bd.Render("│")+bg.Render(inner)+bd.Render("│"))
	}
	bubble = append(bubble, bd.Render("╰"+strings.Repeat("─", bubbleW-2)+"╯"))

	timeStr := lipgloss.NewStyle().Foreground(p.muted).Render(msg.TimeLabel)
	timeW := lipgloss.Width(timeStr)
	mid := len(bubble) / 2 // 尾部画在中线（头像中心高度，016）

	var out []string
	if msg.Outgoing {
		for i, bl := range bubble {
			tail := ""
			if i == mid {
				tail = bd.Render("◗")
			}
			cw := bubbleW + dispW(tail)
			if i == len(bubble)-1 {
				// 时间在气泡左侧、底部对齐
				pad := max(0, w-cw-timeW-1)
				out = append(out, timeStr+" "+strings.Repeat(" ", pad)+bl+tail)
			} else {
				pad := max(0, w-cw)
				out = append(out, strings.Repeat(" ", pad)+bl+tail)
			}
		}
		return out
	}

	// incoming：左侧头像 + 尾部 ◖，时间在气泡右侧、底部对齐
	name := msg.SenderName
	if name == "" {
		name = strconv.FormatInt(msg.SenderID, 10)
	}
	if name != "" {
		out = append(out, lipgloss.NewStyle().Foreground(p.muted).Render("    "+name))
	}
	initial := "?"
	if r := []rune(name); len(r) > 0 {
		initial = string(r[0])
	}
	av := lipgloss.NewStyle().Background(avatarColor(0)).Foreground(p.white).Bold(true).
		Render(fitRunes(" "+truncate(initial, 1)+" ", 3))
	for i, bl := range bubble {
		seg := "   "
		tail := ""
		if i == mid {
			seg = av
			tail = bd.Render("◖")
		}
		line := seg + tail + bl
		if i == len(bubble)-1 {
			line += " " + timeStr
		}
		out = append(out, line)
	}
	return out
}

// tickFor 返回状态勾与配色（016）：仅 outgoing 有勾，已读勾为绿色。
func (m *Model) tickFor(msg view.MessageRow) (string, lipgloss.Style) {
	if !msg.Outgoing {
		return "", lipgloss.NewStyle()
	}
	p := m.colors()
	switch msg.Status {
	case view.MessageSending:
		return "…", lipgloss.NewStyle().Foreground(p.warn)
	case view.MessageSent:
		return "✓", lipgloss.NewStyle().Foreground(p.muted)
	case view.MessageRead:
		return "✓✓", lipgloss.NewStyle().Foreground(p.tick).Bold(true)
	case view.MessageFailed:
		return "!", lipgloss.NewStyle().Foreground(p.error).Bold(true)
	}
	return "", lipgloss.NewStyle()
}

// wrapText 按显示宽度（单元格）折行，优先在空白处断行。
func wrapText(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		runes := []rune(para)
		widths := make([]int, len(runes))
		total := 0
		for i, r := range runes {
			widths[i] = lipgloss.Width(string(r))
			total += widths[i]
		}
		if total == 0 {
			lines = append(lines, "")
			continue
		}
		start := 0 // rune 下标
		for start < len(runes) {
			// 找本行能放下的最远位置（每行从 0 累计宽度）
			end := start
			endW := 0
			for end < len(runes) && endW+widths[end] <= width {
				endW += widths[end]
				end++
			}
			if end >= len(runes) {
				lines = append(lines, string(runes[start:]))
				break
			}
			if end == start { // 单个字符超宽，硬切
				end = start + 1
			}
			// 优先在窗口内最后一个空白处断行（断在空格之前，避免行尾空格）
			brk := -1
			skip := -1
			for i := end; i > start; i-- {
				if runes[i-1] == ' ' {
					brk = i - 1
					skip = i
					break
				}
			}
			if brk > start {
				lines = append(lines, string(runes[start:brk]))
				start = skip
				for start < len(runes) && runes[start] == ' ' {
					start++
				}
			} else {
				lines = append(lines, string(runes[start:end]))
				start = end
			}
		}
	}
	return lines
}

// formatCount 未读数紧凑格式（010：<10 保留一位小数的 K/M/B）。
func formatCount(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 1_000_000:
		return compactUnit(n, 1000, "K")
	case n < 1_000_000_000:
		return compactUnit(n, 1_000_000, "M")
	default:
		return compactUnit(n, 1_000_000_000, "B")
	}
}

func compactUnit(n, unit int, suffix string) string {
	v := float64(n) / float64(unit)
	if v < 10 {
		s := strconv.FormatFloat(v, 'f', 1, 64)
		s = strings.TrimSuffix(s, ".0")
		return s + suffix
	}
	return strconv.Itoa(int(v)) + suffix
}

// centerText 居中到 w 宽（按显示宽度）。
func centerText(s string, w int) string {
	n := dispW(s)
	if n >= w {
		return s
	}
	left := (w - n) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-n-left)
}
