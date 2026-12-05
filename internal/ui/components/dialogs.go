package components

// 通用设置弹层（docs/034 扩展）：确认框与选择列表。
//
// 这些组件用 ui.Local 把"打开状态"绑定到调用方提供的 anchor 元素上，
// 跨帧保持、元素移除时自动清理。各分组组件在自己的入口条目旁调用即可，
// 无需上层 state 参与，从而把"点击 → 弹层 → 确认/选择"的闭环做完整。
import (
	"github.com/egoist/mygo/ui"
)

// ConfirmDialog 渲染一个二次确认弹层。anchor 是触发入口的元素（用于绑定打开状态，
// 调用方应在入口的 Clicked() 里设置返回的 open 指针）；title/text 为标题与说明，
// confirmText 为确认按钮文案（默认「确定」），onConfirm 在确认时调用。
//
// 用法：
//
//	open := ConfirmDialogOpen(entry, "clear-exc")
//	if entry.Clicked() { *open = true }
//	ConfirmDialog(c, open, "清除例外", "确定清除所有例外？", "清除", func(){ ... })
func ConfirmDialogOpen(anchor ui.Element, key string) *bool {
	return ui.Local(anchor, "confirm-"+key, func() bool { return false })
}

// ConfirmDialog 在 open 为真时显示确认弹层。
func ConfirmDialog(c *ui.Context, open *bool, title, text, confirmText string, danger bool, onConfirm func()) {
	if open == nil {
		return
	}
	t := c.Theme()
	if confirmText == "" {
		confirmText = "确定"
	}
	ui.Modal(c, open, func() {
		ui.Column(c).Width(360).Gap(14).Children(func() {
			ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
			if text != "" {
				ui.Text(c, text).FontSize(13).TextColor(t.TextMuted)
			}
			ui.Row(c).Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "取消").Label("confirm-cancel").Clicked() {
					*open = false
				}
				confirm := ui.Button(c, confirmText).Label("confirm-ok")
				if danger {
					confirm.TextColor(t.Danger)
				}
				if confirm.Clicked() {
					*open = false
					if onConfirm != nil {
						onConfirm()
					}
				}
			})
		})
	})
}

// ConfirmEntry 渲染一个入口条目，点击弹出二次确认框，确认后调用 onConfirm。
// 用于"解除屏蔽 / 断开 / 删除"等破坏性操作，替代只写标记值的死入口（审计批次3）。
// anchor 用外层容器的 ui.Local 绑定打开状态。
func ConfirmEntry(c *ui.Context, key, title, subtitle, label, trailing string, confirmTitle, confirmText, confirmBody string, danger bool, onConfirm func()) {
	anchor := ui.Column(c).Fill()
	open := ui.Local(anchor, "confirm-entry-"+key, func() bool { return false })
	anchor.Children(func() {
		SettingItem(c, SettingItemProps{
			Title: title, Subtitle: subtitle, Label: label, Trailing: trailing,
			OnClick: func() { *open = true },
		})
	})
	ConfirmDialog(c, open, confirmTitle, confirmBody, confirmText, danger, onConfirm)
}

// InfoDialog 显示一个纯提示弹层（单「知道了」按钮）。用于本客户端暂不具备
// 平台/服务端能力的功能，点入口给出明确说明，而不是做成点了没反应的死入口。
func InfoDialog(c *ui.Context, open *bool, title, text string) {
	if open == nil {
		return
	}
	t := c.Theme()
	ui.Modal(c, open, func() {
		ui.Column(c).Width(360).Gap(14).Children(func() {
			ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
			if text != "" {
				ui.Text(c, text).FontSize(13).TextColor(t.TextMuted)
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.Button(c, "知道了").Label("info-ok").Clicked() {
					*open = false
				}
			})
		})
	})
}

// InfoEntry 渲染一个入口条目，点击弹出说明弹层（暂不支持的功能）。
func InfoEntry(c *ui.Context, key, title, subtitle, trailing, infoTitle, infoText string) {
	anchor := ui.Column(c).Fill()
	open := ui.Local(anchor, "info-entry-"+key, func() bool { return false })
	anchor.Children(func() {
		SettingItem(c, SettingItemProps{
			Title: title, Subtitle: subtitle, Label: "info-entry-" + key, Trailing: trailing,
			OnClick: func() { *open = true },
		})
	})
	InfoDialog(c, open, infoTitle, infoText)
}

// pickState 是选择弹层的跨帧状态。
type pickState struct {
	Open bool
}

// PickDialogOpen 绑定选择弹层的打开状态到 anchor 元素。
func PickDialogOpen(anchor ui.Element, key string) *bool {
	return ui.Local(anchor, "pick-"+key, func() bool { return false })
}

