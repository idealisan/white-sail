// Package components：第三栏内容列宽度约束（docs/031）。
//
// 第三栏容器本身 Grow(1) 占满剩余宽度，但内容不应无限拉伸。
// ContentColumn 在栏内把内容限到一个舒适宽度并居中；窄屏 / stacked
// 覆盖页时 MaxWidth 不生效，内容占满（没有多余空间可留白）。
package components

import (
	"github.com/egoist/mygo/ui"
)

const (
	// contentColumnMaxWidth 是内容列的最大宽度（DIP）。
	contentColumnMaxWidth = 720
	// contentColumnMinWidth 是内容列的最小宽度（DIP），与布局层 contentMin 一致。
	contentColumnMinWidth = 360
)

// ContentColumnProps 是内容列的 props。
type ContentColumnProps struct {
	Stacked bool                // 窄屏覆盖页：不设上限，内容占满
	Label   string              // 无障碍名称（不显示）：内容列定位标签
	Build   func(c *ui.Context) // 内容构建回调
}

// ContentColumn 在第三栏内约束内容宽度并水平居中。
// 用法：各内容区（设置 / 对话 / 联系人详情）用它包一层即可获得统一宽度策略。
func ContentColumn(c *ui.Context, p ContentColumnProps) {
	ui.Row(c).Fill().Justify(ui.Center).Children(func() {
		col := ui.Column(c).FillHeight().MinWidth(contentColumnMinWidth)
		if p.Label != "" {
			col.Label(p.Label)
		}
		// 两档都 Grow(1) 吃满可用宽度；非 stacked 再用 MaxWidth 收敛到舒适上限，
		// 这样内容在 [min,max] 之间随窗口自适应，而不是按内容宽度收缩。
		col.Grow(1)
		if !p.Stacked {
			col.MaxWidth(contentColumnMaxWidth)
		}
		col.Children(func() { p.Build(c) })
	})
}
