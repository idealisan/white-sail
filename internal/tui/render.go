package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

// 布局常量：013 自适应布局的终端等价（决策与取值记录在 docs/022）。
const (
	footerLines  = 2   // 底部：快捷键行 + 错误行
	navW         = 10  // 导航列宽（GUI NAV_W=72px 的终端等价）
	infoW        = 26  // 会话信息面板宽（GUI DETAIL_W=340px 的终端等价）
	contentMin   = 36  // 内容列最小宽（GUI CONTENT_MIN=360px 的终端等价）
	wideInfoCols = 110 // 终端宽 ≥ 该值时信息面板并排为第四列，否则覆盖内容列
	listWMin     = 22
	listWMax     = 36
)

// layoutMetrics 是当前终端宽度下的各列宽度。
type layoutMetrics struct {
	listW, contentW int
	infoColumn      bool // 宽屏：信息面板并排为第四列
	infoOverlay     bool // 窄屏：信息面板覆盖内容列
}

func (m *Model) layout() layoutMetrics {
	lm := layoutMetrics{}
	lm.listW = clamp(m.width-navW-contentMin-2, listWMin, listWMax)
	lm.infoColumn = m.state.ChatInfoPanel && m.width >= wideInfoCols
	lm.infoOverlay = m.state.ChatInfoPanel && !lm.infoColumn
	if lm.infoColumn {
		lm.contentW = max(20, m.width-navW-lm.listW-infoW-3)
	} else {
		lm.contentW = max(20, m.width-navW-lm.listW-2)
	}
	return lm
}

// syncViewport 按当前终端尺寸同步消息视口与输入框宽度。
func (m *Model) syncViewport() {
	lm := m.layout()
	m.messages.Width = max(10, lm.contentW-2)
	// 会话头 3 行（头像标题行 + 元信息行 + 分隔线）+ 输入框 2 行（分隔线 + 输入行）。
	m.messages.Height = max(3, m.height-footerLines-5)
	m.message.Width = max(10, lm.contentW-12)
	m.search.Width = max(8, lm.listW-10)
}

// View 渲染当前帧。只读模型字段，不做任何 I/O。
func (m *Model) View() string {
	body := m.renderBody()
	bodyH := max(3, m.height-footerLines)
	return lipgloss.NewStyle().Height(bodyH).Render(body) + "\n" + m.renderFooter()
}

// renderFooter 底部两行：快捷键提示（左）+ 连接状态（右）；第二行为错误提示。
func (m *Model) renderFooter() string {
	p := m.colors()
	hint := m.footerHint()
	right := m.connectionLabel()
	if m.state.Busy {
		right = lipgloss.NewStyle().Foreground(p.accent).Render("处理中…") + "  " + right
	}
	// 窄终端下提示行截断，保证不超宽
	avail := m.width - lipgloss.Width(right) - 1
	if avail < 10 {
		avail = 10
	}
	hint = truncateW(hint, avail)
	gap := m.width - lipgloss.Width(hint) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	line1 := hint + strings.Repeat(" ", gap) + right
	errText := m.localError
	if errText == "" {
		errText = m.state.Error
	}
	line2 := ""
	if errText != "" {
		line2 = lipgloss.NewStyle().Foreground(p.error).Render("! " + errText)
	}
	return line1 + "\n" + line2
}

func (m *Model) connectionLabel() string {
	p := m.colors()
	switch m.state.Connection {
	case view.ConnectionOnline:
		return lipgloss.NewStyle().Foreground(p.ok).Render("● 在线")
	case view.ConnectionOffline:
		return lipgloss.NewStyle().Foreground(p.muted).Render("● 离线")
	default:
		return lipgloss.NewStyle().Foreground(p.warn).Render("● 连接中")
	}
}

func (m *Model) footerHint() string {
	if m.state.ProxyPanel {
		if m.proxyEdit {
			return "Tab 切换字段  ←→ 类型  T 测试连接  Enter 保存  D 删除  Esc 返回列表  Ctrl+C 退出"
		}
		return "↑↓ 选择  Enter 编辑  A 添加  ←→ 开关  Esc 关闭  Ctrl+C 退出"
	}
	switch m.state.Screen {
	case view.ScreenCredentials:
		return "Tab 切换字段  Enter 提交  G 网络代理  Esc 取消  Ctrl+C 退出"
	case view.ScreenLogin:
		return "Enter 提交  G 网络代理  Esc 返回  Ctrl+C 退出"
	case view.ScreenSettings:
		return "↑↓ 选择设置项  ←→ 代理开关  G 代理  T 主题  N 通知  C 凭据  X 退出登录  Esc 返回  Ctrl+C 退出"
	case view.ScreenContacts:
		return "Tab 切换栏  ↑↓ 选择  Enter 确认  Ctrl+C 退出"
	default:
		return "Tab 切换栏  ↑↓ 选择  Enter 打开  / 搜索  1/2/3 过滤  i 会话信息  Ctrl+P 更早  Ctrl+C 退出"
	}
}

