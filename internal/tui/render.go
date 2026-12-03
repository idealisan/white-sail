package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

type palette struct {
	fg      lipgloss.Color
	muted   lipgloss.Color
	accent  lipgloss.Color
	border  lipgloss.Color
	error   lipgloss.Color
	ok      lipgloss.Color
	rowBg   lipgloss.Color
	hoverBg lipgloss.Color
}

func (m *Model) colors() palette {
	if m.state.Theme == view.ThemeDark {
		return palette{
			fg: "#e6edf3", muted: "#8b949e", accent: "#58a6ff", border: "#30363d",
			error: "#f85149", ok: "#3fb950", rowBg: "#161b22", hoverBg: "#1f6feb",
		}
	}
	return palette{
		fg: "#1f2328", muted: "#656d76", accent: "#0969da", border: "#d0d7de",
		error: "#cf222e", ok: "#1a7f37", rowBg: "#f6f8fa", hoverBg: "#ddf4ff",
	}
}

func (m *Model) baseStyle() lipgloss.Style {
	p := m.colors()
	return lipgloss.NewStyle().Foreground(p.fg)
}

func (m *Model) paneStyle(active bool) lipgloss.Style {
	p := m.colors()
	s := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.border).
		Padding(0, 1).
		Background(p.rowBg)
	if active {
		s = s.BorderForeground(p.accent)
	}
	return s
}

// View 渲染当前帧。只读模型字段，不做任何 I/O。
func (m *Model) View() string {
	p := m.colors()
	header := m.renderHeader()
	footer := m.renderFooter()
	body := m.renderBody()

	headerLines := strings.Count(header, "\n") + 1
	bodyHeight := max(3, m.height-headerLines-1)
	return m.baseStyle().Render(header + "\n" + lipgloss.NewStyle().Height(bodyHeight).Render(body) + "\n" +
		lipgloss.NewStyle().Foreground(p.muted).Render(footer))
}

func (m *Model) renderHeader() string {
	p := m.colors()
	title := lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("White Sail")
	connText := string(m.state.Connection)
	connStyle := lipgloss.NewStyle().Foreground(p.muted)
	switch m.state.Connection {
	case view.ConnectionOnline:
		connStyle = connStyle.Foreground(p.ok)
	case view.ConnectionOffline:
		connStyle = connStyle.Foreground(p.error)
	}
	parts := []string{title, connStyle.Render("[" + connText + "]")}
	if m.accountLabel() != "" {
		parts = append(parts, lipgloss.NewStyle().Foreground(p.muted).Render(m.accountLabel()))
	}
	if m.state.Busy {
		parts = append(parts, lipgloss.NewStyle().Foreground(p.accent).Render("处理中…"))
	}
	head := strings.Join(parts, "  ")
	errText := m.localError
	if errText == "" {
		errText = m.state.Error
	}
	if errText != "" {
		head += "\n" + lipgloss.NewStyle().Foreground(p.error).Render("! "+errText)
	}
	return head
}

func (m *Model) accountLabel() string {
	if m.state.Account.Phone != "" {
		return m.state.Account.Phone
	}
	if m.state.Account.Username != "" {
		return m.state.Account.Username
	}
	return ""
}

func (m *Model) renderFooter() string {
	if m.state.ProxyPanel {
		if m.proxyEdit {
			return m.proxyEditFooter()
		}
		return "↑↓ 选择  Enter 编辑  A 添加  ←→ 开关  Esc 关闭"
	}
	switch m.state.Screen {
	case view.ScreenCredentials:
		return "Tab 切换字段  Enter 提交  Esc 取消  Ctrl+C 退出"
	case view.ScreenLogin:
		return "Enter 提交  Esc 返回  Ctrl+C 退出"
	case view.ScreenSettings:
		return "←→ 代理开关  G 代理设置  T 主题  N 通知  C 凭据  X 退出登录  Esc 返回"
	case view.ScreenContacts:
		return "Tab 切换栏  ↑↓ 选择  Enter 确认  Ctrl+C 退出"
	default:
		return "Tab 切换栏  ↑↓ 选择  Enter 确认  / 搜索  1/2/3 过滤  Ctrl+P 更早  Ctrl+C 退出"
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
	case view.ScreenSettings:
		return m.renderWorkspace(m.renderSettings())
	case view.ScreenContacts:
		return m.renderWorkspace(m.renderContacts())
	default:
		return m.renderWorkspace(m.renderMessages())
	}
}

func (m *Model) renderCard(lines ...string) string {
	p := m.colors()
	card := strings.Join(lines, "\n")
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.accent).
		Padding(1, 2).
		Width(min(64, max(40, m.width-8)))
	return lipgloss.Place(m.width, max(5, m.height-3), lipgloss.Center, lipgloss.Center,
		style.Render(card))
}

