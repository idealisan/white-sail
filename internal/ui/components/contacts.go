// Package components 存放可复用的纯渲染组件（docs/019）：
// 组件 = 纯函数 func Xxx(c *ui.Context, p XxxProps)，props 为不可变数据 + OnXxx 回调，
// 不依赖 *App，主题从 c.Theme() 取，组件自身不留跨帧可变状态（019 §8）。
package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// ContactListItemProps 是联系人列表行的 props（现 contactRow，docs/019 §3.2）。
type ContactListItemProps struct {
	Contact  view.ContactRow
	Selected bool
	// AvatarSource 是上层注入的本地头像加载器；nil 时回退首字母占位。
	AvatarSource func(path string) ui.ImageSource
	// OnSelect 点击行时触发；只切换详情、不自动打开会话（AC-31），由调用方接线。
	OnSelect func(id int64)
}

// ContactListItem 渲染联系人列表的一行：整栏矩形 + 底部分隔线，头像 + 名称 + 类型。
// 只展示会话元数据，不读取消息内容。
func ContactListItem(c *ui.Context, p ContactListItemProps) {
	t := c.Theme()
	contact := p.Contact
	selected := p.Selected
	row := ui.Box(c).Height(64).Padding(10, 14).Radius(0).Cursor(ui.CursorPointer).
		Label(contact.Title).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	primary := t.Text
	secondary := t.TextMuted
	if selected {
		row.Background(t.Accent)
		primary, secondary = t.AccentText, t.AccentText.Alpha(0.82)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			Avatar(c, AvatarProps{
				Initial: contact.Initial,
				Color:   avatarColor(contact.AvatarColor),
				Size:    38,
				Source:  loadAvatar(p.AvatarSource, contact.AvatarPath),
				Label:   "头像：" + contact.Title,
			})
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, contact.Title).FontSize(14).TextColor(primary).
					MaxLines(1).Ellipsis("...")
				kind := "私聊"
				if contact.IsGroup {
					kind = "群组"
				}
				ui.Text(c, kind).FontSize(11).TextColor(secondary)
			})
		})
	})
	if row.Clicked() && p.OnSelect != nil {
		p.OnSelect(contact.ID)
	}
}

// ContactListPanelProps 是联系人列表面板（第二列，现 contactsPane）的 props。
// 联系人页没有搜索框 / 过滤段，标题 + 虚拟列表即面板全部内容。
type ContactListPanelProps struct {
	Width      float32
	Contacts   []view.ContactRow
	SelectedID int64
	// List 是虚拟列表状态，由调用方持有并跨帧复用（019 §8：组件自身不留跨帧可变状态）。
	List *ui.ListState
	// Scroll 是列表的滚动状态，用于弹性回弹判断是否已在顶部/底部。
	Scroll *ui.ScrollState
	// Elastic 是弹性滚动状态（越界回弹）；nil 时不做弹性。
	Elastic      *ElasticScrollState
	AvatarSource func(path string) ui.ImageSource
	OnSelect     func(id int64)
}

// ContactListPanel 渲染第二列的联系人列表：标题区 + 虚拟列表。
func ContactListPanel(c *ui.Context, p ContactListPanelProps) {
	t := c.Theme()
	ui.Column(c).Width(p.Width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(16, 18).Gap(3).Children(func() {
			ui.Text(c, "联系人").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "已缓存会话中的联系人").FontSize(11).TextColor(t.TextMuted)
		})

		p.List.Key = func(i int) any {
			if i < len(p.Contacts) {
				return p.Contacts[i].ID
			}
			return i
		}
		renderList := func(c *ui.Context) {
			// 列表本身不留内边距、行间不留空隙（2026-12-04 用户要求）：
			// 每个 item 是占满全宽的矩形，视觉上整列被行高切成若干格。
			list := ui.List(c, p.List, len(p.Contacts), func(i int) {
				if i >= len(p.Contacts) {
					return
				}
				ContactListItem(c, ContactListItemProps{
					Contact:      p.Contacts[i],
					Selected:     p.Contacts[i].ID == p.SelectedID,
					AvatarSource: p.AvatarSource,
					OnSelect:     p.OnSelect,
				})
			}).Grow(1).Padding(0).Gap(0)
			if p.Scroll != nil {
				list.TrackScroll(p.Scroll)
			}
		}
		// 有弹性状态时套一层越界回弹；否则直接渲染。
		if p.Elastic != nil {
			ElasticScroll(c, ElasticScrollProps{State: p.Elastic, Scroll: p.Scroll, Child: renderList})
		} else {
			renderList(c)
		}
	})
}