func (m *Model) renderBody() string {
	if m.state.ProxyPanel {
		return m.renderProxyPanel()
	}
	switch m.state.Screen {
	case view.ScreenCredentials:
		return m.renderCredentials()
	case view.ScreenLogin:
		return m.renderLogin()
	default:
		return m.renderWorkspace()
	}
}

// renderCard 居中卡片（登录 / 凭据 / 代理面板共用）。
func (m *Model) renderCard(lines ...string) string {
	p := m.colors()
	card := strings.Join(lines, "\n")
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.accent).
		Padding(1, 2).
		Width(min(64, max(40, m.width-8)))
	return lipgloss.Place(m.width, max(5, m.height-footerLines), lipgloss.Center, lipgloss.Center,
		style.Render(card))
}

// renderWorkspace 渲染工作区：导航列 + 第二列（会话/联系人/设置菜单）+ 内容列（+ 信息面板）。
func (m *Model) renderWorkspace() string {
	p := m.colors()
	lm := m.layout()
	h := max(5, m.height-footerLines)
	sep := lipgloss.NewStyle().Foreground(p.border).Render("│")

	navCol := lipgloss.NewStyle().Width(navW).Height(h).Render(m.renderNav(h))
	var mid string
	switch m.state.Screen {
	case view.ScreenSettings:
		mid = m.renderSettingsMenu(h)
	case view.ScreenContacts:
		mid = m.renderContactsList(h)
	default:
		mid = m.renderChatList(h)
	}
	midCol := lipgloss.NewStyle().Width(lm.listW).Height(h).Render(mid)

	var right string
	switch {
	case m.state.Screen == view.ScreenSettings:
		right = m.renderSettingsContent()
	case lm.infoOverlay:
		right = m.renderChatInfo()
	case m.state.Screen == view.ScreenContacts:
		right = m.renderContactDetail()
	default:
		right = m.renderConversation()
	}
	rightCol := lipgloss.NewStyle().Width(lm.contentW).Height(h).Render(right)

	cols := []string{navCol, sep, midCol, sep, rightCol}
	if lm.infoColumn {
		cols = append(cols, sep,
			lipgloss.NewStyle().Width(infoW).Height(h).Render(m.renderChatInfo()))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols...)
}

// renderNav 渲染左侧导航列（014）：顶部账号头像 + 会话/联系人/设置三项，整格高亮当前项。
func (m *Model) renderNav(h int) string {
	p := m.colors()
	acc := m.state.Account
	av := lipgloss.NewStyle().Background(avatarColor(acc.AvatarColor)).Foreground(p.white).Bold(true)
	center := lipgloss.NewStyle().Width(navW).Align(lipgloss.Center)
	lines := []string{
		"",
		center.Render(av.Render(fitRunes(" "+truncate(accountInitial(acc), 1)+" ", 3))),
		"",
	}
	items := []string{"会话", "联系人", "设置"}
	for i, item := range items {
		st := lipgloss.NewStyle().Width(navW).Foreground(p.muted)
		if i == m.navIndex {
			st = st.Background(p.accentSoft).Foreground(p.accent).Bold(true)
			if m.focus == focusNav {
				st = st.Underline(true)
			}
		}
		lines = append(lines, st.Render(" "+item))
	}
	return padLines(lines, h)
}

// padLines 把若干行裁剪/填充到恰好 h 行。
func padLines(lines []string, h int) string {
	if len(lines) > h {
		lines = lines[:h]
	}
	s := strings.Join(lines, "\n")
	if n := len(lines); n < h {
		s += strings.Repeat("\n", h-n)
	}
	return s
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	runes := []rune(s)
	if width <= 3 {
		return string(runes[:width])
	}
	return string(runes[:width-3]) + "..."
}

// dispW 返回字符串的显示宽度（单元格数，中文占 2 格）。
func dispW(s string) int { return lipgloss.Width(s) }

// fitRunes 按显示宽度截取前缀。
func fitRunes(s string, width int) string {
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

// truncateW 按显示宽度截断（中文按两格算），超出时以 ... 结尾。
func truncateW(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width <= 3 {
		return fitRunes(s, width)
	}
	return fitRunes(s, width-3) + "..."
}
