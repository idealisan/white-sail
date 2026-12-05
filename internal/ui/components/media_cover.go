package components

// media_cover.go 封面类媒体组件（docs/034 §5.2 / §5.4.1-5.4.3）：
// 图片 / GIF / 视频 / 圆形视频消息共用的封面盒、角标、时间胶囊与四类卡片。
// 布局对齐 Telegram Desktop：媒体满宽贴边、圆角 16、时间胶囊叠媒体右下，
// outgoing 胶囊内含状态勾。P1 为占位渲染，不下载真实缩略图。

import (
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// 尺寸体系（docs/034 §5.2，对齐 tdesktop 的 DIP 数值）。
const (
	mediaMaxWidth       = 430 // 图片上限（maxMediaSize）
	mediaGifMaxWidth    = 320 // GIF / 非圆视频上限（maxGifSize）
	mediaNoteMaxWidth   = 240 // 圆形视频上限（maxVideoMessageSize）
	mediaNoteSize       = 160 // P1 圆形视频占位直径
	mediaStickerMaxSize = 224 // 贴纸上限（maxStickerSize）
	mediaRadiusLarge    = 16  // 媒体气泡 / 媒体块大圆角（bubbleRadiusLarge）
	mediaCaptionPadX    = 11  // caption 左右内边距（msgPadding 11/8）
	mediaCaptionPadY    = 8   // caption 上下内边距
	mediaCaptionSkip    = 5   // 媒体与 caption 间距（mediaInBubbleSkip）
	// mediaCaptionPadR 是最右滚动条留白：caption 右内边距放 14，气泡右下
	// 的 Default 型时间 / 状态勾（右 9 + 宽 ≈ 14）才不会压住文字。
	mediaCaptionPadR   = 14
	mediaNoteMetaWidth = 196 // 圆形视频下方信息行宽度（时长左 / 时间右）
)

// mediaTimeCapsuleProps 是媒体时间胶囊（Image 型，docs/034 §5.3）的输入。
type mediaTimeCapsuleProps struct {
	TimeLabel string
	Outgoing  bool
	Status    view.MessageStatus
	Dark      bool
	// Inside 为 true 时绝对定位到父容器右下（媒体内侧）；false 时随调用方
	// Row 排版（贴纸 incoming 的时间在贴纸右下外侧）。
	Inside bool
}

// mediaTimeCapsule 渲染媒体上的时间胶囊：黑底 33%、全圆角、11 DIP 白字、
// 内缩 12/6；outgoing 胶囊内「时间 + 状态勾」（勾为白色）。
func mediaTimeCapsule(c *ui.Context, p mediaTimeCapsuleProps) {
	if p.TimeLabel == "" {
		return
	}
	box := ui.Box(c).Radius(9).Background(ui.RGBA(0, 0, 0, 0.33)).
		Padding(2, 8).Label("媒体时间胶囊").Role(ui.RoleGroup)
	if p.Inside {
		box.Absolute().Right(12).Bottom(6)
	}
	box.Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			ui.Text(c, p.TimeLabel).FontSize(11).TextColor(white)
			StatusTicks(c, StatusTicksProps{
				Outgoing: p.Outgoing, Status: p.Status, Dark: p.Dark,
				Inline: true, Color: white, Label: "状态勾",
			})
		})
	})
}

// mediaBadge 渲染黑底 33% 的胶囊角标（时长 / GIF），11 DIP 白字。
// 位置由调用方用 Absolute + Left/Top 指定。
func mediaBadge(c *ui.Context, text, label string) ui.Element {
	b := ui.Box(c).Radius(9).Background(ui.RGBA(0, 0, 0, 0.33)).
		Padding(2, 8).Label(label).Role(ui.RoleGroup)
	b.Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(white)
	})
	return b
}

// mediaPlayButton 渲染 44 DIP 中央播放圆钮（黑底 33% + 播放符）。
func mediaPlayButton(c *ui.Context) {
	ui.Box(c).Size(44, 44).Radius(22).Background(ui.RGBA(0, 0, 0, 0.33)).
		AlignItems(ui.Center).Justify(ui.Center).Label("播放图标").Role(ui.RoleImage).
		Children(func() {
			ui.Text(c, "▶").FontSize(16).TextColor(white)
		})
}

// mediaThumbnail 在封面盒内铺满已缓存的缩略图（cover 裁剪，保持圆角与外层一致）。
// 没有缩略图返回 false，调用方回退灰色占位文案。
func mediaThumbnail(c *ui.Context, p MediaProps, radius []float32) bool {
	m := p.Media
	if m == nil || m.ThumbPath == "" || p.ThumbnailSource == nil {
		return false
	}
	src := p.ThumbnailSource(m.ThumbPath)
	if src == nil {
		return false
	}
	img := ui.Image(c, src).Fit(ui.Cover).WidthPercent(100).HeightPercent(100)
	if len(radius) > 0 {
		img.Radius(radius...)
	}
	img.Label("媒体缩略图")
	return true
}

