package ui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// 代理 UI 已组件化（docs/019 §5 第 5 步）：真正的渲染在 internal/ui/components/proxy.go
// （ProxyPanel / ProxySection / ProxyListView / ProxyListItem / ProxyEditForm 等纯函数组件），
// 本文件的方法保留为薄包装器，签名与像素行为不变，事件与日志仍在这里接线。

// globeSVG 是代理入口按钮的地球图标（圆 + 赤道 + 经线椭圆）。
var globeSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>`))

// proxyButton 是凭据页 / 登录页的代理入口按钮（015：打开共享控件的自适应面板）。
func (a *App) proxyButton(c *ui.Context) {
	t := c.Theme()
	button := ui.Box(c).Padding(6, 10).Radius(8).Border(1, t.Border).
		Cursor(ui.CursorPointer).Label("代理")
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, globeSVG).Size(16, 16).TextColor(t.TextMuted)
			ui.Text(c, "代理").FontSize(12).TextColor(t.Text)
		})
	})
	if button.Clicked() {
		logAction("proxy_open")
		a.handler.OnProxyOpen()
	}
}

// proxyPanel 薄包装：登录前 / 登录后共用的独立代理面板（015 AC-44/AC-50），
// 委托给 components.ProxyPanel。
func (a *App) proxyPanel(c *ui.Context) {
	components.ProxyPanel(c, components.ProxyPanelProps{
		Error: a.state.Error,
		OnClose: func() {
			logAction("proxy_close")
			a.handler.OnProxyClose()
		},
		Section: a.proxySectionProps(),
	})
}

// proxySection 薄包装：代理 UI 的唯一入口（015 AC-44），登录前面板与
// 设置 → 网络代理第三列都渲染它，委托给 components.ProxySection。
func (a *App) proxySection(c *ui.Context) {
	components.ProxySection(c, a.proxySectionProps())
}

// proxyListView 薄包装：列表视图（总开关 + 代理行 + 空状态 + 添加按钮）。
func (a *App) proxyListView(c *ui.Context) {
	components.ProxyListView(c, a.proxySectionProps().List)
}

// proxyRow 薄包装：代理行（015 AC-45/AC-46），委托给 components.ProxyListItem。
func (a *App) proxyRow(c *ui.Context, proxyEntry ProxyRow) {
	components.ProxyListItem(c, components.ProxyListItemProps{
		Entry: proxyEntry,
		OnSelect: func() {
			logAction("proxy_select", "proxy_id", proxyEntry.ID)
			a.handler.OnProxySelected(proxyEntry.ID)
		},
		OnEdit: func() {
			logAction("proxy_edit_open", "proxy_id", proxyEntry.ID)
			a.handler.OnEditProxy(proxyEntry.ID)
		},
	})
}

// proxyEditForm 薄包装：编辑视图（015 AC-47/AC-48/AC-49/AC-52），委托给 components.ProxyEditForm。
func (a *App) proxyEditForm(c *ui.Context) {
	props := a.proxySectionProps()
	props.Edit.Edit = a.state.ProxyEditing
	components.ProxyEditForm(c, props.Edit)
}

// proxyTestResult 薄包装：「测试连接」结果行内展示（015 AC-52）。
func (a *App) proxyTestResult(c *ui.Context) {
	components.ProxyTestResult(c, a.state.ProxyTest)
}

// proxyDeleteButton 薄包装：底部按钮行的删除按钮（二次确认，015 8.4）。
func (a *App) proxyDeleteButton(c *ui.Context, id string) {
	props := a.proxySectionProps()
	components.ProxyDeleteButton(c, components.ProxyDeleteButtonProps{
		ID:       id,
		Armed:    props.Edit.DeleteArmed,
		OnDelete: props.Edit.OnDelete,
		OnArm:    props.Edit.OnArmDelete,
	})
}

// proxyRadio 薄包装：圆形单选标记。
func proxyRadio(c *ui.Context, selected bool) {
	components.ProxyRadio(c, selected)
}

// proxyDraftErrs 薄包装：校验编辑草稿（015 AC-48）。
func proxyDraftErrs(addr, port string) (addrErr, portErr string) {
	return components.ProxyDraftErrs(addr, port)
}

// proxyTestReasonText 薄包装：失败原因档次翻译成展示文案。
func proxyTestReasonText(reason string) string {
	return components.ProxyTestReasonText(reason)
}

// proxySectionProps 把当前 State + 视图草稿 + 事件回调集中接线成组件 props（019 §8：
// 组件不依赖 *App，草稿以指针形式传入）。代理密码只存在于草稿指针指向的字段，
// 绝不复制到 State、props 值或日志。
func (a *App) proxySectionProps() components.ProxySectionProps {
	armed := !a.d.proxyDeleteArmedAt.IsZero() && time.Since(a.d.proxyDeleteArmedAt) < 3*time.Second
	draft := &components.ProxyDraft{
		Type: &a.d.proxyType,
		Addr: &a.d.proxyAddr,
		Port: &a.d.proxyPort,
		User: &a.d.proxyUser,
		Pass: &a.d.proxyPass,
	}
	return components.ProxySectionProps{
		Editing: a.state.ProxyEditing,
		List: components.ProxyListViewProps{
			Proxies: a.state.Proxies,
			Enabled: &a.d.proxyEnabled,
			OnEnabled: func(enabled bool) {
				logAction("proxy_enabled", "enabled", enabled)
				a.handler.OnProxyEnabled(enabled)
			},
			OnSelect: func(id string) {
				logAction("proxy_select", "proxy_id", id)
				a.handler.OnProxySelected(id)
			},
			OnEdit: func(id string) {
				logAction("proxy_edit_open", "proxy_id", id)
				a.handler.OnEditProxy(id)
			},
			OnAdd: func() {
				logAction("proxy_add")
				a.handler.OnAddProxy()
			},
		},
		Edit: components.ProxyEditFormProps{
			Error:       a.state.Error,
			Test:        a.state.ProxyTest,
			Draft:       draft,
			DeleteArmed: armed,
			OnCancel: func() {
				logAction("proxy_cancel")
				a.handler.OnProxyCancelEdit()
			},
			OnTypeChange: func(proxyType string) {
				logAction("proxy_type_change", "type", proxyType)
			},
			OnTest: func(proxyType, addr, port, user, pass string) {
				// 密码只从草稿传递，绝不写入日志。
				logAction("proxy_test", "proxy_type", proxyType)
				a.handler.OnTestProxy(proxyType, addr, port, user, pass)
			},
			OnSave: func(id, proxyType, addr, port, user, pass string) {
				// 代理密码绝不写入日志。
				logAction("proxy_save", "proxy_type", proxyType)
				a.handler.OnSaveProxy(id, proxyType, addr, port, user, pass)
			},
			OnDelete: func(id string) {
				logAction("proxy_delete", "proxy_id", id)
				a.d.proxyDeleteArmedAt = time.Time{}
				a.handler.OnDeleteProxy(id)
			},
			OnArmDelete: func() {
				a.d.proxyDeleteArmedAt = time.Now()
			},
		},
	}
}
