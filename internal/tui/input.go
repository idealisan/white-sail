package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// inputView 渲染文本输入框为方括号形式：`[内容|光标]`。
// 光标用 | 显式标出（空输入且聚焦时显示 `[|]`），静态渲染（截图 / ANSI 输出）
// 里也能看清输入框与光标位置，不会渲染成空白行。
// 密码框（EchoPassword）只显示圆点，不回显原文；api_hash 等普通字段原样显示，不做脱敏。
func (m *Model) inputView(in *textinput.Model, focused bool) string {
	p := m.colors()
	val := in.Value()
	var shown []rune
	if in.EchoMode == textinput.EchoPassword && val != "" {
		shown = []rune(strings.Repeat("•", utf8.RuneCountInString(val)))
	} else {
		shown = []rune(val)
	}
	pos := in.Position()
	if pos > len(shown) {
		pos = len(shown)
	}
	width := in.Width
	if width <= 0 {
		width = 32
	}
	// 可视窗口按显示宽度（单元格）计算，尽量让光标落在窗口内。
	start := 0
	if dispW(string(shown)) > width {
		// 从光标向前数 width 格
		w := 0
		for i := pos; i > 0; i-- {
			rw := lipgloss.Width(string(shown[i-1]))
			if w+rw > width {
				start = i
				break
			}
			w += rw
		}
	}
	end := start
	w := 0
	for end < len(shown) && w+lipgloss.Width(string(shown[end])) <= width {
		w += lipgloss.Width(string(shown[end]))
		end++
	}
	win := shown[start:end]
	cpos := pos - start
	if cpos < 0 {
		cpos = 0
	}
	if cpos > len(win) {
		cpos = len(win)
	}

	var body string
	switch {
	case focused:
		cursor := lipgloss.NewStyle().Foreground(p.accent).Bold(true).Render("|")
		body = string(win[:cpos]) + cursor + string(win[cpos:])
	case len(shown) == 0 && in.Placeholder != "":
		body = lipgloss.NewStyle().Foreground(p.muted).Render(in.Placeholder)
	default:
		body = string(win)
	}

	bracket := lipgloss.NewStyle().Foreground(p.border)
	if focused {
		bracket = bracket.Foreground(p.accent).Bold(true)
	}
	text := lipgloss.NewStyle().Foreground(p.fg)
	if !focused {
		text = text.Foreground(p.muted)
	}
	prompt := lipgloss.NewStyle().Foreground(p.muted)
	if focused {
		prompt = prompt.Foreground(p.fg)
	}
	return prompt.Render(in.Prompt) + bracket.Render("[") + text.Render(body) + bracket.Render("]")
}
