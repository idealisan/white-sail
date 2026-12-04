package components

import "github.com/egoist/mygo/ui"

// 向左返回箭头（折线 SVG，不用字符），与 internal/ui layout.go 的 backArrowSVG 相同。
// 组件包不能反向依赖 ui 包，故在此集中持有一份。
var backArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`))
