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
	// OnSelect 点击行时触发；只切换详情、不自动打开会话（AC-31），由调用方接线。
	OnSelect func(id int64)
}

// ContactListItem 渲染联系人列表的一行：头像 + 名称 + 类型。
// 只展示会话元数据，不读取消息内容。
func ContactListItem(c *ui.Context, p ContactListItemProps) {
	t := c.Theme()
	contact := p.Contact
	selected := p.Selected
	row := ui.Box(c).Height(60).Padding(9, 12).Radius(0).Cursor(ui.CursorPointer).
		Label(contact.Title)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(34, 34).Radius(17).Background(avatarColor(contact.AvatarColor)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, contact.Initial).FontSize(13).TextColor(white)
			})
			ui.Column(c).Gap(2).Children(func() {
				textColor := t.Text
				if selected {
					textColor = t.AccentText
				}
				ui.Text(c, contact.Title).FontSize(14).TextColor(textColor).
					MaxLines(1).Ellipsis("...")
				kind := "私聊"
				if contact.IsGroup {
					kind = "群组"
				}
				// 选中行底色是 Accent，次要文字也要换成 AccentText。
				kindColor := t.TextMuted
				if selected {
					kindColor = t.AccentText
				}
				ui.Text(c, kind).FontSize(11).TextColor(kindColor)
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
	List     *ui.ListState
	OnSelect func(id int64)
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
		// 列表本身不留内边距、行间不留空隙（2026-12-04 用户要求）：
		// 每个 item 是占满全宽的矩形，视觉上整列被行高切成若干格。
		ui.List(c, p.List, len(p.Contacts), func(i int) {
			if i >= len(p.Contacts) {
				return
			}
			ContactListItem(c, ContactListItemProps{
				Contact:  p.Contacts[i],
				Selected: p.Contacts[i].ID == p.SelectedID,
				OnSelect: p.OnSelect,
			})
		}).Grow(1).Padding(0).Gap(0)
	})
}

// ContactInfoPanelProps 是联系人详情面板（现 contactDetail）的 props。
// 宽屏第三列与窄屏覆盖页共用本组件（docs/019 §3.1），Stacked 决定是否显示返回箭头。
type ContactInfoPanelProps struct {
	Contact *view.ContactRow // nil 表示尚未选中联系人
	Stacked bool             // true = 窄屏覆盖页，顶部显示返回箭头（AC-39）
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
				ui.Box(c).Size(64, 64).Radius(32).Background(avatarColor(contact.AvatarColor)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, contact.Initial).FontSize(24).FontWeight(600).TextColor(white)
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

// 向左返回箭头（折线 SVG，不用字符），与 internal/ui layout.go 的 backArrowSVG 相同。
var backArrowSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 18l-6-6 6-6"/></svg>`))

// settingRow 渲染「标签 + 值」行，与 internal/ui settings.go 的 settingRow 像素一致。
func settingRow(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(16).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Width(90)
		ui.Text(c, value).FontSize(13).TextColor(t.Text)
	})
}

func kindLabel(isGroup bool) string {
	if isGroup {
		return "群组"
	}
	return "私聊"
}

// avatarColor 把 0xRRGGBB 转成 mygo 颜色；0 表示未指定，用默认头像色（与 ui 包 colorFromRGB 一致）。
func avatarColor(v uint32) ui.Color {
	if v == 0 {
		return ui.RGB(123, 167, 232)
	}
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

// white 用于头像占位文字。
var white = ui.RGB(255, 255, 255)