func (m *Model) renderCredentials() string {
	p := m.colors()
	hint := ""
	if m.hashHint != "" {
		hint = lipgloss.NewStyle().Foreground(p.muted).Render("已保存 api_hash: " + m.hashHint + "（重新输入以修改）")
	}
	return m.renderCard(
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("首次启动 · Telegram 凭据"),
		"",
		m.apiID.View(),
		m.apiHash.View(),
		hint,
		"",
		lipgloss.NewStyle().Foreground(p.muted).Render("凭据只保存在本地 SQLite，不会上传（AC-11）"),
		lipgloss.NewStyle().Foreground(p.accent).Render("G 网络代理（可选）"),
	)
}

func (m *Model) renderLogin() string {
	p := m.colors()
	steps := []string{"1 手机号", "2 验证码", "3 两步验证"}
	current := 0
	switch m.state.LoginStep {
	case view.LoginCode:
		current = 1
	case view.LoginTwoFactor:
		current = 2
	}
	for i := range steps {
		if i == current {
			steps[i] = lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render(steps[i])
		} else {
			steps[i] = lipgloss.NewStyle().Foreground(p.muted).Render(steps[i])
		}
	}
	var input string
	var extra string
	switch m.state.LoginStep {
	case view.LoginCode:
		input = m.code.View()
		hint := m.state.CodeHint
		if hint == "" {
			hint = "验证码已发送，请查看你的 Telegram 客户端或短信。"
		}
		extra = lipgloss.NewStyle().Foreground(p.muted).Render(hint)
	case view.LoginTwoFactor:
		input = m.password.View()
	default:
		input = m.phone.View()
	}
	return m.renderCard(
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("登录 · "+strings.Join(steps, "  →  ")),
		"",
		input,
		extra,
		lipgloss.NewStyle().Foreground(p.accent).Render("G 网络代理（可选）"),
	)
}

// renderWorkspace 渲染三栏：导航 / 会话列表 / 右侧（消息或设置）。
func (m *Model) renderWorkspace(right string) string {
	navW := 10
	chatW := clamp(m.width/3, 22, 38)
	rightW := m.width - navW - chatW - 8
	if rightW < 24 {
		rightW = 24
	}
	h := max(5, m.height-4)

	nav := m.paneStyle(m.focus == focusNav).Width(navW).Height(h).Render(m.renderNav(h - 2))
	chats := m.paneStyle(m.focus == focusChats).Width(chatW).Height(h).Render(m.renderChatList(h - 2))
	rightPane := m.paneStyle(m.focus == focusMessages || m.state.Screen == view.ScreenSettings).
		Width(rightW).Height(h).Render(right)
	return lipgloss.JoinHorizontal(lipgloss.Top, nav, " ", chats, " ", rightPane)
}

func (m *Model) renderNav(height int) string {
	p := m.colors()
	items := []string{"会话", "联系人", "设置"}
	var lines []string
	for i, item := range items {
		prefix := "  "
		style := lipgloss.NewStyle().Foreground(p.muted)
		if i == m.navIndex && m.focus == focusNav {
			prefix = "> "
			style = style.Foreground(p.accent).Bold(true)
		}
		lines = append(lines, style.Render(prefix+item))
	}
	return strings.Join(lines, "\n") + strings.Repeat("\n", max(0, height-len(lines)))
}

