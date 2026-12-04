package ui

import (
	"github.com/egoist/mygo/ui"
)

// contactsPane 渲染第二列的联系人列表：只展示会话元数据，不读取消息内容。
func (a *App) contactsPane(c *ui.Context, width float32) {
	t := c.Theme()
	ui.Column(c).Width(width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Column(c).Padding(16, 18).Gap(3).Children(func() {
			ui.Text(c, "联系人").FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Text(c, "已缓存会话中的联系人").FontSize(11).TextColor(t.TextMuted)
		})

		a.contactList.Key = func(i int) any {
			if i < len(a.state.Contacts) {
				return a.state.Contacts[i].ID
			}
			return i
		}
		// 列表本身不留内边距、行间不留空隙（2026-12-04 用户要求）：
		// 每个 item 是占满全宽的矩形，视觉上整列被行高切成若干格。
		ui.List(c, &a.contactList, len(a.state.Contacts), func(i int) {
			if i >= len(a.state.Contacts) {
				return
			}
			a.contactRow(c, a.state.Contacts[i])
		}).Grow(1).Padding(0).Gap(0)
	})
}

func (a *App) contactRow(c *ui.Context, contact ContactRow) {
	t := c.Theme()
	selected := contact.ID == a.state.SelectedContactID
	row := ui.Box(c).Height(60).Padding(9, 12).Radius(0).Cursor(ui.CursorPointer).
		Label(contact.Title)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(contact.AvatarColor)).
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
	if row.Clicked() {
		logAction("contacts_select", "chat_id", contact.ID)
		// 只切换第三列详情，不自动打开会话（AC-31）。
		a.handler.OnSelectContact(contact.ID)
		// 窄屏下第三列作为覆盖页滑入（013）。
		if a.d.mode == modeNarrow {
			a.d.stackContent = true
		}
	}
}

// contactDetail 渲染第三列：联系人资料与「发消息」入口。
// stacked 为 true 时是窄屏覆盖页，顶部显示返回箭头（AC-39）。
func (a *App) contactDetail(c *ui.Context, stacked bool) {
	t := c.Theme()
	contact := a.findContact(a.state.SelectedContactID)
	ui.Scroll(c).Grow(1).Scrollbars(true).Children(func() {
		ui.Column(c).Fill().Padding(28, 32).Gap(14).Children(func() {
			if stacked {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					a.stackBackButton(c, "返回联系人", "content")
				})
			}
			ui.Text(c, "联系人详情").FontSize(20).FontWeight(600).TextColor(t.Text)

			if contact == nil {
				ui.Text(c, "从左侧选择一个联系人查看详情").FontSize(15).TextColor(t.TextMuted).
					Margin(12, 0, 0, 0)
				return
			}

			ui.Row(c).AlignItems(ui.Center).Gap(14).Margin(6, 0, 0, 0).Children(func() {
				ui.Box(c).Size(64, 64).Radius(32).Background(colorFromRGB(contact.AvatarColor)).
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
				if ui.PrimaryButton(c, "发消息").Clicked() {
					logAction("contact_message", "chat_id", contact.ID)
					a.handler.OnSelectChat(contact.ID)
					a.handler.OnNavigate(ScreenMain)
				}
			})

			ui.Box(c).Height(1).Background(t.Border).Margin(10, 0, 0, 0)
			settingRow(c, "类型", kindLabel(contact.IsGroup))
			ui.Text(c, "这里只展示本地缓存中的会话元数据，不读取或展示消息内容。").
				FontSize(12).TextColor(t.TextMuted).Margin(8, 0, 0, 0)
		})
	})
}

func kindLabel(isGroup bool) string {
	if isGroup {
		return "群组"
	}
	return "私聊"
}

func (a *App) findContact(id int64) *ContactRow {
	if id == 0 {
		return nil
	}
	for i := range a.state.Contacts {
		if a.state.Contacts[i].ID == id {
			return &a.state.Contacts[i]
		}
	}
	return nil
}
