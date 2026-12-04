package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

// palette 是终端配色：浅色 / 深色两套，取值尽量贴近 GUI 主题 token；
// 气泡与状态勾按 016 单独列出。
type palette struct {
	fg         lipgloss.Color
	muted      lipgloss.Color
	accent     lipgloss.Color
	accentSoft lipgloss.Color // 激活条背景（GUI Accent.Alpha(0.14) 的终端等价色，014）
	border     lipgloss.Color
	error      lipgloss.Color
	ok         lipgloss.Color
	warn       lipgloss.Color
	surface    lipgloss.Color // incoming 气泡底（GUI Surface）
	rowBg      lipgloss.Color
	hoverBg    lipgloss.Color // 光标行底（GUI SurfaceHover）
	white      lipgloss.Color
	// outgoing 气泡（016：浅色 #dcf0ff/#b9d9f5，深色 rgb(43,82,120)/rgb(58,104,148)）。
	bubbleOut       lipgloss.Color
	bubbleOutBorder lipgloss.Color
	tick            lipgloss.Color // 已读勾（016：浅色 #22c55e，深色 #4ade80）
	badge           lipgloss.Color // 未读胶囊底（红，010）
	badgeMuted      lipgloss.Color // 静音会话的未读胶囊底（灰，010）
}

func (m *Model) colors() palette {
	if m.state.Theme == view.ThemeDark {
		return palette{
			fg: "#e6edf3", muted: "#8b949e", accent: "#58a6ff", accentSoft: "#1d3a5f",
			border: "#30363d", error: "#f85149", ok: "#3fb950", warn: "#d29922",
			surface: "#21262d", rowBg: "#161b22", hoverBg: "#262c36", white: "#ffffff",
			bubbleOut: "#2b5278", bubbleOutBorder: "#3a6894", tick: "#4ade80",
			badge: "#da3633", badgeMuted: "#6e7681",
		}
	}
	return palette{
		fg: "#1f2328", muted: "#656d76", accent: "#0969da", accentSoft: "#ddf4ff",
		border: "#d0d7de", error: "#cf222e", ok: "#1a7f37", warn: "#9a6700",
		surface: "#f4f4f5", rowBg: "#f6f8fa", hoverBg: "#eaeef2", white: "#ffffff",
		bubbleOut: "#dcf0ff", bubbleOutBorder: "#b9d9f5", tick: "#22c55e",
		badge: "#d1242f", badgeMuted: "#8c959f",
	}
}

// avatarColor 把 0xRRGGBB 转成终端色；0 表示未指定，用默认头像色（同 GUI colorFromRGB）。
func avatarColor(v uint32) lipgloss.Color {
	if v == 0 {
		return lipgloss.Color("#7ba7e8")
	}
	return lipgloss.Color(fmt.Sprintf("#%06x", v))
}

// accountInitial 是导航栏头像占位字（014）：用户名首字符，否则手机号末位数字，否则「我」。
func accountInitial(a view.Account) string {
	if a.Username != "" {
		r := []rune(a.Username)
		return string(r[0])
	}
	if a.Phone != "" {
		for i := len(a.Phone) - 1; i >= 0; i-- {
			if a.Phone[i] >= '0' && a.Phone[i] <= '9' {
				return string(a.Phone[i])
			}
		}
	}
	return "我"
}
