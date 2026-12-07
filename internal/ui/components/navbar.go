package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// NavBarProps 是左侧导航栏的输入。
type NavBarProps struct {
	// 当前用户头像格：AvatarColor/Initial/AvatarPath 与点击回调 OnAvatarClick
	// （进入「设置 → 账号」AC-42）。AvatarSource 为上层注入的本地图片加载器。
	AvatarColor   uint32
	Initial       string
	AvatarPath    string
	AvatarSource  func(path string) ui.ImageSource
	OnAvatarClick func()

	// Active 为当前屏幕，用于标记激活导航项；OnNavigate 在点击导航项时触发。
	Active     view.Screen
	OnNavigate func(view.Screen)
}

// NavBar 渲染左侧固定 72 DIP 导航栏：全宽分格（014），顶部是当前用户头像格，
// 下面依次是会话 / 联系人 / 设置；列底部不再显示在线状态（019 §5-4）。
func NavBar(c *ui.Context, p NavBarProps) {
	t := c.Theme()
	// 第一列只保留右侧 1 DIP 竖边框；格子之间不再画横分隔线
	// （2026-12-04 用户要求：hover 时背景色变化即可，不要分割线）。
	ui.Column(c).Width(72).FillHeight().Background(t.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		NavAvatar(c, NavAvatarProps{
			AvatarColor:  p.AvatarColor,
			Initial:      p.Initial,
			AvatarPath:   p.AvatarPath,
			AvatarSource: p.AvatarSource,
			OnClick:      p.OnAvatarClick,
		})
		NavItem(c, NavItemProps{Label: "会话", Icon: navChatSVG, Active: p.Active == view.ScreenMain,
			OnClick: func() { p.OnNavigate(view.ScreenMain) }})
		NavItem(c, NavItemProps{Label: "联系人", Icon: navContactsSVG, Active: p.Active == view.ScreenContacts,
			OnClick: func() { p.OnNavigate(view.ScreenContacts) }})
		NavItem(c, NavItemProps{Label: "设置", Icon: navSettingsSVG, Active: p.Active == view.ScreenSettings,
			OnClick: func() { p.OnNavigate(view.ScreenSettings) }})
	})
}

// NavAvatarProps 是导航栏顶部头像格的输入。
type NavAvatarProps struct {
	AvatarColor  uint32
	Initial      string
	AvatarPath   string
	AvatarSource func(path string) ui.ImageSource
	OnClick      func()
}

// NavAvatar 渲染第一列顶部的当前用户头像格：72×72 的正方形格内放
// 40×40 圆形首字头像，水平与垂直均居中，点击进入「设置 → 账号」（AC-42）。
func NavAvatar(c *ui.Context, p NavAvatarProps) {
	t := c.Theme()
	cell := ui.Box(c).Width(72).Height(72).Cursor(ui.CursorPointer).
		AlignItems(ui.Center).Justify(ui.Center).
		Label("账户").Tooltip("账户设置")
	if cell.Hovered() {
		cell.Background(t.SurfaceHover)
	}
	cell.Children(func() {
		Avatar(c, AvatarProps{
			Initial: p.Initial,
			Color:   avatarColor(p.AvatarColor),
			Size:    40,
			Source:  loadAvatar(p.AvatarSource, p.AvatarPath),
			Label:   "头像：我",
		})
	})
	if cell.Clicked() && p.OnClick != nil {
		p.OnClick()
	}
}

// NavItemProps 是单个导航格的输入。Icon 为 nil 时只显示文字。
type NavItemProps struct {
	Label   string
	Icon    *ui.SVG
	Active  bool
	OnClick func()
}

// NavItem 渲染导航格（014 AC-41~43 + 2026-12-04 用户反馈）：全宽分格占满 72 DIP 列宽、
// 高 56、无圆角；SVG 图标在左、文字在右，整组左对齐（左距 12 DIP）并垂直居中；
// 激活态不用整格实心 Accent，而用 Accent 的浅色（低透明度）底 + Accent 色图标/文字；
// 格间无底边分隔线。
func NavItem(c *ui.Context, p NavItemProps) {
	t := c.Theme()
	box := ui.Box(c).Width(72).Height(56).Radius(0).Cursor(ui.CursorPointer).
		AlignItems(ui.Start).Justify(ui.Center).Padding(0, 0, 0, 12).Label(p.Label)
	if p.Active {
		box.Background(t.Accent.Alpha(0.14))
	} else if box.Pressed() {
		box.Background(t.SurfacePressed)
	} else if box.Hovered() {
		box.Background(t.SurfaceHover)
	}
	box.Children(func() {
		textColor := t.Text
		if p.Active {
			textColor = t.Accent
		}
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			if p.Icon != nil {
				ui.Icon(c, p.Icon).Size(16, 16).TextColor(textColor).Label(p.Label + "图标")
			}
			ui.Text(c, p.Label).FontSize(13).TextColor(textColor)
		})
	})
	if box.Clicked() && p.OnClick != nil {
		p.OnClick()
	}
}