// ContactInfoPanelProps 是联系人详情面板（现 contactDetail）的 props。
// 宽屏第三列与窄屏覆盖页共用本组件（docs/019 §3.1），Stacked 决定是否显示返回箭头。
type ContactInfoPanelProps struct {
	Contact *view.ContactRow // nil 表示尚未选中联系人
	Stacked bool             // true = 窄屏覆盖页，顶部显示返回箭头（AC-39）
	// AvatarSource 是上层注入的本地头像加载器。
	AvatarSource func(path string) ui.ImageSource
	// OnClose 窄屏覆盖页返回箭头。
	OnClose func()
	// OnSendMessage 「发消息」按钮：进入对应会话。
	OnSendMessage func(id int64)
}

// ContactInfoPanel 渲染联系人详情：头像 + 名称 + 类型 + 「发消息」入口 + 设置行。
// 只展示本地缓存中的会话元数据，不读取或展示消息内容。
func ContactInfoPanel(c *ui.Context, p ContactInfoPanelProps) {
	t := c.Theme()
	contact := p.Contact
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
			if p.Stacked {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					stackBackButton(c, "返回联系人", p.OnClose)
				})
			}
			ui.Text(c, "联系人详情").FontSize(20).FontWeight(600).TextColor(t.Text)

			if contact == nil {
				ui.Text(c, "从左侧选择一个联系人查看详情").FontSize(15).TextColor(t.TextMuted).
					Margin(12, 0, 0, 0)
				return
			}

			ui.Row(c).AlignItems(ui.Center).Gap(14).Margin(6, 0, 0, 0).Children(func() {
				Avatar(c, AvatarProps{
					Initial: contact.Initial,
					Color:   avatarColor(contact.AvatarColor),
					Size:    64,
					Source:  loadAvatar(p.AvatarSource, contact.AvatarPath),
					Label:   "头像：" + contact.Title,
				})
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, contact.Title).FontSize(19).FontWeight(600).TextColor(t.Text).
						MaxLines(2).Ellipsis("...")
					kind := "私聊联系人"
					if contact.IsGroup {
						kind = "群组联系人"
					}
					ui.Text(c, kind).FontSize(12).TextColor(t.TextMuted)
				})
			})

			ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() {
				if ui.PrimaryButton(c, "发消息").Clicked() && p.OnSendMessage != nil {
					p.OnSendMessage(contact.ID)
				}
			})

			ui.Box(c).Height(1).Background(t.Border).Margin(10, 0, 0, 0)
			settingRow(c, "类型", kindLabel(contact.IsGroup))
			ui.Text(c, "这里只展示本地缓存中的会话元数据，不读取或展示消息内容。").
				FontSize(12).TextColor(t.TextMuted).Margin(8, 0, 0, 0)
		})
	})
}

// stackBackButton 渲染栈式覆盖页左上角的返回箭头按钮（AC-39），
// 与 internal/ui 的 stackBackButton 像素一致，点击通过 onClose 回调冒泡。
func stackBackButton(c *ui.Context, label string, onClose func()) {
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
	if b.Clicked() && onClose != nil {
		onClose()
	}
}

func kindLabel(isGroup bool) string {
	if isGroup {
		return "群组"
	}
	return "私聊"
}
