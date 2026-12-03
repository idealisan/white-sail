package ui

import (
	"github.com/egoist/mygo/ui"
)

// contacts 渲染联系人页：只展示会话元数据，不读取或展示消息内容。
func (a *App) contacts(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Grow(1).Background(t.Background).Padding(24, 32).Gap(12).Children(func() {
		ui.Text(c, "联系人").FontSize(20).FontWeight(600).TextColor(t.Text)
		ui.Text(c, "仅展示已缓存会话中的联系人，不包含消息内容").FontSize(12).TextColor(t.TextMuted)

		a.contactList.Key = func(i int) any {
			if i < len(a.state.Contacts) {
				return a.state.Contacts[i].ID
			}
			return i
		}
		ui.List(c, &a.contactList, len(a.state.Contacts), func(i int) {
			if i >= len(a.state.Contacts) {
				return
			}
			a.contactRow(c, a.state.Contacts[i])
		}).Grow(1).Padding(4, 0).Gap(4)
	})
}

func (a *App) contactRow(c *ui.Context, contact ContactRow) {
	t := c.Theme()
	row := ui.Box(c).Height(60).Padding(10, 14).Radius(8).Background(t.Surface).
		Border(1, t.Border).Cursor(ui.CursorPointer)
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(34, 34).Radius(17).Background(colorFromRGB(contact.AvatarColor)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, contact.Initial).FontSize(13).TextColor(white)
			})
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, contact.Title).FontSize(14).TextColor(t.Text).
					MaxLines(1).Ellipsis("...")
				kind := "私聊"
				if contact.IsGroup {
					kind = "群组"
				}
				ui.Text(c, kind).FontSize(11).TextColor(t.TextMuted)
			})
		})
	})
	if row.Clicked() {
		logAction("contacts_select", "chat_id", contact.ID)
		a.handler.OnSelectChat(contact.ID)
		a.handler.OnNavigate(ScreenMain)
	}
}
