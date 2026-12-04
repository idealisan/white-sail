package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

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

// proxyPanel 是登录前 / 登录后共用的独立代理面板（015 AC-44/AC-50）：
// 宽度 min(520, 窗口宽-32)，高度不超过窗口高-64，内容可滚动，
// 内部渲染与设置页完全一致的 proxySection。
func (a *App) proxyPanel(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 800
	}
	pw := float32(520)
	if w-32 < pw {
		pw = w - 32
	}
	if pw < 300 {
		pw = 300
	}
	ui.Row(c).Fill().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c).Width(pw).MaxHeight(h-64).Padding(28, 32).Gap(12).
			Background(t.Surface).Radius(12).Border(1, t.Border).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "网络代理").FontSize(20).FontWeight(600).TextColor(t.Text)
				ui.Spacer(c).Grow(1)
				if ui.Button(c, "关闭").Clicked() {
					logAction("proxy_close")
					a.handler.OnProxyClose()
				}
			})
			if a.state.Error != "" {
				ui.Text(c, a.state.Error).FontSize(13).TextColor(t.Danger)
			}
			ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
				ui.Column(c).Fill().Gap(12).Children(func() {
					a.proxySection(c)
				})
			})
		})
	})
}

// proxySection 是代理 UI 的唯一实现（015 AC-44）：登录前面板与
// 设置 → 网络代理第三列都渲染它。ProxyEditing 非空时为编辑视图，否则列表视图。
func (a *App) proxySection(c *ui.Context) {
	if a.state.ProxyEditing != nil {
		a.proxyEditForm(c)
		return
	}
	a.proxyListView(c)
}

// proxyListView 列表视图：总开关行 + 代理行（真单选 + 编辑按钮）+ 空状态 + 添加按钮。
func (a *App) proxyListView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(12).Padding(10, 14).Radius(8).
		Background(t.Surface).Children(func() {
		enabledSwitch := ui.Switch(c, &a.d.proxyEnabled).Label("启用代理")
		if enabledSwitch.Changed() {
			enabled := a.d.proxyEnabled
			logAction("proxy_enabled", "enabled", enabled)
			a.handler.OnProxyEnabled(enabled)
		}
		ui.Text(c, "所有 Telegram 流量将经过所选代理").FontSize(12).TextColor(t.TextMuted)
	})

	if len(a.state.Proxies) == 0 {
		ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(24, 0).Children(func() {
			ui.Text(c, "还没有代理配置").FontSize(14).TextColor(t.Text)
			ui.Text(c, "添加一个 SOCKS5 或 HTTP 代理").FontSize(12).TextColor(t.TextMuted)
		})
	}
	for _, proxyEntry := range a.state.Proxies {
		a.proxyRow(c, proxyEntry)
	}
	ui.Row(c).Margin(4, 0, 0, 0).Children(func() {
		if ui.PrimaryButton(c, "添加代理").Width(140).Clicked() {
			logAction("proxy_add")
			a.handler.OnAddProxy()
		}
	})
}

// proxyRow 代理行（015 AC-45/AC-46）：左侧圆形单选标记，中间地址+类型徽标，
// 右侧编辑按钮。点行身只触发 OnProxySelected，点编辑按钮才触发 OnEditProxy。
// 选中行：淡色底 + 填充 radio（2026-12-04 用户反馈：去掉左侧 Accent 竖条）。
func (a *App) proxyRow(c *ui.Context, proxyEntry ProxyRow) {
	t := c.Theme()
	row := ui.Row(c).Height(56).Padding(0, 12).Gap(10).AlignItems(ui.Center).
		Radius(8).Cursor(ui.CursorPointer).Label("代理 " + proxyEntry.Addr + ":" + proxyEntry.Port)
	if proxyEntry.Selected {
		row.Background(t.SurfaceHover)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	edited := false
	row.Children(func() {
		proxyRadio(c, proxyEntry.Selected)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, proxyEntry.Addr+":"+proxyEntry.Port).FontSize(13).TextColor(t.Text)
			typ := strings.ToUpper(proxyEntry.Type)
			if typ == "" {
				typ = "SOCKS5"
			}
			// 小胶囊徽标：只包裹文本宽度，不随列拉伸（AC-45 / 8.5）；
			// 底色用 Background，选中行（SurfaceHover 底）上也能区分。
			ui.Box(c).Padding(2, 8).Radius(8).Background(t.Background).AlignSelf(ui.Start).
				Label("类型徽标 " + typ).Children(func() {
				ui.Text(c, typ).FontSize(10).TextColor(t.TextMuted)
			})
		})
		editBtn := ui.Box(c).Size(28, 28).Shrink(0).Radius(6).Cursor(ui.CursorPointer).
			AlignItems(ui.Center).Justify(ui.Center).
			Label("编辑代理 " + proxyEntry.Addr + ":" + proxyEntry.Port).Tooltip("编辑")
		if editBtn.Hovered() {
			editBtn.Background(t.SurfaceHover)
		}
		editBtn.Children(func() {
			ui.Icon(c, editPencilSVG).Size(14, 14).TextColor(t.TextMuted)
		})
		if editBtn.Clicked() {
			edited = true
			logAction("proxy_edit_open", "proxy_id", proxyEntry.ID)
			a.handler.OnEditProxy(proxyEntry.ID)
		}
	})
	if edited {
		return
	}
	if row.Clicked() {
		logAction("proxy_select", "proxy_id", proxyEntry.ID)
		a.handler.OnProxySelected(proxyEntry.ID)
	}
}

