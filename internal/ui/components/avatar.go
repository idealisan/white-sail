package components

import "github.com/egoist/mygo/ui"

// avatarWhite 是头像首字母的文字颜色（对应 internal/ui 原来的 white）。
var avatarWhite = ui.RGB(255, 255, 255)

// Avatar 渲染圆形头像（docs/019 §5-1）：优先显示本地真实图片（圆形裁剪），
// 没有图片或解码失败时回退纯色圆 + 首字母。
// 底色、首字与图片来源由调用方通过 props 传入；群组/频道省略头像但保留的
// 空位不在本组件内处理。
func Avatar(c *ui.Context, p AvatarProps) {
	box := ui.Box(c).Size(p.Size, p.Size).Radius(p.Size / 2).Background(p.Color).
		AlignItems(ui.Center).Justify(ui.Center)
	if p.Label != "" {
		box.Label(p.Label)
	}
	if p.Source != nil {
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Clip(r, r.W/2, func() {
				pt.Image(p.Source, r, ui.Cover)
			})
		})
		// mygo 只有在元素有子节点时才执行 Draw 回调；空 Children 不会绘制。
		// 放一个透明占位子节点触发图片绘制。
		box.Children(func() {
			ui.Box(c).Size(1, 1).Background(ui.RGBA(0, 0, 0, 0))
		})
		return
	}
	if p.Initial != "" {
		box.Children(func() {
			ui.Text(c, p.Initial).FontSize(avatarFontSize(p.Size)).FontWeight(600).TextColor(avatarWhite)
		})
	}
}

// avatarFontSize 按头像边长取首字字号：现有各调用点（40→16、38→15、34→13、
// 72→28）恰好都等于 Size*0.4 向下取整，照此推导保证迁移后像素不变。
func avatarFontSize(size float32) float32 {
	return float32(int(size * 0.4))
}

// loadAvatar 调用上层注入的图片加载器；未注入或路径为空时返回 nil，
// 由 Avatar 回退首字母占位。
func loadAvatar(load func(path string) ui.ImageSource, path string) ui.ImageSource {
	if load == nil || path == "" {
		return nil
	}
	return load(path)
}
