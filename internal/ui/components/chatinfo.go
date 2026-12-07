package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// ChatInfoPanelProps 是会话信息面板主体的输入：只需要选中的会话行。
type ChatInfoPanelProps struct {
	Chat *view.ChatRow
	// AvatarSource 是上层注入的本地头像加载器。
	AvatarSource func(path string) ui.ImageSource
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
	Avatar(c, AvatarProps{
		Initial: chat.Initial,
		Color:   avatarColor(chat.AvatarColor),
		Size:    72,
		Source:  loadAvatar(p.AvatarSource, chat.AvatarPath),
		Label:   "头像：" + chat.Title,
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

// unreadLabel 把未读数量转成展示文案。（与 internal/ui 的同名私有函数保持一致。）
func unreadLabel(n int) string {
	if n <= 0 {
		return "无"
	}
	return formatCount(n)
}

// ChatInfoColumnProps 是宽屏第四列（会话信息）的输入。
type ChatInfoColumnProps struct {
	Chat         *view.ChatRow
	AvatarSource func(string) ui.ImageSource
	// OnClose 在点击「关闭」按钮时触发。
	OnClose func()
}

// ChatInfoColumn 渲染宽屏（W ≥ 1112）下的第四列：作为普通布局列固定 340 DIP，
// 第三列自动收窄（AC-37）；保留「关闭」按钮。
func ChatInfoColumn(c *ui.Context, p ChatInfoColumnProps) {
	chat := p.Chat
	if chat == nil {
		return
	}
	t := c.Theme()
	// BorderWidth 是 CSS 顺序 (top,right,bottom,left)：只画左侧竖边框 (0,0,0,1)，
	// 与其他三列一样只有列间竖线、没有顶部线。
	col := ui.Column(c).Width(DetailW).FillHeight().Background(t.Surface).
		BorderWidth(0, 0, 0, 1).BorderColor(t.Border).Padding(22, 24).Gap(14)
	col.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "会话信息").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c).Grow(1)
			if ui.Button(c, "关闭").Clicked() {
				p.OnClose()
			}
		})
		ChatInfoPanel(c, ChatInfoPanelProps{Chat: chat, AvatarSource: p.AvatarSource})
	})
}

// ChatInfoStackPageProps 是窄屏第四列覆盖页的输入。
type ChatInfoStackPageProps struct {
	Chat         *view.ChatRow
	PageW        float32
	AvatarSource func(string) ui.ImageSource
	// StackSlide 由调用方提供，负责覆盖页滑入/滑出动画。
	StackSlide func(page ui.Element, pageW float32)
	// BackButton 由调用方提供，负责渲染返回按钮（含日志与关闭动画）。
	BackButton func(c *ui.Context, label string)
	// OnBack 在按 ESC 时触发。
	OnBack func()
}

// ChatInfoStackPage 渲染窄屏下的第四列覆盖页：从右侧滑入，左上角为返回箭头
// （AC-38/39/40）。
func ChatInfoStackPage(c *ui.Context, p ChatInfoStackPageProps) {
	chat := p.Chat
	if chat == nil {
		return
	}
	t := c.Theme()
	ui.Overlay(c, func() {
		page := ui.Column(c).Width(p.PageW).Absolute().Top(0).Bottom(0).Right(0).
			Background(t.Surface).BorderWidth(0, 0, 0, 1).BorderColor(t.Border). // 左侧竖边框，无顶部线
			Padding(22, 24).Gap(14)
		p.StackSlide(page, p.PageW)
		page.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				p.BackButton(c, "返回会话")
				ui.Text(c, "会话信息").FontSize(18).FontWeight(600).TextColor(t.Text)
			})
			ChatInfoPanel(c, ChatInfoPanelProps{Chat: chat, AvatarSource: p.AvatarSource})
		})
		if page.OverlayShortcut(0, ui.KeyEscape) {
			p.OnBack()
		}
	})
}
