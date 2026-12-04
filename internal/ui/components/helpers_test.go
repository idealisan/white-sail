package components

import (
	"github.com/egoist/mygo/ui"
)

// 测试像素助手 scanPixels / colorDist 与 countText(texts, s) 集中在 leaf_test.go
// （docs/019 §5-6 清理：此前本文件与 leaf_test.go 各复制了一份同名实现）。

// countTextInTester 统计 tester 最近一帧中等于 s 的文本节点个数。
func countTextInTester(t *ui.Tester, s string) int {
	n := 0
	for _, x := range t.Texts() {
		if x == s {
			n++
		}
	}
	return n
}
