package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 013 自适应布局的宽度常量（DIP）。阈值由它们推导：
//   - WIDE_FOUR = 1112：四列并排的最小窗口宽度
//   - WIDE_THREE = 772：三列并排的最小窗口宽度
const (
	navW       = 72
	listW      = 340
	detailW    = 340
	contentMin = 360
	wideFour   = navW + listW + contentMin + detailW // 1112
	wideThree  = navW + listW + contentMin           // 772
	hystDIP    = 8                                   // 阈值迟滞，避免拖动窗口时反复切换
)

// layoutMode 是主窗口的布局模式（013）。
type layoutMode int

const (
	modeNarrow     layoutMode = iota // W < 772：第二列或第三列覆盖页
	modeThree                        // W ≥ 772：导航 + 第二 + 第三并排
	modeListDetail                   // 772 ≤ W < 1112 且详情打开：第二 + 第四（覆盖第三）
	modeDetail                       // W < 772 且详情打开：仅第四列（覆盖第二、第三）
	modeFour                         // W ≥ 1112 且详情打开：四列并排
)

// rawMode 按窗口宽度与第四列开关计算目标布局模式（不含迟滞）。
func rawMode(w float32, panel bool) layoutMode {
	switch {
	case panel && w >= wideFour:
		return modeFour
	case panel && w >= wideThree:
		return modeListDetail
	case panel:
		return modeDetail
	case w >= wideThree:
		return modeThree
	default:
		return modeNarrow
	}
}

func modeTier(m layoutMode) int {
	switch m {
	case modeFour:
		return 2
	case modeThree, modeListDetail:
		return 1
	default:
		return 0
	}
}

// currentMode 返回当前布局模式；跨阈值切换时附加 8 DIP 迟滞（AC-38）。
func (a *App) currentMode(w float32) layoutMode {
	if w <= 0 {
		w = 1280
	}
	panel := a.state.ChatInfoPanel && a.state.Screen == ScreenMain
	want := rawMode(w, panel)
	cur := a.d.mode
	if want == cur {
		return cur
	}
	tw, cw := modeTier(want), modeTier(cur)
	if tw == cw {
		// 同一宽度档内只是第四列开关变化，立即切换。
		a.d.mode = want
		return want
	}
	// 档 boundary：tier 0↔1 为 wideThree，1↔2 为 wideFour。
	threshold := float32(wideThree)
	if min(tw, cw)+1 == 2 {
		threshold = wideFour
	}
	switch {
	case tw > cw && w >= threshold+hystDIP:
		a.d.mode = want
	case tw < cw && w <= threshold-hystDIP:
		a.d.mode = want
	}
	return a.d.mode
}

// stackedContent 表示窄屏下第三列正作为覆盖页显示。
func (a *App) stackedContent() bool {
	return a.d.mode == modeNarrow && a.d.stackContent
}

// contentColumn 渲染第三列。打开 / 关闭第四列时用 220ms / 180ms 过渡宽度（AC-40），
// 过渡结束后恢复 Grow(1)，窗口拖动时不跟着动画。
func (a *App) contentColumn(c *ui.Context, target float32) {
	panel := a.state.ChatInfoPanel && a.state.Screen == ScreenMain
	if panel != a.d.lastPanel {
		a.d.lastPanel = panel
		a.d.panelAnim = true
	}
	col := ui.Column(c).FillHeight().MinWidth(contentMin)
	if a.d.panelAnim {
		dur := 180 * time.Millisecond
		if panel {
			dur = 220 * time.Millisecond
		}
		v := col.Animate("contentW", target, dur)
		if v > target-0.5 && v < target+0.5 {
			a.d.panelAnim = false
			col.Grow(1)
		} else {
			col.Width(v)
		}
	} else {
		col.Grow(1)
	}
	col.Children(func() {
		a.contentBody(c)
	})
}

// contentBody 按当前页面渲染第三列内容。
func (a *App) contentBody(c *ui.Context) {
	stacked := a.stackedContent()
	switch a.state.Screen {
	case ScreenSettings:
		a.settingsContent(c, stacked)
	case ScreenContacts:
		a.contactDetail(c, stacked)
	default:
		a.conversation(c, stacked)
	}
}

// stackSlide 给栈式覆盖页加从右侧滑入（220ms）/ 滑出（180ms）动画（AC-40）。
// 滑出完成后触发真正的关闭；ReduceMotion 下 mygo 的 Animate 会直接跳到目标值。
func (a *App) stackSlide(page ui.Element, pageW float32) {
	if a.d.stackClosing {
		v := page.Animate("slide", pageW, 180*time.Millisecond)
		page.Transform(ui.Translation(v, 0))
		if v >= pageW-0.5 && !a.d.closeFired {
			a.d.closeFired = true
			if a.d.closingKind == "detail" {
				chatID := a.state.SelectedChatID
				logAction("chat_info_close", "chat_id", chatID, "source", "back")
				go a.handler.OnCloseChatInfo()
			} else {
				logAction("stack_back", "source", "slide_done")
				a.d.stackContent = false
			}
		}
		return
	}
	if !a.d.stackShown {
		page.Jump("slide", pageW)
		a.d.stackShown = true
	}
	v := page.Animate("slide", 0, 220*time.Millisecond)
	page.Transform(ui.Translation(v, 0))
}

// requestStackClose 开始覆盖页滑出；kind 为 "detail" 或 "content"。
func (a *App) requestStackClose(kind string) {
	if a.d.stackClosing {
		return
	}
	a.d.closingKind = kind
	a.d.stackClosing = true
}

// resetStackAnim 在没有渲染任何栈式覆盖页时复位动画标记。
func (a *App) resetStackAnim() {
	a.d.stackShown = false
	a.d.stackClosing = false
	a.d.closeFired = false
	a.d.closingKind = ""
}

// 向左返回箭头（折线 SVG，不用字符）。
var backArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`))

// 发送按钮的向上箭头（方案 A：线性圆头，线宽 2）。
var sendArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5M5 12l7-7 7 7"/></svg>`))

// stackBackButton 是栈式覆盖页左上角的返回箭头按钮（AC-39）。
func (a *App) stackBackButton(c *ui.Context, label, kind string) {
	t := c.Theme()
	b := ui.Box(c).Size(28, 28).Shrink(0).Cursor(ui.CursorPointer).Radius(6).
		AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Tooltip("返回")
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, backArrowSVG).Size(16, 16).TextColor(t.Accent)
	})
	if b.Clicked() {
		logAction("stack_back", "source", "button", "kind", kind)
		a.requestStackClose(kind)
	}
}
