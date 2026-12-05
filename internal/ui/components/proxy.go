// Package components 存放 internal/ui 的可复用渲染组件（docs/019）：
// 组件是纯渲染函数（props + 回调），不持有、不依赖 *App，主题一律从 c.Theme() 取，
// 跨帧可变状态（输入草稿、删除确认计时等）由上层持有后经 props 传入。
package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// plusSVG 是 iOS 设置页「添加」条目的蓝色加号图标（Feather 线框风格）。
var plusSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`))

// ProxyDraft 是指向上层视图草稿（App.drafts）代理字段的指针集合（019 §8）。
// 密码字段只以指针形式流转，绝不复制进 props 值、State 或日志。
type ProxyDraft struct {
	Type *string
	Addr *string
	Port *string
	User *string
	Pass *string
}

// ProxyListItemProps 是单条代理行的 props（015 AC-45/AC-46）。
type ProxyListItemProps struct {
	Entry    view.ProxyRow
	OnSelect func() // 点行身：真单选
	OnEdit   func() // 点右侧编辑按钮
}

// ProxyListViewProps 是代理列表视图的 props：总开关 + 代理行 + 空状态 + 添加按钮。
type ProxyListViewProps struct {
	Proxies   []view.ProxyRow
	Enabled   *bool // 总开关绑定的草稿指针
	OnEnabled func(enabled bool)
	OnSelect  func(id string)
	OnEdit    func(id string)
	OnAdd     func()
}

// ProxyEditFormProps 是代理编辑表单的 props（015 AC-47/48/49/52）。
type ProxyEditFormProps struct {
	Edit         *view.ProxyEdit // 当前编辑的条目（编辑视图下非空）
	Error        string
	Test         *view.ProxyTestResult
	Draft        *ProxyDraft
	DeleteArmed  bool // 删除按钮是否处于「确认删除？」武装态（015 8.4）
	OnCancel     func()
	OnTypeChange func(proxyType string)
	OnTest       func(proxyType, addr, port, user, pass string)
	OnSave       func(id, proxyType, addr, port, user, pass string)
	OnDelete     func(id string)
	OnArmDelete  func()
}

// ProxySectionProps 是代理区 props：Editing 非空时渲染编辑表单，否则渲染列表（015 AC-44）。
type ProxySectionProps struct {
	Editing *view.ProxyEdit
	List    ProxyListViewProps
	Edit    ProxyEditFormProps
}

// ProxyPanelProps 是独立代理面板（全窗覆盖 root）的 props（015 AC-44/AC-50）。
type ProxyPanelProps struct {
	Error   string
	OnClose func()
	Section ProxySectionProps
}

// ProxyPanel 渲染登录前 / 登录后共用的独立代理面板：宽度 min(520, 窗口宽-32)，
// 高度不超过窗口高-64，内容可滚动，内部是与设置页完全一致的 ProxySection。
func ProxyPanel(c *ui.Context, p ProxyPanelProps) {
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
					p.OnClose()
				}
			})
			if p.Error != "" {
				ui.Text(c, p.Error).FontSize(13).TextColor(t.Danger)
			}
			ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
				ui.Column(c).Fill().Gap(12).Children(func() {
					ProxySection(c, p.Section)
				})
			})
		})
	})
}

// ProxySection 是代理 UI 的唯一入口组件：Editing 非空为编辑视图，否则列表视图。
func ProxySection(c *ui.Context, p ProxySectionProps) {
	if p.Editing != nil {
		editProps := p.Edit
		editProps.Edit = p.Editing
		ProxyEditForm(c, editProps)
		return
	}
	ProxyListView(c, p.List)
}

// ProxyListView 列表视图：总开关行 + 代理行（真单选 + 编辑按钮）+ 空状态 + 添加按钮。
func ProxyListView(c *ui.Context, p ProxyListViewProps) {
	t := c.Theme()
	// iOS 风格：标题 + 说明在左，开关在行右。
	ui.Row(c).Fill().AlignItems(ui.Center).Gap(12).Padding(10, 14).Radius(8).
		Background(t.Surface).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "启用代理").FontSize(14).TextColor(t.Text)
			ui.Text(c, "所有 Telegram 流量将经过所选代理").FontSize(12).TextColor(t.TextMuted)
		})
		ui.Spacer(c).Grow(1)
		enabledSwitch := ui.Switch(c, p.Enabled).Label("switch-启用代理")
		if enabledSwitch.Changed() {
			p.OnEnabled(*p.Enabled)
		}
	})

	if len(p.Proxies) == 0 {
		ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(24, 0).Children(func() {
			ui.Text(c, "还没有代理配置").FontSize(14).TextColor(t.Text)
			ui.Text(c, "添加一个 SOCKS5 或 HTTP 代理").FontSize(12).TextColor(t.TextMuted)
		})
	}
	for _, proxyEntry := range p.Proxies {
		ProxyListItem(c, ProxyListItemProps{
			Entry:    proxyEntry,
			OnSelect: func() { p.OnSelect(proxyEntry.ID) },
			OnEdit:   func() { p.OnEdit(proxyEntry.ID) },
		})
	}
	// iOS 风格：整行可点的卡片条目，左侧蓝色 + 图标 +「添加代理」，而非实心主按钮。
	addRow := ui.Row(c).Fill().Height(52).Margin(4, 0, 0, 0).Padding(0, 14).Gap(10).
		AlignItems(ui.Center).Radius(8).Background(t.Surface).
		Cursor(ui.CursorPointer).Label("添加代理")
	if addRow.Hovered() {
		addRow.Background(t.SurfaceHover)
	}
	addRow.Children(func() {
		ui.Icon(c, plusSVG).Size(18, 18).TextColor(t.Accent)
		ui.Text(c, "添加代理").FontSize(14).TextColor(t.Accent)
	})
	if addRow.Clicked() {
		p.OnAdd()
	}
}

// ProxyListItem 代理行（015 AC-45/AC-46）：左侧圆形单选标记，中间地址+类型徽标，
// 右侧编辑按钮。点行身只触发 OnSelect，点编辑按钮才触发 OnEdit。
// 选中行：淡色底 + 填充 radio（2026-12-04 用户反馈：去掉左侧 Accent 竖条）。
func ProxyListItem(c *ui.Context, p ProxyListItemProps) {
	t := c.Theme()
	entry := p.Entry
	row := ui.Row(c).Height(56).Padding(0, 12).Gap(10).AlignItems(ui.Center).
		Radius(8).Cursor(ui.CursorPointer).Label("代理 " + entry.Addr + ":" + entry.Port)
	if entry.Selected {
		row.Background(t.SurfaceHover)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	edited := false
	row.Children(func() {
		ProxyRadio(c, entry.Selected)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, entry.Addr+":"+entry.Port).FontSize(13).TextColor(t.Text)
			typ := strings.ToUpper(entry.Type)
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
			Label("编辑代理 " + entry.Addr + ":" + entry.Port).Tooltip("编辑")
		if editBtn.Hovered() {
			editBtn.Background(t.SurfaceHover)
		}
		editBtn.Children(func() {
			ui.Icon(c, editPencilSVG).Size(14, 14).TextColor(t.TextMuted)
		})
		if editBtn.Clicked() {
			edited = true
			p.OnEdit()
		}
	})
	if edited {
		return
	}
	if row.Clicked() {
		p.OnSelect()
	}
}

// ProxyRadio 画圆形单选标记：未选中是空心圆，选中是 Accent 圆环 + 实心点。
func ProxyRadio(c *ui.Context, selected bool) {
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

// ProxyEditForm 编辑视图（015 AC-47/AC-48/AC-49/AC-52）：返回箭头 + 标题，
// 地址+端口同一行，用户名、密码各占一行整宽；行内校验错误；底部 测试连接 … 删除/保存
// （无「取消」按钮：标题行返回箭头与 Esc 已是退出入口，2026-12-04 用户要求去掉冗余取消）。
func ProxyEditForm(c *ui.Context, p ProxyEditFormProps) {
	t := c.Theme()
	edit := p.Edit
	if edit == nil {
		edit = &view.ProxyEdit{}
	}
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
			p.OnCancel()
		}
		ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
		ui.Spacer(c).Grow(1)
	})

	if p.Error != "" {
		ui.Text(c, p.Error).FontSize(13).TextColor(t.Danger)
	}

	// 代理类型用 radio 单选（2026-12-04 用户要求，替代 Segmented 分段控件）。
	typeChanged := false
	ui.RadioGroup(c, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "类型").FontSize(12).TextColor(t.TextMuted)
			if ui.Radio(c, p.Draft.Type, "socks5", "SOCKS5").Changed() {
				typeChanged = true
			}
			if ui.Radio(c, p.Draft.Type, "http", "HTTP").Changed() {
				typeChanged = true
			}
		})
	})
	if typeChanged {
		p.OnTypeChange(*p.Draft.Type)
	}

	addrErr, portErr := ProxyDraftErrs(*p.Draft.Addr, *p.Draft.Port)

	// 地址 + 端口同一行：地址 Grow，端口固定 90。
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, "地址").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, p.Draft.Addr).Placeholder("127.0.0.1").Padding(8, 10).Label("代理地址")
			if addrErr != "" {
				ui.Text(c, addrErr).FontSize(11).TextColor(t.Danger)
			}
		})
		ui.Column(c).Width(90).Gap(4).Children(func() {
			ui.Text(c, "端口").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, p.Draft.Port).Placeholder("10808").Padding(8, 10).Label("代理端口")
			if portErr != "" {
				ui.Text(c, portErr).FontSize(11).TextColor(t.Danger)
			}
		})
	})
	// 用户名、密码各占一行整宽（015 8.7）。
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, "用户名").FontSize(12).TextColor(t.TextMuted)
		ui.TextInput(c, p.Draft.User).Placeholder("可选").Padding(8, 10).Label("代理用户名")
	})
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, "密码").FontSize(12).TextColor(t.TextMuted)
		// 编辑已有代理时，密码框留空表示沿用原密码，不会被清空（审计报告 D1）。
		placeholder := "可选"
		if !p.Edit.IsNew {
			placeholder = "留空表示不修改"
		}
		ui.TextInput(c, p.Draft.Pass).Placeholder(placeholder).Password().Padding(8, 10).Label("代理密码")
	})

	invalid := addrErr != "" || portErr != ""
	testing := p.Test != nil && p.Test.Status == view.ProxyTestRunning

	ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(8, 0, 0, 0).Children(func() {
		testBtn := ui.Button(c, "测试连接").Label("测试连接").Tooltip("经该代理测试到 Telegram 服务器的连接")
		if invalid || testing {
			testBtn.Disabled(true)
		}
		if testBtn.Clicked() {
			p.OnTest(proxyTypeOrDefault(*p.Draft.Type), *p.Draft.Addr, *p.Draft.Port,
				*p.Draft.User, *p.Draft.Pass)
		}
		ProxyTestResult(c, p.Test)
		ui.Spacer(c).Grow(1)
		// 删除按钮放在底部按钮行最左（2026-12-04 用户要求：不再放标题行；
		// 同轮去掉「取消」按钮后自然居左）。退出只靠标题行返回箭头 / Esc。
		if !edit.IsNew {
			ProxyDeleteButton(c, ProxyDeleteButtonProps{
				ID:       edit.ID,
				Armed:    p.DeleteArmed,
				OnDelete: p.OnDelete,
				OnArm:    p.OnArmDelete,
			})
		}
		save := ui.PrimaryButton(c, "保存").Label("保存").Tooltip("保存")
		if invalid {
			save.Disabled(true)
		}
		if save.Clicked() {
			// 密码只从草稿指针传递，绝不写入日志。
			p.OnSave(edit.ID, proxyTypeOrDefault(*p.Draft.Type), *p.Draft.Addr, *p.Draft.Port,
				*p.Draft.User, *p.Draft.Pass)
		}
	})
}

// ProxyDeleteButtonProps 是删除按钮的 props：危险色，第一次点击变为「确认删除？」，
// 武装态（3 秒内）再点才真删（015 8.4）。
type ProxyDeleteButtonProps struct {
	ID       string
	Armed    bool
	OnDelete func(id string)
	OnArm    func()
}

// ProxyDeleteButton 渲染底部按钮行最左侧的删除按钮。
func ProxyDeleteButton(c *ui.Context, p ProxyDeleteButtonProps) {
	t := c.Theme()
	label := "删除"
	if p.Armed {
		label = "确认删除？"
	}
	btn := ui.Button(c, label).Label("删除代理").Tooltip("删除该代理")
	btn.TextColor(t.Danger)
	if btn.Clicked() {
		if p.Armed {
			p.OnDelete(p.ID)
		} else {
			p.OnArm()
		}
	}
}

// ProxyTestResult 在「测试连接」按钮旁行内显示结果（015 AC-52）。
func ProxyTestResult(c *ui.Context, res *view.ProxyTestResult) {
	t := c.Theme()
	if res == nil {
		return
	}
	switch res.Status {
	case view.ProxyTestRunning:
		ui.Text(c, "测试中…").FontSize(12).TextColor(t.TextMuted)
	case view.ProxyTestOK:
		ui.Text(c, "连接成功，延迟 "+strconv.FormatInt(res.LatencyMs, 10)+" ms").
			FontSize(12).TextColor(t.Success)
	case view.ProxyTestFail:
		ui.Text(c, "连接失败："+ProxyTestReasonText(res.Reason)).FontSize(12).TextColor(t.Danger)
	}
}

// ProxyDraftErrs 校验编辑草稿（015 AC-48）：地址非空，端口为 1–65535 整数。
func ProxyDraftErrs(addr, port string) (addrErr, portErr string) {
	if strings.TrimSpace(addr) == "" {
		addrErr = "请输入代理地址"
	}
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || n < 1 || n > 65535 {
		portErr = "端口应为 1–65535 的数字"
	}
	return
}

// ProxyTestReasonText 把失败原因档次翻译成展示文案（不含原始报文）。
func ProxyTestReasonText(reason string) string {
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

// proxyTypeOrDefault 返回草稿中的代理类型，空时回落 socks5。
func proxyTypeOrDefault(t string) string {
	if t == "http" {
		return "http"
	}
	return "socks5"
}

// 编辑按钮的铅笔图标。
var editPencilSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/></svg>`))