// mediaPlaceholder 渲染封面中央的占位文案（尺寸提示或类型兜底）。
func mediaPlaceholder(c *ui.Context, hint string) {
	ui.Column(c).AlignItems(ui.Center).Gap(4).Label("媒体封面").Role(ui.RoleImage).
		Children(func() {
			if hint != "" {
				ui.Text(c, hint).FontSize(11).TextColor(mediaPlaceholderFG(c))
			}
		})
}

// mediaCoverSize 按宽高比与上限求封面显示宽：宽取 min(maxW, 430*ratio)，
// 宽高未知按 4:3；高度交给 AspectRatio 随可用宽自适应，并收敛到 [100, 430]。
func mediaCoverSize(m *view.MessageMedia, maxW, minW float32) (float32, float32) {
	ratio := float32(4) / 3
	if m != nil && m.Width > 0 && m.Height > 0 {
		ratio = float32(m.Width) / float32(m.Height)
	}
	w := maxW
	if h := w / ratio; h > mediaMaxWidth {
		w = mediaMaxWidth * ratio
	}
	if w < minW {
		w = minW
	}
	if w > maxW {
		w = maxW
	}
	return w, ratio
}

// mediaCoverBubbleWidth 返回「带 caption 的封面气泡」固定宽度：按图片自身
// 宽高比求出的显示宽（不小于 minW），再收敛到图片 / GIF 上限。
// 用户要求（2026-12-05）：气泡收缩到与封面同宽，下方说明文字跟着同宽，
// 不在封面右侧留空隙。
func mediaCoverBubbleWidth(kind view.MessageKind, m *view.MessageMedia) float32 {
	maxW, minW := float32(mediaMaxWidth), float32(100)
	if kind != view.KindPhoto {
		maxW = mediaGifMaxWidth
	}
	w, _ := mediaCoverSize(m, maxW, minW)
	return w
}

// mediaCoverBox 渲染共享封面盒：固定显示宽（mediaCoverSize）、宽高比自适应、
// 圆角按参数、灰底 + 居中占位。调用方在其 Children 内追加角标 / 播放钮 /
// 时间胶囊。
// 在带 caption 的气泡里（气泡已被收缩到封面宽）封面改为撑满可用宽度，
// 否则气泡与封面之间会留下右侧空隙；无气泡时仍按图片自身宽度显示。
func mediaCoverBox(c *ui.Context, p MediaProps, maxW, minW float32, radius []float32, label string) ui.Element {
	m := p.Media
	w, ratio := mediaCoverSize(m, maxW, minW)
	box := ui.Box(c).Width(w).AspectRatio(ratio).MinHeight(100).MaxHeight(mediaMaxWidth)
	if p.ShrinkToCover {
		box.WidthPercent(100).Shrink(0)
	} else {
		box.MaxWidthPercent(100).Shrink(1)
	}
	box = box.Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Clip().Label(label).Role(ui.RoleImage)
	if len(radius) > 0 {
		box.Radius(radius...)
	}
	return box
}

// mediaCoverHint 返回封面占位文案（缩略图尺寸 / 类型兜底）。
func mediaCoverHint(m *view.MessageMedia, fallback string) string {
	if hint := mediaThumbHint(m); hint != "" {
		return hint
	}
	return fallback
}

// mediaCaption 渲染媒体消息的说明文字：padding 11/8、13 DIP、可选中。
// 最右处为滚动条留出 mediaCaptionPadR（气泡内 Default 型时间 / 状态勾在
// 右下，文本在这里换行，避免右边缘越出气泡或压住时间）。
// 气泡高度 = 媒体 + 说明文字（其中封面与说明文字之间留 mediaCaptionSkip 的
// 间距），时间在气泡外对齐气泡底边（docs/034 §5.4.1）。
func mediaCaption(c *ui.Context, p MediaProps) {
	if p.Caption == "" {
		return
	}
	t := c.Theme()
	col := p.CaptionColor
	if col.A == 0 {
		col = t.Text
	}
	// 媒体与说明文字之间的间距用说明文字的上边距（mediaCaptionSkip），
	// 说明文字自己的下 padding 保持 mediaCaptionPadY，气泡右下角才不会被撑高。
	ui.Box(c).Label("媒体说明文字").Padding(mediaCaptionPadY+mediaCaptionSkip, mediaCaptionPadX, mediaCaptionPadY, mediaCaptionPadR).
		Children(func() {
			ui.Text(c, p.Caption).FontSize(13).Selectable().TextColor(col)
		})
}

