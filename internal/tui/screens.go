package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/idealisan/white-sail/internal/view"
)

// renderCredentials 首次启动凭据引导页。
// api_hash 原样显示，不做脱敏（用户确认不需要脱敏）；日志里仍不打印凭据。
func (m *Model) renderCredentials() string {
	p := m.colors()
	hint := ""
	if m.hashHint != "" {
		hint = lipgloss.NewStyle().Foreground(p.muted).Render("已保存 api_hash: " + m.hashHint + "（重新输入以修改）")
	}
	return m.renderCard(
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("首次启动 · Telegram 凭据"),
		"",
		m.inputView(&m.apiID, m.activeInput() == &m.apiID),
		m.inputView(&m.apiHash, m.activeInput() == &m.apiHash),
		hint,
		"",
		lipgloss.NewStyle().Foreground(p.muted).Render("凭据只保存在本地 SQLite，不会上传（AC-11）"),
		lipgloss.NewStyle().Foreground(p.accent).Render("G 网络代理（可选）"),
	)
}

// renderLogin 登录页（009：按实际上报渠道展示提示与等待秒数）。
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
	var input, extra string
	switch m.state.LoginStep {
	case view.LoginCode:
		input = m.inputView(&m.code, m.activeInput() == &m.code)
		hint := m.state.CodeHint
		if hint == "" {
			hint = "验证码已发送，请查看你的 Telegram 客户端或短信。"
		}
		extra = lipgloss.NewStyle().Foreground(p.muted).Render(hint)
		if m.state.CodeSentTo != "" {
			extra += "\n" + lipgloss.NewStyle().Foreground(p.muted).Render("发送至: "+m.state.CodeSentTo)
		}
		if m.state.CodeTimeout > 0 {
			extra += "\n" + lipgloss.NewStyle().Foreground(p.muted).Render(
				"请在 "+strconv.Itoa(m.state.CodeTimeout)+" 秒内输入验证码")
		}
	case view.LoginTwoFactor:
		input = m.inputView(&m.password, m.activeInput() == &m.password)
	default:
		input = m.inputView(&m.phone, m.activeInput() == &m.phone)
	}
	return m.renderCard(
		lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("登录 · "+strings.Join(steps, "  →  ")),
		"",
		input,
		extra,
		lipgloss.NewStyle().Foreground(p.accent).Render("G 网络代理（可选）"),
	)
}

// renderProxyPanel 独立代理面板（登录前 / 登录后共用，008 §4.4、015）。
func (m *Model) renderProxyPanel() string {
	p := m.colors()
	title := lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("网络代理")
	if m.proxyEdit {
		return m.renderProxyEdit(title)
	}
	enabled := "[off]"
	if m.state.ProxyEnabled {
		enabled = "[on]"
	}
	lines := []string{
		title,
		"",
		"启用代理: " + enabled + "   (← → 切换)",
		"",
	}
	if len(m.state.Proxies) == 0 {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.muted).Render("  暂无代理配置"))
	}
	for i, row := range m.state.Proxies {
		line := proxyRowLine(row, false)
		if i == m.proxyCursor {
			line = lipgloss.NewStyle().Background(p.hoverBg).Foreground(p.accent).Bold(true).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", lipgloss.NewStyle().Foreground(p.accent).Render("A 添加代理"))
	return m.renderCard(lines...)
}

// renderProxyEdit 代理编辑表单（015：类型单选、地址+端口同行、各字段独立行、
// 校验错误显示在字段下方、底部按钮 测试连接/删除/保存）。
func (m *Model) renderProxyEdit(title string) string {
	p := m.colors()
	name := "新建代理"
	if m.proxyEditID != "" {
		name = "编辑代理"
	}
	// 类型单选行
	var typeSegs []string
	for i, t := range proxyTypes {
		mark := "( )"
		if i == m.proxyType {
			mark = "(x)"
		}
		seg := mark + " " + t
		if i == m.proxyType {
			seg = lipgloss.NewStyle().Foreground(p.accent).Bold(true).Render(seg)
		}
		typeSegs = append(typeSegs, seg)
	}
	typeRow := lipgloss.NewStyle().Foreground(p.muted).Render("类型: ") + strings.Join(typeSegs, "  ") +
		lipgloss.NewStyle().Foreground(p.muted).Render("   (← → 切换)")

	active := m.activeInput()
	addrRow := lipgloss.NewStyle().Foreground(p.muted).Render("地址: ") +
		m.inputView(&m.proxyAddr, active == &m.proxyAddr) + "  " +
		lipgloss.NewStyle().Foreground(p.muted).Render("端口: ") +
		m.inputView(&m.proxyPort, active == &m.proxyPort)
	userRow := lipgloss.NewStyle().Foreground(p.muted).Render("用户: ") +
		m.inputView(&m.proxyUser, active == &m.proxyUser)
	passRow := lipgloss.NewStyle().Foreground(p.muted).Render("密码: ") +
		m.inputView(&m.proxyPass, active == &m.proxyPass)

	lines := []string{
		title + " · " + name,
		"",
		typeRow,
		addrRow,
		userRow,
		passRow,
	}
	if m.proxyErr != "" {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.error).Render("! "+m.proxyErr))
	}
	if r := m.proxyTestLine(); r != "" {
		lines = append(lines, r)
	}
	lines = append(lines, "",
		lipgloss.NewStyle().Foreground(p.muted).Render("[T 测试连接]  [D 删除]  [Enter 保存]"))
	return m.renderCard(lines...)
}

// proxyTestLine 渲染「测试连接」结果（State.ProxyTest，015 AC-52）。
func (m *Model) proxyTestLine() string {
	p := m.colors()
	r := m.state.ProxyTest
	if r == nil {
		return ""
	}
	switch r.Status {
	case view.ProxyTestRunning:
		return lipgloss.NewStyle().Foreground(p.warn).Render("测试中…")
	case view.ProxyTestOK:
		return lipgloss.NewStyle().Foreground(p.ok).Render("连接成功 · " + strconv.FormatInt(r.LatencyMs, 10) + " ms")
	case view.ProxyTestFail:
		return lipgloss.NewStyle().Foreground(p.error).Render("连接失败: " + r.Reason)
	}
	return ""
}
