package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

// renderChatList 渲染第二列会话列表（010/011）：两行一条，
// 头像 + 标题（静音斜铃 ⊘ / 群标 / 置顶 ▲），右列未读胶囊在上、时间在下。
func (m *Model) renderChatList(h int) string {
	p := m.colors()
	w := m.layout().listW - 2
	lines := []string{lipgloss.NewStyle().Bold(true).Render("会话")}
	searchSt := lipgloss.NewStyle().Width(w).Foreground(p.muted)
	if m.searchActive {
		searchSt = searchSt.Background(p.hoverBg).Foreground(p.fg)
	}
	lines = append(lines, searchSt.Render(m.inputView(&m.search, m.searchActive)))
	labels := []string{"全部", "未读", "群组"}
	var segs []string
	for i, lb := range labels {
		t := strconv.Itoa(i+1) + " " + lb
		if int(m.filter) == i {
			segs = append(segs, lipgloss.NewStyle().Background(p.accentSoft).Foreground(p.accent).Bold(true).Render(" "+t+" "))
		} else {
			segs = append(segs, lipgloss.NewStyle().Foreground(p.muted).Render(" "+t+" "))
		}
	}
	lines = append(lines, strings.Join(segs, ""))
	lines = append(lines, lipgloss.NewStyle().Foreground(p.border).Render(strings.Repeat("─", w)))

	chats := m.state.Chats
	if len(chats) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render("  暂无会话"))
		return padLines(lines, h)
	}
	visible := max(1, (h-len(lines))/2)
	start := clamp(m.chatCursor-visible/2, 0, max(0, len(chats)-visible))
	end := min(len(chats), start+visible)
	for i := start; i < end; i++ {
		selected := chats[i].ID == m.state.SelectedChatID
		cursor := i == m.chatCursor && m.focus == focusChats
		lines = append(lines, m.chatRowLines(chats[i], w, selected, cursor)...)
	}
	return padLines(lines, h)
}

// chatRowLines 渲染一条会话（两行）。
func (m *Model) chatRowLines(c view.ChatRow, w int, selected, cursor bool) []string {
	p := m.colors()
	badge := ""
	if c.UnreadCount > 0 {
		badge = " " + formatCount(c.UnreadCount) + " "
	}
	rightW := max(lipgloss.Width(c.TimeLabel), lipgloss.Width(badge))
	if rightW == 0 {
		rightW = 1
	}
	iconPlain := ""
	if c.Muted {
		iconPlain += " ⊘"
	}
	if c.IsGroup {
		iconPlain += " 群"
	}
	if c.Pinned {
		iconPlain += " ▲"
	}
	titleW := w - 4 - rightW - dispW(iconPlain)
	title := truncateW(c.Title, max(1, titleW))

	var iconStyled string
	if c.Muted {
		iconStyled += lipgloss.NewStyle().Foreground(p.warn).Render(" ⊘")
	}
	if c.IsGroup {
		iconStyled += lipgloss.NewStyle().Foreground(p.accent).Render(" 群")
	}
	if c.Pinned {
		iconStyled += lipgloss.NewStyle().Foreground(p.warn).Render(" ▲")
	}

	av := lipgloss.NewStyle().Background(avatarColor(c.AvatarColor)).Foreground(p.white).Bold(true).
		Render(fitRunes(" "+truncate(c.Initial, 1)+" ", 3))
	badgeStyled := ""
	if c.UnreadCount > 0 {
		bg := p.badge
		if c.Muted {
			bg = p.badgeMuted // 静音会话未读胶囊用灰色（010）
		}
		badgeStyled = lipgloss.NewStyle().Background(bg).Foreground(p.white).Render(badge)
	}
	padRight := rightW - dispW(badge)
	if padRight < 0 {
		padRight = 0
	}
	timeStyled := lipgloss.NewStyle().Foreground(p.muted).Render(c.TimeLabel)
	padTime := rightW - dispW(c.TimeLabel)
	if padTime < 0 {
		padTime = 0
	}

	left1 := 4 + dispW(title) + dispW(iconPlain)
	line1 := av + " " + title + iconStyled +
		strings.Repeat(" ", max(0, w-left1-rightW)) +
		strings.Repeat(" ", padRight) + badgeStyled
	preview := truncateW(c.LastMessage, max(1, w-4-rightW))
	line2 := "    " + lipgloss.NewStyle().Foreground(p.muted).Render(preview) +
		strings.Repeat(" ", max(0, w-4-dispW(preview)-rightW)) +
		strings.Repeat(" ", padTime) + timeStyled

	row := lipgloss.NewStyle()
	switch {
	case selected:
		row = row.Background(p.accent).Foreground(p.white)
	case cursor:
		row = row.Background(p.hoverBg)
	}
	return []string{
		row.Width(w).Render(line1),
		row.Width(w).Render(line2),
	}
}

