package app

import (
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/view"
)

// proxyRows 把设置中的代理列表转换为只含摘要的视图行，密码不进入 State。
func proxyRows(settings domain.Settings) []view.ProxyRow {
	rows := make([]view.ProxyRow, 0, len(settings.ProxyList))
	for _, entry := range settings.ProxyList {
		rows = append(rows, view.ProxyRow{
			ID: entry.ID, Type: entry.Type, Addr: entry.Addr, Port: entry.Port, Selected: entry.Selected,
		})
	}
	return rows
}

// refreshProxyState 把代理设置投影到视图状态；编辑草稿保持不变。
func (a *App) refreshProxyState(message string) {
	settings := a.settings
	rows := proxyRows(settings)
	a.setState(func(snapshot *view.State) {
		snapshot.ProxyEnabled = settings.ProxyEnabled
		snapshot.Proxies = rows
		if message != "" {
			snapshot.Error = message
		}
	})
}

// saveSettings 持久化设置并关闭已有客户端，使下一次连接使用最新代理配置。
func (a *App) saveSettings(settings domain.Settings, action string) bool {
	if err := a.st.SaveSettings(settings); err != nil {
		a.fail(action, err, "保存代理设置失败")
		return false
	}
	a.mu.Lock()
	a.settings = settings
	a.mu.Unlock()
	if err := a.closeClient(); err != nil {
		slog.Warn("close client after proxy change", "action", action, "err", err)
	}
	return true
}

// OnProxyOpen 打开代理面板，保留当前列表，不进入编辑表单。
func (a *App) OnProxyOpen() {
	a.setState(func(snapshot *view.State) {
		snapshot.ProxyPanel = true
		snapshot.ProxyEditing = nil
		snapshot.Error = ""
	})
}

// OnProxyEnabled 切换代理总开关（AC-19 ~ AC-22）。
func (a *App) OnProxyEnabled(enabled bool) {
	settings := a.settings
	settings.ProxyEnabled = enabled
	if !a.saveSettings(settings, "app.proxy_enabled") {
		return
	}
	attrs := append([]any{"action", "app.proxy_enabled", "resolver", proxyResolverLabel(settings)},
		proxyLogAttrs(settings)...)
	slog.Info("proxy switch changed", attrs...)
	a.refreshProxyState("代理设置已保存，重新连接后生效")
}

// OnProxySelected 单选标记要使用的代理条目。
func (a *App) OnProxySelected(id string) {
	settings := a.settings
	found := false
	for i := range settings.ProxyList {
		if settings.ProxyList[i].ID == id {
			settings.ProxyList[i].Selected = true
			found = true
		} else {
			settings.ProxyList[i].Selected = false
		}
	}
	if !found {
		a.setError("代理条目不存在")
		return
	}
	if !a.saveSettings(settings, "app.proxy_selected") {
		return
	}
	a.refreshProxyState("代理设置已保存，重新连接后生效")
}

// OnAddProxy 打开新增代理的编辑表单。
func (a *App) OnAddProxy() {
	a.setState(func(snapshot *view.State) {
		snapshot.ProxyEditing = &view.ProxyEdit{Type: "socks5", IsNew: true}
		snapshot.ProxyPanel = true
		snapshot.Error = ""
	})
}

// OnEditProxy 打开已有代理的编辑表单。密码不回显。
func (a *App) OnEditProxy(id string) {
	for _, entry := range a.settings.ProxyList {
		if entry.ID != id {
			continue
		}
		a.setState(func(snapshot *view.State) {
			snapshot.ProxyEditing = &view.ProxyEdit{ID: entry.ID, Type: entry.Type, Addr: entry.Addr, Port: entry.Port, User: entry.User}
			snapshot.ProxyPanel = true
			snapshot.Error = ""
		})
		return
	}
	a.setError("代理条目不存在")
}

// OnDeleteProxy 删除代理条目；若删除的是选中项，则自动选中第一条。
func (a *App) OnDeleteProxy(id string) {
	settings := a.settings
	list := make([]domain.ProxyEntry, 0, len(settings.ProxyList))
	removedSelected := false
	for _, entry := range settings.ProxyList {
		if entry.ID == id {
			removedSelected = entry.Selected
			continue
		}
		list = append(list, entry)
	}
	if len(list) == len(settings.ProxyList) {
		a.setError("代理条目不存在")
		return
	}
	if removedSelected && len(list) > 0 {
		list[0].Selected = true
	}
	settings.ProxyList = list
	if !a.saveSettings(settings, "app.proxy_delete") {
		return
	}
	a.setState(func(snapshot *view.State) { snapshot.ProxyEditing = nil; snapshot.ProxyPanel = false })
	a.refreshProxyState("代理已删除")
}

