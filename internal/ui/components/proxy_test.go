package components

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 代理组件的组件级测试（docs/019 §6）：每个组件可单独用 ui.NewTesterWith 渲染。
// 数据一律用合成数据；代理密码只出现在断言代码里，绝不打印、不进日志或截图。

// renderProxyComponent 渲染一个组件一帧并返回 tester。
func renderProxyComponent(t *testing.T, w, h int, render func(c *ui.Context)) *ui.Tester {
	t.Helper()
	tester := ui.NewTesterWith(render, w, h, ui.TesterOptions{})
	tester.Frame()
	return tester
}

// draftVals 是测试用的合成草稿值；pass 是合成密码，只用于断言回调透传。
type draftVals struct {
	typ, addr, port, user, pass string
}

func newTestDraft() (*ProxyDraft, *draftVals) {
	v := &draftVals{typ: "socks5", addr: "127.0.0.1", port: "10808", user: "demo", pass: "synthetic-pass-001"}
	return &ProxyDraft{
		Type: &v.typ, Addr: &v.addr, Port: &v.port, User: &v.user, Pass: &v.pass,
	}, v
}

func TestProxyDraftErrs(t *testing.T) {
	cases := []struct {
		addr, port, wantAddrErr, wantPortErr string
	}{
		{"", "", "请输入代理地址", "端口应为 1–65535 的数字"},
		{"127.0.0.1", "10808", "", ""},
		{"   ", "8080", "请输入代理地址", ""},
		{"example.com", " 8080 ", "", ""},
		{"example.com", "0", "", "端口应为 1–65535 的数字"},
		{"example.com", "65536", "", "端口应为 1–65535 的数字"},
		{"example.com", "abc", "", "端口应为 1–65535 的数字"},
	}
	for _, tc := range cases {
		addrErr, portErr := ProxyDraftErrs(tc.addr, tc.port)
		if addrErr != tc.wantAddrErr || portErr != tc.wantPortErr {
			t.Errorf("ProxyDraftErrs(%q, %q) = (%q, %q), 期望 (%q, %q)",
				tc.addr, tc.port, addrErr, portErr, tc.wantAddrErr, tc.wantPortErr)
		}
	}
}

func TestProxyTestReasonText(t *testing.T) {
	cases := map[string]string{
		"timeout":   "超时",
		"refused":   "连接被拒绝",
		"auth":      "代理认证失败",
		"handshake": "TLS 握手失败",
		"other-x":   "其他错误",
		"":          "其他错误",
	}
	for reason, want := range cases {
		if got := ProxyTestReasonText(reason); got != want {
			t.Errorf("ProxyTestReasonText(%q) = %q, 期望 %q", reason, got, want)
		}
	}
}

func TestProxyTypeOrDefault(t *testing.T) {
	if got := proxyTypeOrDefault("http"); got != "http" {
		t.Errorf("http 应保持 http，实际 %q", got)
	}
	for _, in := range []string{"", "socks5", "anything"} {
		if got := proxyTypeOrDefault(in); got != "socks5" {
			t.Errorf("proxyTypeOrDefault(%q) = %q, 期望 socks5", in, got)
		}
	}
}

// 015 AC-46 组件级：点行身只触发 OnSelect，点编辑按钮只触发 OnEdit，两者互不混淆。
func TestProxyListItemSelectVsEdit(t *testing.T) {
	entry := view.ProxyRow{ID: "p1", Type: "http", Addr: "10.0.0.8", Port: "7890"}

	var calls []string
	props := ProxyListItemProps{
		Entry:    entry,
		OnSelect: func() { calls = append(calls, "select") },
		OnEdit:   func() { calls = append(calls, "edit") },
	}
	tester := renderProxyComponent(t, 600, 120, func(c *ui.Context) { ProxyListItem(c, props) })
	if err := tester.Click("代理 10.0.0.8:7890"); err != nil {
		t.Fatalf("点击代理行失败: %v", err)
	}
	if got := strings.Join(calls, ","); got != "select" {
		t.Fatalf("点行身的回调 = %v, 期望只 [select]", calls)
	}

	calls = nil
	tester = renderProxyComponent(t, 600, 120, func(c *ui.Context) { ProxyListItem(c, props) })
	if err := tester.Click("编辑代理 10.0.0.8:7890"); err != nil {
		t.Fatalf("点击编辑按钮失败: %v", err)
	}
	if got := strings.Join(calls, ","); got != "edit" {
		t.Fatalf("点编辑按钮的回调 = %v, 期望只 [edit]（不应连带触发选中）", calls)
	}
}