// renderContactsList 联系人列表（只展示会话元数据，不含消息内容）。
func (m *Model) renderContactsList(h int) string {
	p := m.colors()
	w := m.layout().listW - 2
	lines := []string{
		lipgloss.NewStyle().Bold(true).Render("联系人"),
		lipgloss.NewStyle().Foreground(p.muted).Render(truncate("已缓存会话中的联系人", w)),
		lipgloss.NewStyle().Foreground(p.border).Render(strings.Repeat("─", w)),
	}
	contacts := m.state.Contacts
	if len(contacts) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render("  暂无联系人"))
		return padLines(lines, h)
	}
	visible := max(1, h-len(lines))
	start := clamp(m.chatCursor, 0, max(0, len(contacts)-visible))
	end := min(len(contacts), start+visible)
	for i := start; i < end; i++ {
		c := contacts[i]
		kind := "私聊"
		if c.IsGroup {
			kind = "群组"
		}
		av := lipgloss.NewStyle().Background(avatarColor(c.AvatarColor)).Foreground(p.white).Bold(true).
			Render(fitRunes(" "+truncate(c.Initial, 1)+" ", 3))
		line := av + " " + truncateW(c.Title, max(1, w-10)) + "  " +
			lipgloss.NewStyle().Foreground(p.muted).Render(kind)
		row := lipgloss.NewStyle()
		if c.ID == m.state.SelectedContactID {
			row = row.Background(p.accent).Foreground(p.white)
		} else if i == m.chatCursor && m.focus == focusChats {
			row = row.Background(p.hoverBg)
		}
		lines = append(lines, row.Width(w).Render(line))
	}
	return padLines(lines, h)
}

// renderContactDetail 联系人详情（元数据only）。
func (m *Model) renderContactDetail() string {
	p := m.colors()
	for _, c := range m.state.Contacts {
		if c.ID != m.state.SelectedContactID {
			continue
		}
		kind := "私聊"
		if c.IsGroup {
			kind = "群组"
		}
		av := lipgloss.NewStyle().Background(avatarColor(c.AvatarColor)).Foreground(p.white).Bold(true).
			Render(" " + truncate(c.Initial, 1) + " ")
		return padLines([]string{
			av + "  " + lipgloss.NewStyle().Bold(true).Render(c.Title),
			lipgloss.NewStyle().Foreground(p.muted).Render("类型: " + kind),
			"",
			lipgloss.NewStyle().Foreground(p.muted).Render("仅展示会话元数据，不读取消息内容。"),
		}, m.height-footerLines)
	}
	return padLines([]string{lipgloss.NewStyle().Foreground(p.muted).Render("选择左侧联系人查看详情")},
		m.height-footerLines)
}

// settingsSections 是设置菜单顺序（同 GUI settings.go）。
var settingsSections = []view.SettingsSection{
	view.SettingsAccount, view.SettingsAppearance, view.SettingsNotifications,
	view.SettingsCredentials, view.SettingsProxy, view.SettingsAbout,
}

func sectionLabel(s view.SettingsSection) string {
	switch s {
	case view.SettingsAccount:
		return "账号"
	case view.SettingsAppearance:
		return "外观"
	case view.SettingsNotifications:
		return "通知"
	case view.SettingsCredentials:
		return "Telegram API 凭据"
	case view.SettingsProxy:
		return "网络代理"
	case view.SettingsAbout:
		return "关于"
	}
	return string(s)
}

