package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// ChatInfoPanelProps 是会话信息面板主体的输入：只需要选中的会话行。
type ChatInfoPanelProps struct {
	Chat *view.ChatRow
}

// ChatInfoPanel 渲染第四列的主体内容（宽屏列与窄屏覆盖页共用，019 §5-4）：
// 大头像、标题、类型，以及若干本地缓存元数据行；不读取消息内容。
func ChatInfoPanel(c *ui.Context, p ChatInfoPanelProps) {
	t := c.Theme()
	chat := p.Chat
	if chat == nil {
		return
	}
	kind := "私聊"
	if chat.IsGroup {
		kind = "群组"
	}
	ui.Box(c).Size(72, 72).Radius(36).Background(colorFromRGB(chat.AvatarColor)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, chat.Initial).FontSize(28).FontWeight(600).TextColor(white)
	})
	ui.Text(c, chat.Title).FontSize(18).FontWeight(600).TextColor(t.Text).
		MaxLines(2).Ellipsis("...")
	ui.Text(c, kind).FontSize(12).TextColor(t.TextMuted)

	// 头像区与设置行之间不画 1 DIP 分割线（2026-12-04 用户反馈：多余）。
	settingRow(c, "类型", kind)
	settingRow(c, "未读", unreadLabel(chat.UnreadCount))
	muteLabel := "否"
	if chat.Muted {
		muteLabel = "是"
	}
	settingRow(c, "免打扰", muteLabel)

	ui.Text(c, "这里只展示本地缓存中的会话元数据，不读取消息内容。").
		FontSize(12).TextColor(t.TextMuted).Margin(8, 0, 0, 0)
}

// settingRow 渲染「标签 + 值」的一行信息。（与 internal/ui/settings.go 的同名私有函数保持一致，
// 组件包无法引用 ui 包的未导出标识符。）
func settingRow(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, value).FontSize(13).TextColor(t.Text)
	})
}

// unreadLabel 把未读数量转成展示文案。（与 internal/ui 的同名私有函数保持一致。）
func unreadLabel(n int) string {
	if n <= 0 {
		return "无"
	}
	return formatCount(n)
}
