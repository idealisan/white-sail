package components

import (
	"log/slog"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// MainScreenProps 是主屏幕组件的全部输入。组件仅负责顶层布局编排（布局模式
// 切换、导航栏、栈式覆盖页编排），所有子窗格内容通过回调委托给调用方。
// 可变状态通过指针传入，组件本身不持有跨帧状态。
type MainScreenProps struct {
	// 核心状态（只读）。
	State     view.State
	Handler   view.EventHandler
	AvatarSrc func(string) ui.ImageSource

	// 布局与动画状态（可变指针）。
	Mode         *LayoutMode
	StackContent *bool
	StackShown   *bool
	StackClosing *bool
	CloseFired   *bool
	ClosingKind  *string
	PanelAnim    *bool
	LastPanel    *bool

	// 子窗格渲染回调（由 UI App 提供）。
	RenderChatPane          func(c *ui.Context, width float32)
	RenderContactsPane      func(c *ui.Context, width float32)
	RenderSettingsPane      func(c *ui.Context, width float32)
	RenderContentColumn     func(c *ui.Context, width float32)
	RenderChatInfoColumn    func(c *ui.Context)
	RenderChatInfoStackPage func(c *ui.Context, pageW float32)
	RenderContentStackPage  func(c *ui.Context, pageW float32)
}

// MainScreen 渲染主窗口（013 自适应布局）：第一列固定 72 DIP；宽屏第四列参与布局，
// 窄屏按「第二 → 第三 → 第四」的栈关系覆盖，优先保留右侧、上层区域。
//
// 像素行为与 internal/ui/mainwindow.go 的 App.main 完全一致；本组件仅负责
// 顶层布局编排，不持有跨帧状态，所有事件通过 Handler 回抛。
func MainScreen(c *ui.Context, p MainScreenProps) {
	w, _ := c.Size()
	if w <= 0 {
		w = 1280
	}
	mode := CurrentMode(w, p.State, *p.Mode)
	*p.Mode = mode
	stackRendered := false
	ui.Row(c).Fill().Grow(1).Children(func() {
		renderNavBar(c, p)
		switch mode {
		case ModeFour:
			// 四列并排：第四列固定 340 参与布局，第三列宽度过渡收窄（AC-37）。
			renderSidePane(c, ListW, p)
			p.RenderContentColumn(c, w-NavW-ListW-DetailW)
			p.RenderChatInfoColumn(c)
		case ModeThree:
			renderSidePane(c, ListW, p)
			p.RenderContentColumn(c, w-NavW-ListW)
		case ModeListDetail:
			// 第二 + 第四：第四列覆盖第三列（AC-38）。
			renderSidePane(c, ListW, p)
			stackRendered = true
			p.RenderChatInfoStackPage(c, w-NavW-ListW)
		case ModeDetail:
			// 仅第四列：覆盖第二、第三列（AC-38）。
			stackRendered = true
			p.RenderChatInfoStackPage(c, w-NavW)
		default:
			// 窄屏：默认显示第二列；点击条目后第三列作为覆盖页滑入。
			if *p.StackContent {
				renderSidePane(c, w-NavW, p)
				stackRendered = true
				p.RenderContentStackPage(c, w-NavW)
			} else {
				renderSidePane(c, w-NavW, p)
			}
		}
	})
	if !stackRendered {
		resetStackAnim(p)
	}
}

// renderSidePane 渲染第二列：随导航切换会话列表、联系人列表或设置菜单。
func renderSidePane(c *ui.Context, width float32, p MainScreenProps) {
	switch p.State.Screen {
	case view.ScreenSettings:
		p.RenderSettingsPane(c, width)
	case view.ScreenContacts:
		p.RenderContactsPane(c, width)
	default:
		p.RenderChatPane(c, width)
	}
}

// renderNavBar 渲染左侧导航栏。
func renderNavBar(c *ui.Context, p MainScreenProps) {
	NavBar(c, NavBarProps{
		AvatarColor:  p.State.Account.AvatarColor,
		Initial:      accountInitial(p.State.Account),
		AvatarPath:   p.State.Account.AvatarPath,
		AvatarSource: p.AvatarSrc,
		OnAvatarClick: func() {
			slog.Info("ui action", "action", "nav_avatar", "screen", view.ScreenSettings, "section", view.SettingsAccount)
			p.Handler.OnNavigate(view.ScreenSettings)
			p.Handler.OnSettingsSection(view.SettingsAccount)
		},
		Active: p.State.Screen,
		OnNavigate: func(s view.Screen) {
			slog.Info("ui action", "action", "navigate", "screen", s)
			*p.StackContent = false
			p.Handler.OnNavigate(s)
		},
	})
}

// accountInitial 取账户头像的首字：优先显示名首字符，其次用户名首字符，
// 再其次脱敏手机号末位，最后「我」。
func accountInitial(ac view.Account) string {
	for _, s := range []string{ac.DisplayName, ac.Username} {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		for _, r := range s {
			return string(r)
		}
	}
	if s := strings.TrimSpace(ac.Phone); s != "" {
		for i := len(s) - 1; i >= 0; i-- {
			if s[i] >= '0' && s[i] <= '9' {
				return string(s[i])
			}
		}
	}
	return "我"
}

// renderStackSlide 给栈式覆盖页加从右侧滑入/滑出动画。
func renderStackSlide(page ui.Element, pageW float32, p MainScreenProps) {
	if *p.StackClosing {
		v := page.Animate("slide", pageW, 180*time.Millisecond)
		page.Transform(ui.Translation(v, 0))
		if v >= pageW-0.5 && !*p.CloseFired {
			*p.CloseFired = true
			if *p.ClosingKind == "detail" {
				p.Handler.OnCloseChatInfo()
			} else {
				*p.StackContent = false
			}
		}
		return
	}
	if !*p.StackShown {
		page.Jump("slide", pageW)
		*p.StackShown = true
	}
	v := page.Animate("slide", 0, 220*time.Millisecond)
	page.Transform(ui.Translation(v, 0))
}

// requestStackClose 开始覆盖页滑出。
func requestStackClose(kind string, p MainScreenProps) {
	if *p.StackClosing {
		return
	}
	*p.ClosingKind = kind
	*p.StackClosing = true
}

// resetStackAnim 复位动画标记。
func resetStackAnim(p MainScreenProps) {
	*p.StackShown = false
	*p.StackClosing = false
	*p.CloseFired = false
	*p.ClosingKind = ""
}

// 以下布局常量与模式定义与 internal/ui/layout.go 保持一致，供 MainScreen
// 使用（components 包不可反向依赖 internal/ui，故在此集中持有一份）。
const (
	NavW       = 72
	ListW      = 340
	DetailW    = 340
	ContentMin = 360
	WideFour   = NavW + ListW + ContentMin + DetailW // 1112
	WideThree  = NavW + ListW + ContentMin           // 772
	HystDIP    = 8                                   // 阈值迟滞
)

// LayoutMode 是主窗口的布局模式（013）。
type LayoutMode int

const (
	ModeNarrow     LayoutMode = iota // W < 772：第二列或第三列覆盖页
	ModeThree                        // W ≥ 772：导航 + 第二 + 第三并排
	ModeListDetail                   // 772 ≤ W < 1112 且详情打开：第二 + 第四（覆盖第三）
	ModeDetail                       // W < 772 且详情打开：仅第四列（覆盖第二、第三）
	ModeFour                         // W ≥ 1112 且详情打开：四列并排
)

// RawMode 按窗口宽度与第四列开关计算目标布局模式（不含迟滞）。
func RawMode(w float32, panel bool) LayoutMode {
	switch {
	case panel && w >= WideFour:
		return ModeFour
	case panel && w >= WideThree:
		return ModeListDetail
	case panel:
		return ModeDetail
	case w >= WideThree:
		return ModeThree
	default:
		return ModeNarrow
	}
}

func modeTier(m LayoutMode) int {
	switch m {
	case ModeFour:
		return 2
	case ModeThree, ModeListDetail:
		return 1
	default:
		return 0
	}
}

// CurrentMode 返回当前布局模式；跨阈值切换时附加 8 DIP 迟滞（AC-38）。
// 迟滞只用于窗口宽度变化：第四列开关是显式操作，必须立即生效，否则宽屏下
// 关闭第四列会因当前模式仍停在 ModeFour 而继续渲染，表现为「关闭」按钮没反应。
func CurrentMode(w float32, s view.State, cur LayoutMode) LayoutMode {
	panel := s.ChatInfoPanel && s.Screen == view.ScreenMain
	want := RawMode(w, panel)
	if want == cur {
		return cur
	}
	if modeHasPanel(want) != modeHasPanel(cur) {
		return want
	}
	tw, cw := modeTier(want), modeTier(cur)
	if tw == cw {
		return want
	}
	threshold := float32(WideThree)
	if min(tw, cw)+1 == 2 {
		threshold = WideFour
	}
	switch {
	case tw > cw && w >= threshold+HystDIP:
		return want
	case tw < cw && w <= threshold-HystDIP:
		return want
	}
	return cur
}

// modeHasPanel 表示该布局模式是否包含第四列。
func modeHasPanel(m LayoutMode) bool {
	switch m {
	case ModeFour, ModeListDetail, ModeDetail:
		return true
	}
	return false
}
