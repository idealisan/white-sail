package components

import "github.com/egoist/mygo/ui"

// avatarWhite 是头像首字母的文字颜色（对应 internal/ui 原来的 white）。
var avatarWhite = ui.RGB(255, 255, 255)

// Avatar 渲染纯色圆 + 首字母头像（从 mainwindow.go 的 messageAvatar / navAvatar
// 提炼，docs/019 §5-1）：圆角 = Size/2，首字白色加粗居中。
// 底色与首字由调用方通过 props 传入（如自己的消息固定蓝底「我」）；
// 群组/频道省略头像但保留的空位不在本组件内处理。
func Avatar(c *ui.Context, p AvatarProps) {
	box := ui.Box(c).Size(p.Size, p.Size).Radius(p.Size / 2).Background(p.Color).
		AlignItems(ui.Center).Justify(ui.Center)
	box.Children(func() {
		ui.Text(c, p.Initial).FontSize(avatarFontSize(p.Size)).FontWeight(600).TextColor(avatarWhite)
	})
}

// avatarFontSize 按头像边长取首字字号：现有各调用点（40→16、38→15、34→13、
// 72→28）恰好都等于 Size*0.4 向下取整，照此推导保证迁移后像素不变。
func avatarFontSize(size float32) float32 {
	return float32(int(size * 0.4))
}
