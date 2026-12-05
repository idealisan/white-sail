package components

// media_sticker.go 贴纸组件（docs/034 §5.4.5）：永远无气泡；按 Width/Height
// 等比、上限 224，未知回退 160×160；圆角 16 占位 +「贴纸」文案。
// outgoing 的时间胶囊叠贴纸右下内侧（含勾），incoming 由 MessageItem 排在
// 贴纸右下外侧（见 message.go）。

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// mediaStickerSize 按媒体宽高等比求贴纸显示尺寸，上限 224；未知 160×160。
func mediaStickerSize(m *view.MessageMedia) (float32, float32) {
	if m == nil || m.Width <= 0 || m.Height <= 0 {
		return 160, 160
	}
	w, h := float32(m.Width), float32(m.Height)
	if longest := max(w, h); longest > mediaStickerMaxSize {
		scale := mediaStickerMaxSize / longest
		w *= scale
		h *= scale
	}
	return w, h
}

// MediaSticker 渲染贴纸块。outgoing 时把时间胶囊叠到右下内侧。
func MediaSticker(c *ui.Context, p MediaProps) {
	w, h := mediaStickerSize(p.Media)
	box := ui.Box(c).Size(w, h).Radius(mediaRadiusLarge).
		Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Label("媒体卡片：贴纸").Role(ui.RoleImage)
	box.Children(func() {
		ui.Text(c, "贴纸").FontSize(13).TextColor(mediaPlaceholderFG(c))
		if p.Outgoing {
			mediaTimeCapsule(c, mediaTimeCapsuleProps{
				TimeLabel: p.TimeLabel, Outgoing: true, Status: p.Status,
				Dark: c.Theme().Dark, Inside: true,
			})
		}
	})
}
