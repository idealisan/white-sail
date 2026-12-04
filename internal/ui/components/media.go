package components

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// media.go 按 view.MessageRow.Kind 渲染富媒体内容块（018 任务 B / 019 §7 / 028 §6）。
// 有本地缩略图（ThumbPath / ThumbSource）时显示真实图片，否则回退占位卡片；
// 语音显示波形条，文件显示下载按钮。组件为纯渲染函数，主题一律从 c.Theme() 取；
// 媒体数据来自 view 层与 props（本地路径/回调由上层注入），不复制结构。

// mediaCardWidth 是富媒体内容块的固定宽度（DIP，018-B）：气泡总宽度再加
// 左右 padding 由 MessageItem/Bubble 换算，媒体气泡不走文本气泡的自动占宽。
const mediaCardWidth = 240

// mediaAudioBarHeight 是语音/音频条固定高度（DIP，028 §6）：不随文件名长短或
// 波形采样数变化，且不超过 mediaCardWidth 宽的气泡内容区。
const mediaAudioBarHeight = 40

// isMediaKind 判断 Kind 是否为富媒体类型（零值 / KindText 走现有纯文本气泡）。
func isMediaKind(k view.MessageKind) bool {
	switch k {
	case view.KindPhoto, view.KindAudio, view.KindVoice, view.KindVideo, view.KindVideoNote,
		view.KindFile, view.KindLink, view.KindSticker, view.KindGIF, view.KindLocation,
		view.KindContact, view.KindPoll, view.KindDice, view.KindGame, view.KindStory,
		view.KindOther:
		return true
	}
	return false
}

// MediaBlock 渲染媒体内容块：按 Kind 分支的媒体卡片 + 下方 caption。
// 内容区宽度固定 mediaCardWidth，由外层 Bubble 的 FixedWidth 撑开气泡。
func MediaBlock(c *ui.Context, p MediaProps) {
	t := c.Theme()
	m := p.Media
	if m == nil {
		m = &view.MessageMedia{}
	}
	ui.Column(c).Width(mediaCardWidth).Gap(6).Children(func() {
		switch p.Kind {
		case view.KindPhoto:
			mediaPhoto(c, p, m)
		case view.KindVideo, view.KindVideoNote:
			mediaVideo(c, p, m)
		case view.KindAudio, view.KindVoice:
			mediaAudioBar(c, p, m)
		case view.KindFile:
			mediaFileRow(c, p, m)
		case view.KindLink:
			mediaLinkCard(c, m)
		default:
			mediaGenericBlock(c, mediaKindLabel(p.Kind), mediaThumbHint(m))
		}
		if p.Caption != "" {
			captionColor := p.CaptionColor
			if captionColor.A == 0 {
				captionColor = t.Text
			}
			ui.Text(c, p.Caption).FontSize(13).Selectable().TextColor(captionColor)
		}
	})
}

// mediaPlaceholderBG/FG 是占位块（图片/视频封面、链接封面）的灰色底与文字色，
// 浅 / 深色主题各一套，保证占位块在气泡内可辨识。
func mediaPlaceholderBG(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return ui.RGB(52, 54, 62)
	}
	return ui.RGB(228, 229, 233)
}

func mediaPlaceholderFG(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return ui.RGB(150, 154, 164)
	}
	return ui.RGB(120, 124, 133)
}

// mediaThumbHint 返回占位文案：优先用 Media.ThumbHint，未知时按 Width/Height 推一个。
func mediaThumbHint(m *view.MessageMedia) string {
	if m.ThumbHint != "" {
		return m.ThumbHint
	}
	if m.Width > 0 && m.Height > 0 {
		return fmt.Sprintf("%d×%d", m.Width, m.Height)
	}
	return ""
}

// mediaKindLabel 返回无专用卡片的媒体类型文案。
func mediaKindLabel(k view.MessageKind) string {
	switch k {
	case view.KindSticker:
		return "贴纸"
	case view.KindGIF:
		return "动图"
	case view.KindLocation:
		return "位置"
	case view.KindContact:
		return "联系人"
	case view.KindPoll:
		return "投票"
	case view.KindDice:
		return "骰子"
	case view.KindGame:
		return "游戏"
	case view.KindStory:
		return "故事"
	default:
		return "附件"
	}
}