// 015 AC-45/8.5 组件级：类型徽标是包裹文本的小胶囊，宽度远小于代理行。
func TestProxyListItemBadgePill(t *testing.T) {
	entry := view.ProxyRow{ID: "p1", Type: "http", Addr: "10.0.0.8", Port: "7890"}
	tester := renderProxyComponent(t, 600, 120, func(c *ui.Context) {
		ProxyListItem(c, ProxyListItemProps{Entry: entry})
	})
	badge, ok1 := tester.Find("类型徽标 HTTP")
	row, ok2 := tester.Find("代理 10.0.0.8:7890")
	if !ok1 || !ok2 {
		t.Fatalf("缺少徽标或代理行标签，实际文本: %v", tester.Texts())
	}
	if badge.W >= row.W/3 {
		t.Fatalf("类型徽标应为小胶囊: badge.W=%v, row.W=%v", badge.W, row.W)
	}
}

// 像素级：选中行的 radio 中心是 Accent 实心点，未选中行中心不是 Accent。
func TestProxyRadioSelectedPixel(t *testing.T) {
	render := func(selected bool) (*ui.Tester, *ui.Theme, ui.Rect) {
		var th *ui.Theme
		tester := ui.NewTesterWith(func(c *ui.Context) {
			th = c.Theme()
			ProxyListItem(c, ProxyListItemProps{Entry: view.ProxyRow{
				ID: "p1", Type: "socks5", Addr: "10.0.0.8", Port: "7890", Selected: selected,
			}})
		}, 600, 120, ui.TesterOptions{})
		tester.SetScale(2)
		tester.Frame()
		row, ok := tester.Find("代理 10.0.0.8:7890")
		if !ok {
			t.Fatalf("找不到代理行，实际文本: %v", tester.Texts())
		}
		return tester, th, row
	}
	at := func(img *image.RGBA, x, y float32) ui.Color {
		cc := img.RGBAAt(int(x*2), int(y*2))
		return ui.Color{R: cc.R, G: cc.G, B: cc.B, A: cc.A}
	}

	selTester, selTheme, selRow := render(true)
	unselTester, _, _ := render(false)
	// radio 是行内左起第一个元素：Padding(0,12) + 20x20 盒子，中心即行中心高度。
	cx := selRow.X + 12 + 10
	cy := selRow.Y + selRow.H/2
	selCenter := at(selTester.Image(), cx, cy)
	unselCenter := at(unselTester.Image(), cx, cy)
	if selCenter != selTheme.Accent {
		t.Fatalf("选中行 radio 中心应为 Accent #%02x%02x%02x，实际 #%02x%02x%02x",
			selTheme.Accent.R, selTheme.Accent.G, selTheme.Accent.B,
			selCenter.R, selCenter.G, selCenter.B)
	}
	if unselCenter == selTheme.Accent {
		t.Fatalf("未选中行 radio 中心不应是 Accent 色")
	}
}

