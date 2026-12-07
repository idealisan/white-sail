package components

import (
	"github.com/egoist/mygo/ui"
)

// ContentStackPageProps 是窄屏第三列覆盖页的输入。
type ContentStackPageProps struct {
	PageW float32
	// StackSlide 由调用方提供，负责覆盖页滑入/滑出动画。
	StackSlide func(page ui.Element, pageW float32)
	// OnBack 在按 ESC 时触发。
	OnBack func()
	// Body 渲染第三列内容（会话 / 联系人详情 / 设置内容）。
	Body func(c *ui.Context)
}

// ContentStackPage 渲染窄屏下第三列的覆盖页：从右侧滑入，返回时只隐藏覆盖页、
// 保留选中对象（AC-38/39/40）。
func ContentStackPage(c *ui.Context, p ContentStackPageProps) {
	t := c.Theme()
	ui.Overlay(c, func() {
		page := ui.Column(c).Width(p.PageW).Absolute().Top(0).Bottom(0).Right(0).
			Background(t.Background).BorderWidth(0, 0, 0, 1).BorderColor(t.Border) // 左侧竖边框，无顶部线
		p.StackSlide(page, p.PageW)
		page.Children(func() {
			p.Body(c)
		})
		if page.OverlayShortcut(0, ui.KeyEscape) {
			p.OnBack()
		}
	})
}