// mediaPhotoCard 图片：封面占位 + 右下时间胶囊。radius 由调用方按是否在
// 气泡内决定（无气泡四角 16；有 caption 时上圆下方）。
func mediaPhotoCard(c *ui.Context, p MediaProps, radius []float32) {
	m := p.Media
	box := mediaCoverBox(c, p, mediaMaxWidth, 100, radius, "媒体卡片：图片")
	box.Children(func() {
		if !mediaThumbnail(c, p, radius) {
			mediaPlaceholder(c, mediaCoverHint(m, "图片"))
		}
		mediaTimeCapsule(c, mediaTimeCapsuleProps{
			TimeLabel: p.TimeLabel, Outgoing: p.Outgoing, Status: p.Status,
			Dark: c.Theme().Dark, Inside: true,
		})
	})
}

// mediaGIFCard GIF：封面 + 中央播放圆钮 + 左上「GIF（+时长）」角标 + 右下时间胶囊。
func mediaGIFCard(c *ui.Context, p MediaProps, radius []float32) {
	m := p.Media
	box := mediaCoverBox(c, p, mediaGifMaxWidth, 100, radius, "媒体卡片：GIF")
	box.Children(func() {
		withThumb := mediaThumbnail(c, p, radius)
		ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
			mediaPlayButton(c)
			if !withThumb {
				mediaPlaceholder(c, mediaCoverHint(m, "GIF"))
			}
		})
		text := "GIF"
		if d := formatDuration(mediaDuration(m)); d != "" {
			text += " " + d
		}
		mediaBadge(c, text, "角标：GIF").Absolute().Left(12).Top(6)
		mediaTimeCapsule(c, mediaTimeCapsuleProps{
			TimeLabel: p.TimeLabel, Outgoing: p.Outgoing, Status: p.Status,
			Dark: c.Theme().Dark, Inside: true,
		})
	})
}

// mediaVideoCard 视频：封面 + 中央播放圆钮 + 左上时长角标 + 右下时间胶囊。
func mediaVideoCard(c *ui.Context, p MediaProps, radius []float32) {
	m := p.Media
	box := mediaCoverBox(c, p, mediaGifMaxWidth, 100, radius, "媒体卡片：视频")
	box.Children(func() {
		withThumb := mediaThumbnail(c, p, radius)
		ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
			mediaPlayButton(c)
			if !withThumb {
				mediaPlaceholder(c, mediaCoverHint(m, "视频"))
			}
		})
		if d := formatDuration(mediaDuration(m)); d != "" {
			mediaBadge(c, d, "角标：时长").Absolute().Left(12).Top(6)
		}
		mediaTimeCapsule(c, mediaTimeCapsuleProps{
			TimeLabel: p.TimeLabel, Outgoing: p.Outgoing, Status: p.Status,
			Dark: c.Theme().Dark, Inside: true,
		})
	})
}

// mediaVideoNoteCard 圆形视频消息：永远无气泡。圆形画面（直径 160）里只放
// 中央播放圆钮；时长与时间（含状态勾）排在圆形下方一行，左对齐时长、
// 右对齐时间，整体比圆宽一些，视觉上更整洁（docs/034 §5.4.3）。
func mediaVideoNoteCard(c *ui.Context, p MediaProps) {
	m := p.Media
	ui.Column(c).Gap(6).Label("媒体卡片：视频消息").Children(func() {
		circle := ui.Box(c).Size(mediaNoteSize, mediaNoteSize).Radius(mediaNoteSize / 2).
			Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
			Label("视频消息画面").Role(ui.RoleImage)
		circle.Children(func() {
			// 圆形消息的封面同样来自缓存的缩略图（docs/026 §6）：铺满圆形后用
			// 同半径裁切；未命中时保留灰色底，中央播放钮照常显示。
			mediaThumbnail(c, p, []float32{mediaNoteSize / 2})
			mediaPlayButton(c)
		})
		ui.Row(c).Width(mediaNoteMetaWidth).AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Children(func() {
				d := formatDuration(mediaDuration(m))
				if d == "" {
					d = "0:00"
				}
				ui.Box(c).Label("角标：时长").Role(ui.RoleGroup).Children(func() {
					ui.Text(c, d).FontSize(11).TextColor(c.Theme().TextMuted)
				})
				mediaTimeCapsule(c, mediaTimeCapsuleProps{
					TimeLabel: p.TimeLabel, Outgoing: p.Outgoing, Status: p.Status,
					Dark: c.Theme().Dark,
				})
			})
	})
}

// mediaDuration 取媒体时长（秒），nil 安全。
func mediaDuration(m *view.MessageMedia) int {
	if m == nil {
		return 0
	}
	return m.DurationSec
}