// proxyRadio 画圆形单选标记：未选中是空心圆，选中是 Accent 圆环 + 实心点。
func proxyRadio(c *ui.Context, selected bool) {
	t := c.Theme()
	ringColor := t.Border
	if selected {
		ringColor = t.Accent
	}
	ring := ui.Box(c).Size(20, 20).Shrink(0).Radius(10).Border(1.5, ringColor).
		AlignItems(ui.Center).Justify(ui.Center)
	if selected {
		ring.Children(func() {
			ui.Box(c).Size(10, 10).Radius(5).Background(t.Accent)
		})
	}
}

// 编辑按钮的铅笔图标。
var editPencilSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/></svg>`))

// proxyDraftErrs 校验编辑草稿（015 AC-48）：地址非空，端口为 1–65535 整数。
func proxyDraftErrs(addr, port string) (addrErr, portErr string) {
	if strings.TrimSpace(addr) == "" {
		addrErr = "请输入代理地址"
	}
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || n < 1 || n > 65535 {
		portErr = "端口应为 1–65535 的数字"
	}
	return
}

// proxyEditForm 编辑视图（015 AC-47/AC-48/AC-49/AC-52）：返回箭头 + 标题 + 删除，
// 地址+端口同一行，用户名、密码各占一行整宽；行内校验错误；底部 测试连接/取消/保存。
func (a *App) proxyEditForm(c *ui.Context) {
	t := c.Theme()
	edit := a.state.ProxyEditing
	title := "编辑代理"
	if edit.IsNew {
		title = "新增代理"
	}

	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		back := ui.Box(c).Size(28, 28).Shrink(0).Cursor(ui.CursorPointer).Radius(6).
			AlignItems(ui.Center).Justify(ui.Center).Label("返回代理列表").Tooltip("返回")
		if back.Hovered() {
			back.Background(t.SurfaceHover)
		}
		back.Children(func() {
			ui.Icon(c, backArrowSVG).Size(16, 16).TextColor(t.Accent)
		})
		if back.Clicked() {
			logAction("proxy_cancel")
			a.handler.OnProxyCancelEdit()
		}
		ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
		ui.Spacer(c).Grow(1)
	})

	if a.state.Error != "" {
		ui.Text(c, a.state.Error).FontSize(13).TextColor(t.Danger)
	}

	// 代理类型用 radio 单选（2026-12-04 用户要求，替代 Segmented 分段控件）。
	typeChanged := false
	ui.RadioGroup(c, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "类型").FontSize(12).TextColor(t.TextMuted)
			if ui.Radio(c, &a.d.proxyType, "socks5", "SOCKS5").Changed() {
				typeChanged = true
			}
			if ui.Radio(c, &a.d.proxyType, "http", "HTTP").Changed() {
				typeChanged = true
			}
		})
	})
	if typeChanged {
		logAction("proxy_type_change", "type", a.d.proxyType)
	}

	addrErr, portErr := proxyDraftErrs(a.d.proxyAddr, a.d.proxyPort)

	// 地址 + 端口同一行：地址 Grow，端口固定 90。
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, "地址").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, &a.d.proxyAddr).Placeholder("127.0.0.1").Padding(8, 10).Label("代理地址")
			if addrErr != "" {
				ui.Text(c, addrErr).FontSize(11).TextColor(t.Danger)
			}
		})
		ui.Column(c).Width(90).Gap(4).Children(func() {
			ui.Text(c, "端口").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, &a.d.proxyPort).Placeholder("10808").Padding(8, 10).Label("代理端口")
			if portErr != "" {
				ui.Text(c, portErr).FontSize(11).TextColor(t.Danger)
			}
		})
	})
	// 用户名、密码各占一行整宽（015 8.7）。
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, "用户名").FontSize(12).TextColor(t.TextMuted)
		ui.TextInput(c, &a.d.proxyUser).Placeholder("可选").Padding(8, 10).Label("代理用户名")
	})
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, "密码").FontSize(12).TextColor(t.TextMuted)
		ui.TextInput(c, &a.d.proxyPass).Placeholder("可选").Password().Padding(8, 10).Label("代理密码")
	})

	invalid := addrErr != "" || portErr != ""
	testing := a.state.ProxyTest != nil && a.state.ProxyTest.Status == ProxyTestRunning

	ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(8, 0, 0, 0).Children(func() {
		testBtn := ui.Button(c, "测试连接").Label("测试连接").Tooltip("经该代理测试到 Telegram 服务器的连接")
		if invalid || testing {
			testBtn.Disabled(true)
		}
		if testBtn.Clicked() {
			// 密码只从草稿传递，绝不写入日志。
			logAction("proxy_test", "proxy_type", a.d.proxyTypeOrDefault())
			a.handler.OnTestProxy(a.d.proxyTypeOrDefault(), a.d.proxyAddr, a.d.proxyPort, a.d.proxyUser, a.d.proxyPass)
		}
		a.proxyTestResult(c)
		ui.Spacer(c).Grow(1)
		// 删除按钮放在底部按钮行、取消的左边（2026-12-04 用户要求，不再放标题行）。
		if !edit.IsNew {
			a.proxyDeleteButton(c, edit.ID)
		}
		if ui.Button(c, "取消").Clicked() {
			logAction("proxy_cancel")
			a.handler.OnProxyCancelEdit()
		}
		save := ui.PrimaryButton(c, "保存").Label("保存").Tooltip("保存")
		if invalid {
			save.Disabled(true)
		}
		if save.Clicked() {
			proxyID := ""
			if edit != nil {
				proxyID = edit.ID
			}
			// 代理密码绝不写入日志。
			logAction("proxy_save", "proxy_type", a.d.proxyTypeOrDefault())
			a.handler.OnSaveProxy(proxyID, a.d.proxyTypeOrDefault(), a.d.proxyAddr, a.d.proxyPort, a.d.proxyUser, a.d.proxyPass)
		}
	})
}

// proxyTestResult 在「测试连接」按钮旁行内显示结果（015 AC-52）。
func (a *App) proxyTestResult(c *ui.Context) {
	t := c.Theme()
	res := a.state.ProxyTest
	if res == nil {
		return
	}
	switch res.Status {
	case ProxyTestRunning:
		ui.Text(c, "测试中…").FontSize(12).TextColor(t.TextMuted)
	case ProxyTestOK:
		ui.Text(c, "连接成功，延迟 "+strconv.FormatInt(res.LatencyMs, 10)+" ms").
			FontSize(12).TextColor(t.Success)
	case ProxyTestFail:
		ui.Text(c, "连接失败："+proxyTestReasonText(res.Reason)).FontSize(12).TextColor(t.Danger)
	}
}

// proxyTestReasonText 把失败原因档次翻译成展示文案（不含原始报文）。
func proxyTestReasonText(reason string) string {
	switch reason {
	case "timeout":
		return "超时"
	case "refused":
		return "连接被拒绝"
	case "auth":
		return "代理认证失败"
	case "handshake":
		return "TLS 握手失败"
	default:
		return "其他错误"
	}
}

// proxyDeleteButton 删除按钮：危险色，第一次点击变为「确认删除？」，3 秒内再点才真删（015 8.4）。
func (a *App) proxyDeleteButton(c *ui.Context, id string) {
	t := c.Theme()
	armed := !a.d.proxyDeleteArmedAt.IsZero() && time.Since(a.d.proxyDeleteArmedAt) < 3*time.Second
	label := "删除"
	if armed {
		label = "确认删除？"
	}
	btn := ui.Button(c, label).Label("删除代理").Tooltip("删除该代理")
	btn.TextColor(t.Danger)
	if btn.Clicked() {
		if armed {
			logAction("proxy_delete", "proxy_id", id)
			a.d.proxyDeleteArmedAt = time.Time{}
			a.handler.OnDeleteProxy(id)
		} else {
			a.d.proxyDeleteArmedAt = time.Now()
		}
	}
}
