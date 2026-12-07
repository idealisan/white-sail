package domain

import (
	"fmt"
	"strings"
)

// 本文件：跨会话的纯函数。充血 Dialog 见 dialog.go。

// ChatTitle 生成会话兜底标题：优先传入标题，为空时用 ID 生成。
func ChatTitle(title string, id int64) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	return fmt.Sprintf("会话 %d", id)
}