// 列表视图：空状态占位、总开关、添加按钮回调。
func TestProxyListViewEmptyAndCallbacks(t *testing.T) {
	enabled := false
	var enabledCalls []bool
	added := false
	props := ProxyListViewProps{
		Proxies:   nil,
		Enabled:   &enabled,
		OnEnabled: func(e bool) { enabledCalls = append(enabledCalls, e) },
		OnAdd:     func() { added = true },
		OnSelect:  func(id string) {},
		OnEdit:    func(id string) {},
	}
	tester := renderProxyComponent(t, 600, 400, func(c *ui.Context) { ProxyListView(c, props) })
	for _, want := range []string{"还没有代理配置", "添加一个 SOCKS5 或 HTTP 代理", "启用代理", "添加代理"} {
		if !tester.HasText(want) {
			t.Fatalf("空列表缺少 %q，实际文本: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("添加代理"); err != nil {
		t.Fatalf("点击添加代理失败: %v", err)
	}
	if !added {
		t.Fatal("点击添加代理未触发 OnAdd")
	}
	if err := tester.Click("switch-启用代理"); err != nil {
		t.Fatalf("点击总开关失败: %v", err)
	}
	if len(enabledCalls) != 1 || !enabledCalls[0] || !enabled {
		t.Fatalf("总开关回调 = %v, enabled=%v, 期望 [true] 且草稿已更新", enabledCalls, enabled)
	}
}

// 015 AC-48 组件级：校验失败时显示行内错误，保存与测试连接被禁用（回调不触发）。
func TestProxyEditFormValidationDisablesButtons(t *testing.T) {
	draft, v := newTestDraft()
	v.addr = ""
	v.port = ""
	saved, tested := false, false
	props := ProxyEditFormProps{
		Edit:   &view.ProxyEdit{ID: "p1", IsNew: true},
		Draft:  draft,
		OnSave: func(id, typ, addr, port, user, pass string) { saved = true },
		OnTest: func(typ, addr, port, user, pass string) { tested = true },
	}
	tester := renderProxyComponent(t, 600, 600, func(c *ui.Context) { ProxyEditForm(c, props) })
	for _, want := range []string{"请输入代理地址", "端口应为 1–65535 的数字", "新增代理", "测试连接", "保存"} {
		if !tester.HasText(want) {
			t.Fatalf("编辑表单缺少 %q，实际文本: %v", want, tester.Texts())
		}
	}
	if tester.HasText("取消") {
		t.Fatalf("编辑视图不应有「取消」按钮，实际文本: %v", tester.Texts())
	}
	_ = tester.Click("保存")
	_ = tester.Click("测试连接")
	if saved || tested {
		t.Fatalf("校验未通过时不应触发保存/测试回调: saved=%v tested=%v", saved, tested)
	}
}

// 编辑表单回调接线：类型 radio、测试、保存、返回、删除二次确认；密码只进回调不进界面文本。
func TestProxyEditFormCallbacks(t *testing.T) {
	draft, v := newTestDraft()
	edit := &view.ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", User: "demo"}

	var gotTypeChange string
	var gotTest [5]string
	var gotSave [6]string
	cancelled := false
	deleted := ""
	armed := false
	props := ProxyEditFormProps{
		Edit:         edit,
		Draft:        draft,
		OnCancel:     func() { cancelled = true },
		OnTypeChange: func(typ string) { gotTypeChange = typ },
		OnTest: func(typ, addr, port, user, pass string) {
			gotTest = [5]string{typ, addr, port, user, pass}
		},
		OnSave: func(id, typ, addr, port, user, pass string) {
			gotSave = [6]string{id, typ, addr, port, user, pass}
		},
		OnDelete:    func(id string) { deleted = id },
		OnArmDelete: func() { armed = true },
	}
	tester := renderProxyComponent(t, 600, 700, func(c *ui.Context) { ProxyEditForm(c, props) })

	// 密码输入框是 Password 掩码，密码不应出现在任何渲染文本里。
	for _, s := range tester.Texts() {
		if strings.Contains(s, v.pass) {
			t.Fatalf("代理密码泄漏到界面文本: %v", tester.Texts())
		}
	}

	if err := tester.Click("HTTP"); err != nil {
		t.Fatalf("点击 HTTP 单选失败: %v", err)
	}
	if gotTypeChange != "http" || v.typ != "http" {
		t.Fatalf("类型切换回调 = %q, 草稿 = %q, 期望 http", gotTypeChange, v.typ)
	}
	if err := tester.Click("测试连接"); err != nil {
		t.Fatalf("点击测试连接失败: %v", err)
	}
	wantTest := [5]string{"http", "127.0.0.1", "10808", "demo", v.pass}
	if gotTest != wantTest {
		t.Fatalf("OnTest 参数不符: got=%v want=%v（密码只比对不打印）", gotTest[:4], wantTest[:4])
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	wantSave := [6]string{"p1", "http", "127.0.0.1", "10808", "demo", v.pass}
	if gotSave != wantSave {
		t.Fatalf("OnSave 参数不符: got=%v want=%v（密码只比对不打印）", gotSave[:4], wantSave[:4])
	}
	if err := tester.Click("返回代理列表"); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	if !cancelled {
		t.Fatal("点击返回未触发 OnCancel")
	}
	// 删除二次确认：第一次只武装（组件无状态，武装态由上层 props 传回，019 §8）。
	if err := tester.Click("删除"); err != nil {
		t.Fatalf("点击删除失败: %v", err)
	}
	if !armed || deleted != "" {
		t.Fatalf("第一次点删除应只武装: armed=%v deleted=%q", armed, deleted)
	}

	// 武装态（DeleteArmed=true）下按钮变为「确认删除？」，再点才真删。
	armedProps := props
	armedProps.DeleteArmed = true
	tester2 := renderProxyComponent(t, 600, 700, func(c *ui.Context) { ProxyEditForm(c, armedProps) })
	if !tester2.HasText("确认删除？") {
		t.Fatalf("武装态应显示「确认删除？」，实际文本: %v", tester2.Texts())
	}
	if err := tester2.Click("确认删除？"); err != nil {
		t.Fatalf("点击确认删除失败: %v", err)
	}
	if deleted != "p1" {
		t.Fatalf("删除回调 id = %q, 期望 p1", deleted)
	}
}

// 015 AC-49 组件级：地址与端口同一行（端口更窄），用户名、密码各占一行且等宽。
func TestProxyEditFormLayout(t *testing.T) {
	draft, _ := newTestDraft()
	props := ProxyEditFormProps{
		Edit:  &view.ProxyEdit{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808"},
		Draft: draft,
	}
	tester := renderProxyComponent(t, 600, 700, func(c *ui.Context) { ProxyEditForm(c, props) })
	addr, ok1 := tester.Find("代理地址")
	port, ok2 := tester.Find("代理端口")
	user, ok3 := tester.Find("代理用户名")
	pass, ok4 := tester.Find("代理密码")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("表单缺少输入框标签，实际文本: %v", tester.Texts())
	}
	if addr.Y != port.Y {
		t.Fatalf("地址与端口应在同一行: addr.Y=%v port.Y=%v", addr.Y, port.Y)
	}
	if addr.W <= port.W {
		t.Fatalf("地址框应比端口框宽: addr.W=%v port.W=%v", addr.W, port.W)
	}
	if user.Y == pass.Y {
		t.Fatal("用户名与密码应分两行")
	}
	if user.W != pass.W {
		t.Fatalf("用户名与密码输入框应等宽: user.W=%v pass.W=%v", user.W, pass.W)
	}
}

// 015 AC-52 组件级：测试结果三种状态的行内文案。
func TestProxyTestResultTexts(t *testing.T) {
	cases := []struct {
		name string
		res  *view.ProxyTestResult
		want string
	}{
		{"running", &view.ProxyTestResult{Status: view.ProxyTestRunning}, "测试中…"},
		{"ok", &view.ProxyTestResult{Status: view.ProxyTestOK, LatencyMs: 120}, "连接成功，延迟 120 ms"},
		{"fail", &view.ProxyTestResult{Status: view.ProxyTestFail, Reason: "timeout"}, "连接失败：超时"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tester := renderProxyComponent(t, 400, 100, func(c *ui.Context) { ProxyTestResult(c, tc.res) })
			if !tester.HasText(tc.want) {
				t.Fatalf("缺少结果文案 %q，实际文本: %v", tc.want, tester.Texts())
			}
		})
	}
	// nil 结果什么都不渲染。
	tester := renderProxyComponent(t, 400, 100, func(c *ui.Context) { ProxyTestResult(c, nil) })
	if len(tester.Texts()) != 0 {
		t.Fatalf("nil 结果不应渲染任何文本，实际: %v", tester.Texts())
	}
}

// ProxySection 按 Editing 在列表视图与编辑视图之间互斥切换（015 AC-44）。
func TestProxySectionSwitchesViews(t *testing.T) {
	enabled := true
	draft, _ := newTestDraft()
	section := ProxySectionProps{
		List: ProxyListViewProps{
			Proxies:   []view.ProxyRow{{ID: "p1", Type: "http", Addr: "10.0.0.8", Port: "7890"}},
			Enabled:   &enabled,
			OnEnabled: func(bool) {},
			OnSelect:  func(id string) {},
			OnEdit:    func(id string) {},
			OnAdd:     func() {},
		},
		Edit: ProxyEditFormProps{Draft: draft},
	}
	tester := renderProxyComponent(t, 600, 500, func(c *ui.Context) { ProxySection(c, section) })
	if !tester.HasText("10.0.0.8:7890") || !tester.HasText("添加代理") {
		t.Fatalf("Editing 为空时应渲染列表视图，实际文本: %v", tester.Texts())
	}
	if tester.HasText("保存") {
		t.Fatalf("列表视图不应出现编辑表单，实际文本: %v", tester.Texts())
	}

	section.Editing = &view.ProxyEdit{ID: "p1", Type: "http", Addr: "10.0.0.8", Port: "7890"}
	tester = renderProxyComponent(t, 600, 700, func(c *ui.Context) { ProxySection(c, section) })
	if !tester.HasText("编辑代理") || !tester.HasText("保存") {
		t.Fatalf("Editing 非空时应渲染编辑视图，实际文本: %v", tester.Texts())
	}
	if tester.HasText("添加代理") {
		t.Fatalf("编辑视图不应出现列表视图，实际文本: %v", tester.Texts())
	}
}

// ProxyPanel 渲染头部、错误与滚动区内的 section，关闭按钮触发 OnClose。
func TestProxyPanelRendersSectionAndClose(t *testing.T) {
	enabled := true
	closed := false
	panel := ProxyPanelProps{
		OnClose: func() { closed = true },
		Section: ProxySectionProps{
			List: ProxyListViewProps{
				Proxies:   []view.ProxyRow{{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", Selected: true}},
				Enabled:   &enabled,
				OnEnabled: func(bool) {},
				OnSelect:  func(id string) {},
				OnEdit:    func(id string) {},
				OnAdd:     func() {},
			},
		},
	}
	tester := renderProxyComponent(t, 1000, 700, func(c *ui.Context) { ProxyPanel(c, panel) })
	for _, want := range []string{"网络代理", "关闭", "启用代理", "127.0.0.1:10808", "添加代理"} {
		if !tester.HasText(want) {
			t.Fatalf("代理面板缺少 %q，实际文本: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("点击关闭失败: %v", err)
	}
	if !closed {
		t.Fatal("点击关闭未触发 OnClose")
	}
}