// PickDialog 在 open 为真时显示一个选择列表弹层，点某项调用 onPick(i) 并关闭。
// items 为待选项的显示文案。
func PickDialog(c *ui.Context, open *bool, title string, items []string, onPick func(i int)) {
	if open == nil {
		return
	}
	t := c.Theme()
	ui.Modal(c, open, func() {
		ui.Column(c).Width(360).Gap(10).Children(func() {
			ui.Text(c, title).FontSize(18).FontWeight(600).TextColor(t.Text)
			ui.Column(c).Gap(2).Children(func() {
				for i, item := range items {
					i := i
					row := ui.Row(c).Fill().Height(44).Padding(0, 12).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Label("pick-item-" + item)
					if row.Hovered() {
						row.Background(t.SurfaceHover)
					}
					row.Children(func() {
						ui.Text(c, item).FontSize(14).TextColor(t.Text)
					})
					if row.Clicked() {
						*open = false
						if onPick != nil {
							onPick(i)
						}
					}
				}
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.Button(c, "取消").Label("pick-cancel").Clicked() {
					*open = false
				}
			})
		})
	})
}

// passwordDialogState 是密码输入弹层的跨帧状态；密码只在内存，不落库。
type passwordDialogState struct {
	Open  bool
	Pass  string
	Pass2 string
	Error string
}

// PasswordDialogOpen 绑定密码弹层的状态到 anchor 元素。
func PasswordDialogOpen(anchor ui.Element, key string) *passwordDialogState {
	return ui.Local(anchor, "pwd-"+key, func() passwordDialogState { return passwordDialogState{} })
}

// PasswordDialogProps 描述密码输入弹层。
type PasswordDialogProps struct {
	Title                     string                  // 弹层标题
	About                     string                  // 说明文字（可选）
	Confirm                   bool                    // 是否要第二栏「再次输入密码」
	Action                    string                  // 主按钮文案（如「创建密码」「解锁」）
	InputLabel                string                  // 第一个密码框的无障碍标签前缀
	InputLabel2               string                  // 第二栏标签前缀（Label2 非空时显示第二栏）
	Placeholder, Placeholder2 string                  // 两个输入框的占位提示（空则用默认文案）
	Label2                    string                  // 第二个输入框上方的说明文字（可选，非空即显示第二栏）
	OnSubmit                  func(pass string) error // 提交回调；返回非 nil 表示失败，错误显示在弹层内
}

// PasswordDialog 渲染一个居中的密码输入弹层：图标、标题、说明、密码框（可带确认）、
// 错误提示、居中主按钮。提交成功时关闭并清空输入；失败时保留并显示错误。
// 对齐 Telegram Desktop 本地密码/云密码的"独占输入"交互，而非把表单塞进设置行。
func PasswordDialog(c *ui.Context, st *passwordDialogState, p PasswordDialogProps) {
	if st == nil {
		return
	}
	t := c.Theme()
	ui.Modal(c, &st.Open, func() {
		ui.Column(c).Width(360).Gap(14).Children(func() {
			ui.Box(c).Width(48).Height(48).Radius(12).AlignSelf(ui.Center).
				Background(t.Surface).Border(1, t.Border)
			ui.Text(c, p.Title).FontSize(18).FontWeight(600).TextColor(t.Text).
				TextAlign(ui.Center)
			if p.About != "" {
				ui.Text(c, p.About).FontSize(12).TextColor(t.TextMuted).
					TextAlign(ui.Center).MaxLines(0)
			}
			ui.Column(c).Gap(8).Children(func() {
				ph := p.Placeholder
				if ph == "" {
					ph = "输入密码"
				}
				ui.TextInput(c, &st.Pass).Password().Placeholder(ph).
					FillWidth().MinHeight(40).Label("pwd-input-" + p.InputLabel)
				if p.Confirm || p.Label2 != "" {
					ph2 := p.Placeholder2
					if ph2 == "" {
						ph2 = "再次输入密码"
					}
					if p.Label2 != "" {
						ui.Text(c, p.Label2).FontSize(12).TextColor(t.TextMuted)
					}
					ui.TextInput(c, &st.Pass2).Password().Placeholder(ph2).
						FillWidth().MinHeight(40).Label("pwd-input-" + p.InputLabel2)
				}
			})
			if st.Error != "" {
				ui.Text(c, st.Error).FontSize(12).TextColor(t.Danger).Label("pwd-error")
			}
			ui.Row(c).Justify(ui.End).Gap(10).Children(func() {
				if ui.Button(c, "取消").Label("pwd-cancel").Clicked() {
					st.Open = false
					st.Pass, st.Pass2, st.Error = "", "", ""
				}
				if ui.Button(c, p.Action).Label("pwd-submit").Clicked() {
					var err error
					if p.Confirm && st.Pass != st.Pass2 {
						st.Error = "两次输入的密码不一致"
					} else if err = p.OnSubmit(st.Pass); err != nil {
						st.Error = err.Error()
					} else {
						st.Open = false
						st.Pass, st.Pass2, st.Error = "", "", ""
					}
				}
			})
		})
	})
}
