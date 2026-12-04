package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// ChatListItemProps 是会话列表一行的输入。
type ChatListItemProps struct {
	Chat     view.ChatRow
	Selected bool
	// OnSelect 在行被点击时触发；日志、事件回抛与窄屏入栈逻辑由调用方在回调里接线。
	OnSelect func()
}

// ChatListItem 渲染一行会话：左侧头像；中间标题（末尾跟免打扰图标）与摘要；
// 右侧上下两行分别是未读数量和时间。
func ChatListItem(c *ui.Context, p ChatListItemProps) {
	t := c.Theme()
	chat := p.Chat
	selected := p.Selected
	row := ui.Box(c).Height(60).Padding(9, 12).Cursor(ui.CursorPointer).Label(chat.Title)
	if selected {
		row.Background(t.Accent)
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			avatarColor := colorFromRGB(chat.AvatarColor)
			avatar := ui.Box(c).Size(38, 38).Radius(19).Background(avatarColor).
				AlignItems(ui.Center).Justify(ui.Center)
			avatar.Children(func() {
				ui.Text(c, chat.Initial).FontSize(15).FontWeight(600).TextColor(white)
			})

			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					titleColor := t.Text
					if selected {
						titleColor = t.AccentText
					}
					ui.Text(c, chat.Title).FontSize(14).FontWeight(600).TextColor(titleColor).
						MaxLines(1).Ellipsis("...").Shrink(1).MinWidth(0)
					MutedIcon(c, chat.Muted, selected)
					if chat.IsGroup {
						badgeBackground, badgeText := t.SurfaceHover, t.TextMuted
						if selected {
							// 选中行底色是 Accent，次要标记也跟着换成 AccentText。
							badgeBackground = t.AccentText.Alpha(0.18)
							badgeText = t.AccentText
						}
						ui.Box(c).Padding(1, 5).Radius(4).Background(badgeBackground).Shrink(0).Children(func() {
							ui.Text(c, "群").FontSize(10).TextColor(badgeText)
						})
					}
				})
				// 选中行底色是 Accent，摘要不能再用 TextMuted，否则对比度不足。
				summaryColor := t.TextMuted
				if selected {
					summaryColor = t.AccentText
				}
				ui.Text(c, chat.LastMessage).FontSize(12).TextColor(summaryColor).
					MaxLines(1).Ellipsis("...")
			})

			ui.Column(c).AlignItems(ui.End).Gap(4).Children(func() {
				if chat.UnreadCount > 0 {
					badgeBackground := t.Danger
					badgeText := white
					if chat.Muted {
						badgeBackground = t.TextMuted
						badgeText = t.Background
					}
					// 胶囊形徽标：宽度随数量文字自适应，长数量不贴边。
					ui.Box(c).MinWidth(18).Height(17).Padding(1, 6).Radius(9).
						Shrink(0).Background(badgeBackground).Label("未读数量").
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, formatCount(chat.UnreadCount)).FontSize(11).TextColor(badgeText)
					})
				} else {
					// 保留未读徽标的高度，让时间始终贴在右下角。
					ui.Box(c).Height(17)
				}
				timeColor := t.TextMuted
				if selected {
					timeColor = t.AccentText
				}
				ui.Text(c, chat.TimeLabel).FontSize(11).TextColor(timeColor)
			})
		})
	})
	if row.Clicked() && p.OnSelect != nil {
		p.OnSelect()
	}
}

// MutedIcon 在标题末尾绘制带斜线的铃铛；非免打扰会话不占位。
// 选中行底色是 Accent，图标改用 AccentText 才看得清。
func MutedIcon(c *ui.Context, muted, selected bool) {
	if !muted {
		return
	}
	t := c.Theme()
	ink := t.TextMuted
	if selected {
		ink = t.AccentText
	}
	icon := ui.Box(c).Size(16, 16).Shrink(0)
	icon.Draw(func(p *ui.Painter, r ui.Rect) {
		var bell ui.Path
		bell.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.72).
			LineTo(r.X+r.W*0.30, r.Y+r.H*0.54).
			QuadTo(r.X+r.W*0.34, r.Y+r.H*0.22, r.X+r.W*0.50, r.Y+r.H*0.22).
			QuadTo(r.X+r.W*0.66, r.Y+r.H*0.22, r.X+r.W*0.70, r.Y+r.H*0.54).
			LineTo(r.X+r.W*0.78, r.Y+r.H*0.72).
			Close()
		p.StrokePath(&bell, 1.3, ink)
		var clapper ui.Path
		clapper.MoveTo(r.X+r.W*0.43, r.Y+r.H*0.82).
			QuadTo(r.X+r.W*0.50, r.Y+r.H*0.90, r.X+r.W*0.57, r.Y+r.H*0.82)
		p.StrokePath(&clapper, 1.3, ink)
		var slash ui.Path
		slash.MoveTo(r.X+r.W*0.16, r.Y+r.H*0.88).
			LineTo(r.X+r.W*0.84, r.Y+r.H*0.12)
		p.StrokePath(&slash, 1.5, ink)
	})
}