// mediaGenericBlock 是其他媒体（贴纸/位置/投票等）的通用占位块。
func mediaGenericBlock(c *ui.Context, label, hint string) {
	ui.Box(c).Width(mediaCardWidth).Height(120).Radius(8).
		Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(mediaPlaceholderFG(c))
				if hint != "" {
					ui.Text(c, hint).FontSize(11).TextColor(mediaPlaceholderFG(c))
				}
			})
		})
}

// mediaCoverHeight 按媒体宽高比计算占位块高度：宽固定 mediaCardWidth，
// 高按比例换算并收敛到 [120, 320] DIP；宽高未知时用 4:3（180 DIP）。
func mediaCoverHeight(m *view.MessageMedia) float32 {
	if m.Width > 0 && m.Height > 0 {
		h := float32(mediaCardWidth) * float32(m.Height) / float32(m.Width)
		if h < 120 {
			h = 120
		}
		if h > 320 {
			h = 320
		}
		return h
	}
	return 180
}

// loadMediaThumb 取缩略图来源：优先用上层已解码的 ThumbSource，其次上层注入的
// MediaSource(path)，最后按 ThumbPath 直接读文件 + ui.DecodeImage。组件本身不
// 缓存解码结果（无跨帧可变状态）；生产环境建议上层注入带缓存的 MediaSource。
// 解码失败返回 nil，调用方回退占位卡片。
func loadMediaThumb(p MediaProps) ui.ImageSource {
	if p.ThumbSource != nil {
		return p.ThumbSource
	}
	path := p.ThumbPath
	if path == "" {
		return nil
	}
	if p.MediaSource != nil {
		return p.MediaSource(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	return src
}

// mediaThumb 画圆角裁剪的真实封面（复用 avatar.go 的 Clip + Paint.Image 方式）。
// 空 Children 节点触发 mygo 执行 Draw 回调（同 Avatar）。
func mediaThumb(c *ui.Context, src ui.ImageSource, height float32, label string, clickable bool, onClick func()) {
	box := ui.Box(c).Size(mediaCardWidth, height).Radius(8)
	if label != "" {
		box.Label(label)
	}
	if clickable {
		box.Cursor(ui.CursorPointer).OnClick(onClick)
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Clip(r, 8, func() {
			pt.Image(src, r, ui.Cover)
		})
	})
	box.Children(func() {
		ui.Box(c).Size(1, 1).Background(ui.RGBA(0, 0, 0, 0))
	})
}

// mediaPhoto 图片消息：有缩略图显示真实图片（点击下载原图），否则显示 📷 占位。
func mediaPhoto(c *ui.Context, p MediaProps, m *view.MessageMedia) {
	if src := loadMediaThumb(p); src != nil {
		mediaThumb(c, src, mediaCoverHeight(m), "图片缩略图", p.OnDownload != nil, p.OnDownload)
		return
	}
	mediaPhotoPlaceholder(c, m)
}

// mediaPhotoPlaceholder 图片占位块：灰色块中央 📷 + ThumbHint。
func mediaPhotoPlaceholder(c *ui.Context, m *view.MessageMedia) {
	ui.Box(c).Size(mediaCardWidth, mediaCoverHeight(m)).Radius(8).
		Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, "📷").FontSize(30).TextColor(mediaPlaceholderFG(c))
				if hint := mediaThumbHint(m); hint != "" {
					ui.Text(c, hint).FontSize(11).TextColor(mediaPlaceholderFG(c))
				}
			})
		})
}