// OnSaveProxy 校验并保存一条代理；id 为空表示新增（AC-19 ~ AC-22）。
// pass 来自视图本地草稿，只写入 SQLite，不进入 State，也不写入日志。
func (a *App) OnSaveProxy(id, proxyType, addr, port, user, pass string) {
	start := time.Now()
	proxyType = strings.ToLower(strings.TrimSpace(proxyType))
	addr = strings.TrimSpace(addr)
	port = strings.TrimSpace(port)
	user = strings.TrimSpace(user)
	pass = strings.TrimSpace(pass)

	if proxyType != "socks5" && proxyType != "http" {
		a.setError("不支持的代理类型，请选择 SOCKS5 或 HTTP")
		return
	}
	if addr == "" || port == "" {
		a.setError("请填写代理地址与端口")
		return
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		a.setError("端口必须是 1 到 65535 之间的数字")
		return
	}

	settings := a.settings
	entry := domain.ProxyEntry{
		Type: proxyType, Addr: addr, Port: port, User: user, Pass: pass,
	}
	if id == "" {
		entry.ID = strconv.FormatInt(time.Now().UnixNano(), 10)
		entry.Selected = len(settings.ProxyList) == 0
		settings.ProxyList = append(settings.ProxyList, entry)
	} else {
		found := false
		for i := range settings.ProxyList {
			if settings.ProxyList[i].ID != id {
				continue
			}
			// 编辑已有代理时密码框留空表示"不修改"，沿用原密码；
			// 否则保存空密码会静默清空原代理认证（审计报告 D1）。
			if entry.Pass == "" {
				entry.Pass = settings.ProxyList[i].Pass
			}
			entry.ID = id
			entry.Selected = settings.ProxyList[i].Selected
			settings.ProxyList[i] = entry
			found = true
			break
		}
		if !found {
			a.setError("代理条目不存在")
			return
		}
	}
	if !a.saveSettings(settings, "app.proxy_save") {
		return
	}
	attrs := append([]any{"action", "app.proxy_save", "resolver", proxyResolverLabel(settings),
		"duration_ms", time.Since(start).Milliseconds()}, proxyLogAttrs(settings)...)
	slog.Info("proxy entry saved", attrs...)
	a.setState(func(snapshot *view.State) { snapshot.ProxyEditing = nil; snapshot.ProxyPanel = false })
	a.refreshProxyState("代理设置已保存")
}

// OnProxyCancelEdit 放弃当前编辑，返回代理列表但不关闭面板。
func (a *App) OnProxyCancelEdit() {
	a.setState(func(snapshot *view.State) {
		snapshot.ProxyEditing = nil
		snapshot.Error = ""
	})
}

// OnProxyClose 关闭代理面板，不写入任何修改。
func (a *App) OnProxyClose() {
	a.setState(func(snapshot *view.State) {
		snapshot.ProxyPanel = false
		snapshot.ProxyEditing = nil
		snapshot.Error = ""
	})
}

// proxyTestTarget 是测试目标，测试中可替换为本地监听地址。
var proxyTestTarget = telegram.TestTarget

// OnTestProxy 用表单草稿中的代理测试到 Telegram 服务器的连通性（015 AC-52）。
// pass 只来自视图本地草稿，绝不写入 State 结果字段与日志。
func (a *App) OnTestProxy(proxyType, addr, port, user, pass string) {
	proxyType = strings.ToLower(strings.TrimSpace(proxyType))
	addr = strings.TrimSpace(addr)
	port = strings.TrimSpace(port)
	if proxyType != "socks5" && proxyType != "http" || addr == "" || port == "" {
		a.setState(func(s *view.State) {
			s.ProxyTest = &view.ProxyTestResult{Status: view.ProxyTestFail, Reason: "other"}
		})
		return
	}
	a.setState(func(s *view.State) {
		s.ProxyTest = &view.ProxyTestResult{Status: view.ProxyTestRunning}
	})
	slog.Info("proxy test started", "action", "app.proxy_test", "proxy_type", proxyType, "addr_len", len(addr))
	go func() {
		latency, reason, err := telegram.TestThroughProxy(telegram.ProxyOptions{
			Type: proxyType, Addr: net.JoinHostPort(addr, port), User: user, Pass: pass,
		}, proxyTestTarget, 10*time.Second)
		status := view.ProxyTestOK
		if err != nil {
			status = view.ProxyTestFail
			slog.Warn("proxy test finished", "action", "app.proxy_test", "result", "fail", "reason", reason)
		} else {
			slog.Info("proxy test finished", "action", "app.proxy_test", "result", "ok", "latency_bucket", latencyBucket(latency))
		}
		a.setState(func(s *view.State) {
			s.ProxyTest = &view.ProxyTestResult{Status: status, LatencyMs: latency.Milliseconds(), Reason: reason}
		})
	}()
}

// latencyBucket 把延迟归纳成档次用于日志（不记精确值）。
func latencyBucket(d time.Duration) string {
	switch ms := d.Milliseconds(); {
	case ms < 1000:
		return "<1s"
	case ms < 3000:
		return "1-3s"
	default:
		return ">3s"
	}
}
