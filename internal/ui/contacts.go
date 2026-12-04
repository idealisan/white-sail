package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/ui/components"
)

// contactsPane 渲染第二列的联系人列表：只展示会话元数据，不读取消息内容。
// 薄包装器：委托给 components.ContactListPanel（docs/019 §5 第4步）。
func (a *App) contactsPane(c *ui.Context, width float32) {
	components.ContactListPanel(c, components.ContactListPanelProps{
		Width:        width,
		Contacts:     a.state.Contacts,
		SelectedID:   a.state.SelectedContactID,
		List:         &a.contactList,
		Scroll:       &a.contactScroll,
		Elastic:      &a.contactElastic,
		AvatarSource: a.avatarSource,
		OnSelect:     a.onSelectContact,
	})
}

// onSelectContact 联系人行点击的接线：只切换第三列详情，不自动打开会话（AC-31）。
func (a *App) onSelectContact(id int64) {
	logAction("contacts_select", "chat_id", id)
	// 只切换第三列详情，不自动打开会话（AC-31）。
	a.handler.OnSelectContact(id)
	// 窄屏下第三列作为覆盖页滑入（013）。
	if a.d.mode == modeNarrow {
		a.d.stackContent = true
	}
}

// contactRow 薄包装器：委托给 components.ContactListItem（docs/019 §5 第4步）。
func (a *App) contactRow(c *ui.Context, contact ContactRow) {
	components.ContactListItem(c, components.ContactListItemProps{
		Contact:      contact,
		Selected:     contact.ID == a.state.SelectedContactID,
		AvatarSource: a.avatarSource,
		OnSelect:     a.onSelectContact,
	})
}

// contactDetail 渲染第三列：联系人资料与「发消息」入口。
// stacked 为 true 时是窄屏覆盖页，顶部显示返回箭头（AC-39）。
// 薄包装器：委托给 components.ContactInfoPanel（docs/019 §5 第4步），
// 宽屏第三列与窄屏覆盖页共用该组件。
func (a *App) contactDetail(c *ui.Context, stacked bool) {
	components.ContactInfoPanel(c, components.ContactInfoPanelProps{
		Contact:      a.findContact(a.state.SelectedContactID),
		Stacked:      stacked,
		AvatarSource: a.avatarSource,
		OnClose: func() {
			logAction("stack_back", "source", "button", "kind", "content")
			a.requestStackClose("content")
		},
		OnSendMessage: func(id int64) {
			logAction("contact_message", "chat_id", id)
			a.handler.OnSelectChat(id)
			a.handler.OnNavigate(ScreenMain)
		},
	})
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