// mediaVideo 视频消息：封面卡片 + 卡片内绘制的 ▶ 与时长角标。
// 关键：角标不用 Absolute（mygo 的 Absolute 相对窗口，会飘到窗口角落），
// 而是作为卡片 Draw 回调的一部分，用 pt.Text 画在卡片自身矩形 r 内。
func mediaVideo(c *ui.Context, p MediaProps, m *view.MessageMedia) {
	h := mediaCoverHeight(m)
	src := loadMediaThumb(p)
	clickable := p.OnPlay != nil
	card := ui.Box(c).Size(mediaCardWidth, h).Radius(8).Label("视频封面")
	if clickable {
		card.Cursor(ui.CursorPointer).OnClick(p.OnPlay)
	}
	dur := formatDuration(m.DurationSec)
	card.Draw(func(pt *ui.Painter, r ui.Rect) {
		// 1) 封面图或纯色占位（都限制在 r 内）。
		if src != nil {
			pt.Clip(r, 8, func() { pt.Image(src, r, ui.Cover) })
		} else {
			pt.Fill(r, mediaPlaceholderBG(c), 8)
		}
		// 2) 播放角标：卡片左上 (6,6)，半透明圆角底 + ▶。
		const badgeW, badgeH = 34, 26
		pt.Fill(ui.Rect{X: r.X + 6, Y: r.Y + 6, W: badgeW, H: badgeH},
			ui.RGBA(0, 0, 0, 0.55), 13)
		pt.Text(r.X+6+(badgeW-dispTextWidth("▶", 12))/2, r.Y+6+(badgeH-12)/2,
			"▶", 12, white)
		// 3) 时长角标：卡片右下，紧靠右缘/底缘 6 DIP。
		if dur != "" {
			tw := dispTextWidth(dur, 10)
			pad := float32(6)
			boxW := tw + pad*2
			boxH := float32(16)
			x := r.X + r.W - boxW - 6
			y := r.Y + r.H - boxH - 6
			pt.Fill(ui.Rect{X: x, Y: y, W: boxW, H: boxH}, ui.RGBA(0, 0, 0, 0.55), 4)
			pt.Text(x+pad, y+(boxH-10)/2, dur, 10, white)
		}
	})
	// Children 里放隐形文本节点：角标视觉由上方 Draw 绘制，这里保留
	// ▶ / 时长 / 尺寸 的文本节点供无障碍与测试定位（透明色，不影响视觉）。
	card.Children(func() {
		hidden := ui.RGBA(0, 0, 0, 0)
		ui.Text(c, "▶").FontSize(1).TextColor(hidden)
		if dur != "" {
			ui.Text(c, dur).FontSize(1).TextColor(hidden)
		}
		if hint := mediaThumbHint(m); hint != "" {
			ui.Text(c, hint).FontSize(1).TextColor(hidden)
		}
	})
}

// mediaVideoPlaceholder 保留为兼容入口：无封面时也走 mediaVideo 的卡片内绘制。
func mediaVideoPlaceholder(c *ui.Context, p MediaProps, m *view.MessageMedia) {
	mediaVideoWithSource(c, p, m, nil)
}

// mediaVideoWithSource 是 mediaVideo 的可注入封面版本（便于测试）。
func mediaVideoWithSource(c *ui.Context, p MediaProps, m *view.MessageMedia, src ui.ImageSource) {
	h := mediaCoverHeight(m)
	card := ui.Box(c).Size(mediaCardWidth, h).Radius(8).Label("视频封面")
	if p.OnPlay != nil {
		card.Cursor(ui.CursorPointer).OnClick(p.OnPlay)
	}
	dur := formatDuration(m.DurationSec)
	card.Draw(func(pt *ui.Painter, r ui.Rect) {
		if src != nil {
			pt.Clip(r, 8, func() { pt.Image(src, r, ui.Cover) })
		} else {
			pt.Fill(r, mediaPlaceholderBG(c), 8)
			// 无封面时显示中央 ▶ 提示 + 尺寸。
			pt.Text(r.X+r.W/2-6, r.Y+r.H/2-15, "▶", 30, mediaPlaceholderFG(c))
			if hint := mediaThumbHint(m); hint != "" {
				tw := dispTextWidth(hint, 11)
				pt.Text(r.X+(r.W-tw)/2, r.Y+r.H/2+8, hint, 11, mediaPlaceholderFG(c))
			}
		}
		const badgeW, badgeH = 34, 26
		pt.Fill(ui.Rect{X: r.X + 6, Y: r.Y + 6, W: badgeW, H: badgeH}, ui.RGBA(0, 0, 0, 0.55), 13)
		pt.Text(r.X+6+(badgeW-dispTextWidth("▶", 12))/2, r.Y+6+(badgeH-12)/2, "▶", 12, white)
		if dur != "" {
			tw := dispTextWidth(dur, 10)
			pad := float32(6)
			boxW := tw + pad*2
			boxH := float32(16)
			x := r.X + r.W - boxW - 6
			y := r.Y + r.H - boxH - 6
			pt.Fill(ui.Rect{X: x, Y: y, W: boxW, H: boxH}, ui.RGBA(0, 0, 0, 0.55), 4)
			pt.Text(x+pad, y+(boxH-10)/2, dur, 10, white)
		}
	})
	card.Children(func() {
		hidden := ui.RGBA(0, 0, 0, 0)
		ui.Text(c, "▶").FontSize(1).TextColor(hidden)
		if dur != "" {
			ui.Text(c, dur).FontSize(1).TextColor(hidden)
		}
		// 尺寸提示由 Draw 绘制时保留文本节点供测试/无障碍定位。
		if hint := mediaThumbHint(m); hint != "" {
			ui.Text(c, hint).FontSize(1).TextColor(hidden)
		}
	})
}