// SearchBarProps 是搜索胶囊的输入；Value 指向调用方持有的草稿字符串。
type SearchBarProps struct {
	Value *string
	// OnChange 在输入变化时触发（已写入 *Value），由调用方接线 log/handler。
	OnChange func(query string)
}

// SearchBar 渲染第二列顶部的搜索框：胶囊形（pill），高 36、圆角 18 = 高的一半，
// 左右两侧呈半圆（2026-12-04 用户要求，不再是圆角矩形）。
// Padding 上下 5/7（默认 6/6）：像素实测默认 padding 下文字墨水中心偏下 1 DIP
// （line box 居中但 baseline 偏下），上减 1、下加 1 正好抵消（2026-12-04 修订）。
func SearchBar(c *ui.Context, p SearchBarProps) {
	value := p.Value
	if value == nil {
		value = new(string)
	}
	search := ui.TextInput(c, value).Placeholder("搜索会话...").Grow(1).Height(36).Radius(18).
		Padding(5, 10, 7, 10).Label("搜索会话")
	if search.Changed() && p.OnChange != nil {
		p.OnChange(*value)
	}
}

// ChatListPanelProps 是会话列表面板（第二列）的输入。
type ChatListPanelProps struct {
	Width      float32
	List       *ui.ListState // 虚拟列表状态由调用方持有，组件每帧设置 Key
	Chats      []view.ChatRow
	SelectedID int64
	// Query/Filter 指向调用方持有的草稿；OnSearch/OnFilter 在变化时触发。
	Query    *string
	OnSearch func(query string)
	Filter   *int
	OnFilter func(filter view.ChatFilter)
	// OnSelectChat 在某一行被点击时触发（携带会话 ID）。
	OnSelectChat func(id int64)
}

// ChatListPanel 渲染第二列：搜索框 + 过滤段 + 会话虚拟列表（019 §5-3）。
func ChatListPanel(c *ui.Context, p ChatListPanelProps) {
	t := c.Theme()
	filter := p.Filter
	if filter == nil {
		filter = new(int)
	}
	ui.Column(c).Width(p.Width).FillHeight().Background(t.Background).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(10, 10, 6, 10).Children(func() {
			SearchBar(c, SearchBarProps{Value: p.Query, OnChange: p.OnSearch})
		})
		ui.Row(c).Padding(0, 10, 10, 10).Children(func() {
			seg := ui.Segmented(c, filter, "全部", "未读", "群组").Label("会话过滤")
			if seg.Changed() && p.OnFilter != nil {
				p.OnFilter(view.ChatFilter(*filter))
			}
		})

		if p.List != nil {
			p.List.Key = func(i int) any {
				if i < len(p.Chats) {
					return p.Chats[i].ID
				}
				return i
			}
		}
		ui.List(c, p.List, len(p.Chats), func(i int) {
			if i >= len(p.Chats) {
				return
			}
			chat := p.Chats[i]
			ChatListItem(c, ChatListItemProps{
				Chat:     chat,
				Selected: chat.ID == p.SelectedID,
				OnSelect: func() {
					if p.OnSelectChat != nil {
						p.OnSelectChat(chat.ID)
					}
				},
			})
		}).Grow(1)
	})
}

// formatCount 把未读数量格式化为紧凑文案（10K/2.5M/1B）。
// （与 internal/ui 的同名私有助手保持一致，组件包无法引用 ui 包的未导出标识符。）
func formatCount(n int) string {
	if n < 0 {
		return ""
	}
	switch {
	case n >= 1_000_000_000:
		return formatCompact(n, 1_000_000_000, "B")
	case n >= 1_000_000:
		return formatCompact(n, 1_000_000, "M")
	case n >= 10_000:
		return formatCompact(n, 1_000, "K")
	}
	return itoa(n)
}

func formatCompact(n, unit int, suffix string) string {
	whole := n / unit
	remainder := n % unit
	if remainder > 0 && whole < 10 {
		decimal := remainder * 10 / unit
		if decimal > 0 {
			return itoa(whole) + "." + itoa(decimal) + suffix
		}
	}
	return itoa(whole) + suffix
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