func nextSection(cur view.SettingsSection) view.SettingsSection {
	for i, s := range settingsSections {
		if s == cur {
			return settingsSections[(i+1)%len(settingsSections)]
		}
	}
	return settingsSections[0]
}

func prevSection(cur view.SettingsSection) view.SettingsSection {
	for i, s := range settingsSections {
		if s == cur {
			return settingsSections[(i-1+len(settingsSections))%len(settingsSections)]
		}
	}
	return settingsSections[0]
}

// renderSettingsMenu 设置页第二列菜单。
func (m *Model) renderSettingsMenu(h int) string {
	p := m.colors()
	w := m.layout().listW - 2
	cur := m.state.SettingsSection
	lines := []string{
		lipgloss.NewStyle().Bold(true).Render("设置"),
		lipgloss.NewStyle().Foreground(p.muted).Render(truncate("选择要查看或修改的设置项", w)),
		"",
	}
	for _, s := range settingsSections {
		st := lipgloss.NewStyle().Width(w).Foreground(p.muted)
		if s == cur {
			st = st.Background(p.accentSoft).Foreground(p.accent).Bold(true)
		}
		lines = append(lines, st.Render(" "+sectionLabel(s)))
	}
	return padLines(lines, h)
}

// renderSettingsContent 设置页第三列：当前设置项内容 + 内嵌代理摘要。
func (m *Model) renderSettingsContent() string {
	p := m.colors()
	sec := m.state.SettingsSection
	lines := []string{lipgloss.NewStyle().Bold(true).Render(sectionLabel(sec)), ""}
	switch sec {
	case view.SettingsAccount:
		acc := m.state.Account
		lines = append(lines,
			"手机号: "+orDash(acc.Phone),
			"用户名: "+orDash(acc.Username),
			"",
			lipgloss.NewStyle().Foreground(p.muted).Render("退出登录 [X]"),
		)
	case view.SettingsAppearance:
		theme := "浅色"
		if m.state.Theme == view.ThemeDark {
			theme = "深色"
		}
		lines = append(lines, "主题: "+theme+"  [T 切换]")
	case view.SettingsNotifications:
		notif := "关闭"
		if m.state.NotificationsEnabled {
			notif = "开启"
		}
		lines = append(lines, "通知: "+notif+"  [N 切换]")
	case view.SettingsCredentials:
		// api_hash 原样显示，不做脱敏（用户确认）；日志里仍不打印凭据。
		lines = append(lines,
			"api_id: "+orDash(m.state.APIID),
			"api_hash: "+orDash(m.state.APIHash),
			"",
			lipgloss.NewStyle().Foreground(p.muted).Render("修改凭据 [C]"),
		)
	case view.SettingsAbout:
		lines = append(lines,
			"White Sail "+orDash(m.state.Version),
			lipgloss.NewStyle().Foreground(p.muted).Render("纯 Go Telegram 客户端，GUI 与 TUI 共用同一应用层。"),
		)
	}
	lines = append(lines, "")
	lines = append(lines, m.proxySummaryLines()...)
	return strings.Join(lines, "\n")
}

// proxySummaryLines 内嵌代理摘要（设置页始终展示，015）。
func (m *Model) proxySummaryLines() []string {
	p := m.colors()
	enabled := "off"
	if m.state.ProxyEnabled {
		enabled = "on"
	}
	lines := []string{"网络代理: " + enabled + "  [← →]"}
	if len(m.state.Proxies) == 0 {
		lines = append(lines, "  暂无代理配置")
	}
	for _, row := range m.state.Proxies {
		lines = append(lines, "  "+proxyRowLine(row, false))
	}
	lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render("  配置 [G]"))
	return lines
}