// dispTextWidth 近似文本宽度（DIP）：中文按字号、ASCII 按 0.55 字号估算。
func dispTextWidth(s string, size float32) float32 {
	var w float32
	for _, r := range s {
		if r > 0x2e80 {
			w += size
		} else {
			w += size * 0.55
		}
	}
	return w
}

// mediaAudioBar 语音/音频条：固定 mediaAudioBarHeight 高，圆角卡片内
// 「▶ 播放钮 + 波形 + 时长·大小」。Waveform 非空画波形柱，否则画渐变条；
// 点击触发 OnPlay（nil 时播放钮仅作展示，不可点击）。宽度不超媒体卡片。
func mediaAudioBar(c *ui.Context, p MediaProps, m *view.MessageMedia) {
	t := c.Theme()
	name := m.FileName
	if name == "" {
		name = "语音"
	}
	ui.Box(c).Width(mediaCardWidth).Height(mediaAudioBarHeight).Radius(10).
		Background(t.SurfaceHover).Padding(6, 8).Label("语音条").Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			play := ui.Box(c).Size(28, 28).Radius(14).Background(t.Accent).
				AlignItems(ui.Center).Justify(ui.Center)
			if p.OnPlay != nil {
				play.Cursor(ui.CursorPointer).Label("播放语音").OnClick(p.OnPlay)
			}
			play.Children(func() {
				ui.Text(c, "▶").FontSize(12).TextColor(white)
			})
			// 文件名 + 波形占剩余宽度，Shrink(1) 保证不把卡片撑破。
			ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, name).FontSize(11).TextColor(t.Text).SingleLine()
				mediaWaveform(c, p.Waveform, t)
			})
			if sub := mediaSubline(m); sub != "" {
				ui.Text(c, sub).FontSize(10).TextColor(t.TextMuted).Shrink(0)
			}
		})
	})
}

// mediaWaveform 波形区：高度固定 14 DIP，Label("语音波形")供测试定位。
// 有 Waveform 时按采样值画简化波形柱（最多 48 根，等宽间隔）；
// 无采样时画一条 Accent 渐变条。所有绘制都在本盒 r 内，不越界。
func mediaWaveform(c *ui.Context, waveform []byte, t *ui.Theme) {
	box := ui.Box(c).Height(14).Grow(1).Shrink(1).Label("语音波形")
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if len(waveform) == 0 {
			pt.FillGradient(r, ui.LinearGradient{
				From: t.Accent.Alpha(0.35), To: t.Accent, Angle: 90,
			}, 3)
			return
		}
		const maxBars = 48
		n := len(waveform)
		if n > maxBars {
			n = maxBars
		}
		gap := float32(1)
		barW := (r.W - float32(n-1)*gap) / float32(n)
		if barW < 1 {
			barW = 1
		}
		for i := 0; i < n; i++ {
			v := int(waveform[i])
			if v > 255 {
				v = 255
			}
			h := float32(v) / 255 * (r.H - 2)
			if h < 2 {
				h = 2
			}
			x := r.X + float32(i)*(barW+gap)
			pt.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: barW, H: h}, t.Accent, 1)
		}
	})
	// 空 Children 触发 Draw 回调（同 Avatar / mediaThumb）。
	box.Children(func() {
		ui.Box(c).Size(1, 1).Background(ui.RGBA(0, 0, 0, 0))
	})
}