func (m *Model) renderChatList(height int) string {
	p := m.colors()
	filters := []string{"全部", "未读", "群组"}
	var tabs []string
	for i, label := range filters {
		text := strconv.Itoa(i+1) + " " + label
		if int(m.filter) == i {
			tabs = append(tabs, lipgloss.NewStyle().Foreground(p.accent).Bold(true).Render("["+text+"]"))
		} else {
			tabs = append(tabs, lipgloss.NewStyle().Foreground(p.muted).Render(" "+text+" "))
		}
	}
	lines := []string{strings.Join(tabs, " "), ""}
	if m.searchActive || m.search.Value() != "" {
		lines = append(lines, m.search.View())
		lines = append(lines, "")
	}

	chats := m.state.Chats
	visible := max(1, height-len(lines))
	start := clamp(m.chatCursor-visible/2, 0, max(0, len(chats)-visible))
	end := min(len(chats), start+visible)
	for i := start; i < end; i++ {
		c := chats[i]
		prefix := "  "
		style := lipgloss.NewStyle().Foreground(p.fg)
		if i == m.chatCursor && m.focus == focusChats {
			prefix = "> "
			style = style.Foreground(p.accent).Bold(true)
		}
		title := truncate(c.Title, 18)
		if c.UnreadCount > 0 {
			title += " [" + strconv.Itoa(c.UnreadCount) + "]"
		}
		lines = append(lines, style.Render(prefix+truncate(c.Initial, 1)+" "+title))
		preview := c.LastMessage
		if c.Muted {
			preview = "[静音] " + preview
		}
		if c.Pinned {
			preview = "[置顶] " + preview
		}
		lines = append(lines, "   "+lipgloss.NewStyle().Foreground(p.muted).Render(
			truncate(preview, 22)+"  "+c.TimeLabel))
	}
	if len(chats) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render("  暂无会话"))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderMessages() string {
	p := m.colors()
	title := "消息"
	if m.state.SelectedChatID != 0 {
		for _, c := range m.state.Chats {
			if c.ID == m.state.SelectedChatID {
				title = c.Title
				break
			}
		}
	}
	head := lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render(truncate(title, 30))
	body := m.messages.View()
	input := m.message.View()
	return head + "\n" + body + "\n" +
		lipgloss.NewStyle().Foreground(p.border).Render(strings.Repeat("─", max(4, m.width/2))) + "\n" + input
}

func (m *Model) renderSettings() string {
	p := m.colors()
	theme := "浅色"
	if m.state.Theme == view.ThemeDark {
		theme = "深色"
	}
	notif := "关闭"
	if m.state.NotificationsEnabled {
		notif = "开启"
	}
	proxyEnabled := "off"
	if m.state.ProxyEnabled {
		proxyEnabled = "on"
	}
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("设置"),
		"",
		"主题: " + theme + "  [T]    通知: " + notif + "  [N]",
		"网络代理: " + proxyEnabled + "  [← →]  配置 [G]",
	}
	if len(m.state.Proxies) == 0 {
		lines = append(lines, "  暂无代理配置")
	}
	for _, row := range m.state.Proxies {
		mark := "( )"
		if row.Selected {
			mark = "(x)"
		}
		lines = append(lines, "  "+mark+" "+row.Addr+":"+row.Port)
	}
	lines = append(lines, "", "修改凭据 [C]    退出登录 [X]    返回 [Esc]")
	return strings.Join(lines, "\n")
}

// proxyEditFooter 只显示当前编辑表单实际可用的操作。
func (m *Model) proxyEditFooter() string {
	if m.proxyEditID != "" {
		return "Tab 切换字段  ←→ 类型  Enter 保存  D 删除  Esc 取消"
	}
	return "Tab 切换字段  ←→ 类型  Enter 保存  Esc 取消"
}

// renderContacts 渲染联系人页，只展示会话元数据，不展示消息内容。
func (m *Model) renderContacts() string {
	p := m.colors()
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("联系人"),
		"",
		"仅展示已缓存会话中的联系人，不包含消息内容",
		"",
	}
	if len(m.state.Contacts) == 0 {
		lines = append(lines, "  暂无联系人")
	}
	for _, contact := range m.state.Contacts {
		kind := "私聊"
		if contact.IsGroup {
			kind = "群组"
		}
		lines = append(lines, "  "+truncate(contact.Initial, 1)+"  "+
			truncate(contact.Title, 28)+"  "+kind)
	}
	return strings.Join(lines, "\n")
}

// renderProxyPanel 渲染登录前 / 登录后共用的独立代理面板。
func (m *Model) renderProxyPanel() string {
	p := m.colors()
	title := lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("网络代理")
	if m.proxyEdit {
		typeLabel := proxyTypes[m.proxyType]
		lines := []string{
			title,
			"",
			"类型: " + typeLabel + "   (← → 切换)",
			m.proxyAddr.View(),
			m.proxyPort.View(),
			m.proxyUser.View(),
			m.proxyPass.View(),
			"",
			m.proxyEditFooter(),
		}
		return m.renderCard(lines...)
	}
	enabled := "off"
	if m.state.ProxyEnabled {
		enabled = "on"
	}
	lines := []string{title, "", "使用代理: " + enabled + "   (← → 切换)", ""}
	if len(m.state.Proxies) == 0 {
		lines = append(lines, "  暂无代理配置")
	}
	for i, row := range m.state.Proxies {
		mark := "( )"
		if row.Selected {
			mark = "(x)"
		}
		line := "  " + mark + " " + row.Addr + ":" + row.Port
		if i == m.proxyCursor {
			line = lipgloss.NewStyle().Foreground(p.accent).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "Enter 编辑   A 添加   Esc 关闭")
	return m.renderCard(lines...)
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