// proxyRowLine 单条代理摘要：`(x) addr:port [type] ✎`（TUI 单选用 ( )/(x)，见 008 §4.4）。
func proxyRowLine(row view.ProxyRow, cursor bool) string {
	mark := "( )"
	if row.Selected {
		mark = "(x)"
	}
	line := "  " + mark + " " + row.Addr + ":" + row.Port
	if row.Type != "" {
		line += " [" + row.Type + "]"
	}
	line += " ✎"
	return line
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// selectedChat 返回当前选中的会话行。
func (m *Model) selectedChat() *view.ChatRow {
	for i := range m.state.Chats {
		if m.state.Chats[i].ID == m.state.SelectedChatID {
			return &m.state.Chats[i]
		}
	}
	return nil
}

// renderConversation 渲染内容列：会话头（013：头像+标题+连接状态+「···」）+ 消息视口 + 输入框。
func (m *Model) renderConversation() string {
	p := m.colors()
	w := m.layout().contentW - 2
	chat := m.selectedChat()
	title, initial, color := "消息", "?", uint32(0)
	meta := ""
	if chat != nil {
		title, initial, color = chat.Title, chat.Initial, chat.AvatarColor
		kind := "私聊"
		if chat.IsGroup {
			kind = "群组"
		}
		meta = kind
		if chat.UnreadCount > 0 {
			meta += fmt.Sprintf(" · 未读 %d", chat.UnreadCount)
		}
		if chat.Muted {
			meta += " · 已静音"
		}
		if chat.Pinned {
			meta += " · 已置顶"
		}
	}
	av := lipgloss.NewStyle().Background(avatarColor(color)).Foreground(p.white).Bold(true).
		Render(fitRunes(" "+truncate(initial, 1)+" ", 3))
	right := m.connectionLabel() + "  " + lipgloss.NewStyle().Foreground(p.muted).Render("···  [i]")
	titleW := w - 4 - dispW(right)
	if titleW < 4 {
		titleW = 4
	}
	shortTitle := truncateW(title, titleW)
	head1 := av + " " + lipgloss.NewStyle().Bold(true).Render(shortTitle) +
		strings.Repeat(" ", max(0, w-4-dispW(shortTitle)-dispW(right))) + right
	head2 := "    " + lipgloss.NewStyle().Foreground(p.muted).Render(meta)
	sep := lipgloss.NewStyle().Foreground(p.border).Render(strings.Repeat("─", w))
	input := m.inputView(&m.message, m.focus == focusMessages)
	return head1 + "\n" + head2 + "\n" + sep + "\n" + m.messages.View() + "\n" + sep + "\n" + input
}

// renderChatInfo 会话信息面板（011 第四列 / 窄屏覆盖，元数据only）。
func (m *Model) renderChatInfo() string {
	p := m.colors()
	lm := m.layout()
	w := infoW - 2
	if lm.infoOverlay {
		w = lm.contentW - 2
	}
	chat := m.selectedChat()
	if chat == nil {
		return padLines([]string{lipgloss.NewStyle().Foreground(p.muted).Render("未选择会话")}, m.height-footerLines)
	}
	kind := "私聊"
	if chat.IsGroup {
		kind = "群组"
	}
	muted := "关"
	if chat.Muted {
		muted = "开"
	}
	av := lipgloss.NewStyle().Background(avatarColor(chat.AvatarColor)).Foreground(p.white).Bold(true)
	center := lipgloss.NewStyle().Width(w).Align(lipgloss.Center)
	lines := []string{
		"",
		center.Render(av.Render(fitRunes(" "+truncate(chat.Initial, 1)+" ", 3))),
		center.Render(lipgloss.NewStyle().Bold(true).Render(truncate(chat.Title, w-2))),
		center.Render(lipgloss.NewStyle().Foreground(p.muted).Render(kind)),
		lipgloss.NewStyle().Foreground(p.border).Render(strings.Repeat("─", w)),
		"类型    " + kind,
		"未读    " + strconv.Itoa(chat.UnreadCount),
		"免打扰  " + muted,
		"",
		lipgloss.NewStyle().Foreground(p.muted).Render("仅展示会话元数据，"),
		lipgloss.NewStyle().Foreground(p.muted).Render("不读取消息内容。"),
		"",
		lipgloss.NewStyle().Foreground(p.muted).Render("[i / Esc] 关闭"),
	}
	return padLines(lines, m.height-footerLines)
}