// mediaFileRow 文件行：📄 + 文件名 + 人类化大小 + 下载按钮（OnDownload 非 nil 时）。
func mediaFileRow(c *ui.Context, p MediaProps, m *view.MessageMedia) {
	t := c.Theme()
	name := m.FileName
	if name == "" {
		name = "文件"
	}
	ui.Row(c).Width(mediaCardWidth).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "📄").FontSize(24).TextColor(t.Text).Shrink(0)
		ui.Column(c).Gap(2).Shrink(1).Children(func() {
			ui.Text(c, truncateRunes(name, 28)).FontSize(13).TextColor(t.Text).SingleLine()
			if s := formatSize(m.SizeBytes); s != "" {
				ui.Text(c, s).FontSize(11).TextColor(t.TextMuted)
			}
		})
		if p.OnDownload != nil {
			download := ui.Box(c).Padding(3, 8).Radius(6).Cursor(ui.CursorPointer).
				Background(t.SurfaceHover).Label("下载文件").OnClick(p.OnDownload)
			download.Children(func() {
				ui.Text(c, "下载").FontSize(11).TextColor(t.Accent)
			})
		}
	})
}

// mediaLinkCard 链接预览卡片：可选封面占位 + 标题（加粗）+ 描述（次色）+ URL 域名小字。
func mediaLinkCard(c *ui.Context, m *view.MessageMedia) {
	t := c.Theme()
	title := m.Title
	if title == "" {
		title = "链接"
	}
	ui.Box(c).Width(mediaCardWidth).Radius(10).Background(t.SurfaceHover).
		Padding(10, 12).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			if m.ThumbHint != "" {
				ui.Box(c).Size(mediaCardWidth-24, 80).Radius(6).
					Background(mediaPlaceholderBG(c)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, m.ThumbHint).FontSize(11).TextColor(mediaPlaceholderFG(c))
				})
			}
			ui.Text(c, truncateRunes(title, 60)).FontSize(13).FontWeight(600).TextColor(t.Text)
			if m.Description != "" {
				ui.Text(c, truncateRunes(m.Description, 120)).FontSize(12).TextColor(t.TextMuted)
			}
			if d := urlDomain(m.URL); d != "" {
				ui.Text(c, d).FontSize(11).TextColor(t.Accent)
			}
		})
	})
}

// mediaSubline 音频条副行：「时长 · 大小」，缺哪项省哪项。
func mediaSubline(m *view.MessageMedia) string {
	parts := make([]string, 0, 2)
	if d := formatDuration(m.DurationSec); d != "" {
		parts = append(parts, d)
	}
	if s := formatSize(m.SizeBytes); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, " · ")
}

// formatSize 把字节数格式化为人类化大小（1024 进制）：512 B / 81.4 KB / 1.2 MB / 5.5 GB。
func formatSize(n int64) string {
	if n <= 0 {
		return ""
	}
	const kb = 1024
	switch {
	case n >= kb*kb*kb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(kb*kb*kb))
	case n >= kb*kb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(kb*kb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// formatDuration 把秒数格式化为 m:ss（超过 1 小时为 h:mm:ss），如 0:42、1:35。
func formatDuration(sec int) string {
	if sec <= 0 {
		return ""
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// urlDomain 从 URL 取域名（去掉 www. 前缀），用于链接卡片小字；解析失败时退化为
// 去掉 scheme 与路径的裸串。空输入返回空串。
func urlDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return strings.TrimPrefix(u.Host, "www.")
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimPrefix(s, "www.")
}

// truncateRunes 按 rune 截断到 max 字并加省略号（链接卡片标题 / 描述用）。
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
