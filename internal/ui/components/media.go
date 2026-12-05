package components

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// media.go 按 view.MessageRow.Kind 渲染富媒体内容块（018 任务 B / 019 §7，
// 034 P1 布局改造）。真实缩略图下载是后续任务，当前一律用占位卡片。
// 组件为纯渲染函数，主题一律从 c.Theme() 取；全部数据来自 view 层，不复制结构。

// mediaCardWidth 是链接 / 兜底占位块的固定宽度（DIP，018-B）；八类媒体的
// 尺寸体系见 media_cover.go（430/320/240/224/268）。
const mediaCardWidth = 240

// MediaProps 是富媒体内容块（气泡内媒体部分 + caption）的输入。
type MediaProps struct {
	Kind  view.MessageKind
	Media *view.MessageMedia // 为 nil 时按空元数据兜底渲染
	// Caption 是媒体消息的说明文字（MessageRow.Text），渲染在媒体块下方，
	// 走现有文本样式（13 DIP、可选中）；空则不渲染。
	Caption string
	// CaptionColor 是说明文字颜色；零值（A=0）时回退主题正文色。
	// 自己消息的气泡用主题强调色底，需传 AccentText 保证可读。
	CaptionColor ui.Color
	// TimeLabel / Outgoing / Status 供无气泡媒体与贴纸在媒体右下画时间胶囊
	// （docs/034 §5.3 Image 型）；永远有气泡的条状卡不使用（时间在气泡内）。
	TimeLabel string
	Outgoing  bool
	Status    view.MessageStatus
	// ShrinkToCover 为「带 caption 的封面消息放在已收缩到封面宽的气泡里」：
	// 封面与说明文字撑满气泡内容区（2026-12-05）。
	ShrinkToCover bool
	// ThumbnailSource 是上层注入的缩略图加载器（docs/026 §6）：输入本地缓存
	// 文件路径，返回已解码图片；nil 或返回 nil 时回退灰色占位。
	ThumbnailSource func(path string) ui.ImageSource
}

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

// isCoverKind 判断是否为封面类媒体（图片 / GIF / 视频）：无 caption 时
// 不渲染气泡，有 caption 时媒体满宽贴边包气泡（docs/034 §5.1）。
func isCoverKind(k view.MessageKind) bool {
	return k == view.KindPhoto || k == view.KindGIF || k == view.KindVideo
}

// isBarKind 判断是否为永远有气泡的条状媒体（语音 / 音乐 / 文件）。
func isBarKind(k view.MessageKind) bool {
	return k == view.KindVoice || k == view.KindAudio || k == view.KindFile
}

// mediaRadius 返回媒体块圆角：无 caption 四角 16；有 caption 时上圆下方，
// 与气泡外角贴合（docs/034 §5.4.1）。
func mediaRadius(caption string) []float32 {
	if caption == "" {
		return []float32{mediaRadiusLarge, mediaRadiusLarge, mediaRadiusLarge, mediaRadiusLarge}
	}
	return []float32{mediaRadiusLarge, mediaRadiusLarge, 0, 0}
}

// MediaBlock 渲染媒体内容块：按 Kind 分发到专用组件，下方渲染 caption。
// 调用方（MessageItem）决定它放在气泡内还是直接放消息区。
func MediaBlock(c *ui.Context, p MediaProps) {
	m := p.Media
	if m == nil {
		m = &view.MessageMedia{}
	}
	radius := mediaRadius(p.Caption)
	shrinkToCover := p.ShrinkToCover
	col := ui.Column(c).Gap(mediaCaptionSkip)
	if shrinkToCover {
		// 气泡宽度已收缩到封面宽：列撑满气泡内容区，封面与 caption 同宽，
		// 否则默认按内容收缩时宽度会塌到 caption 的文字宽（2026-12-05）。
		col.WidthPercent(100)
	}
	col.Children(func() {
		switch p.Kind {
		case view.KindPhoto:
			mediaPhotoCard(c, p, radius)
		case view.KindGIF:
			mediaGIFCard(c, p, radius)
		case view.KindVideo:
			mediaVideoCard(c, p, radius)
		case view.KindVideoNote:
			mediaVideoNoteCard(c, p)
		case view.KindVoice:
			mediaVoiceBar(c, p)
		case view.KindAudio:
			mediaAudioBar(c, p)
		case view.KindFile:
			mediaFileRow(c, p)
		case view.KindLink:
			mediaLinkCard(c, m)
		default:
			mediaGenericBlock(c, mediaKindLabel(p.Kind), mediaThumbHint(m))
		}
		mediaCaption(c, p)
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

// mediaGenericBlock 是其他媒体（位置/投票/联系人等）的通用占位块。
// 宽度铺满气泡内容区、高度按固定宽高比推导：气泡已是固定宽度 mediaCardWidth，
// 占位块不能再写死 240（那样会等于气泡宽再加 padding，挤出气泡左右各一截）。
func mediaGenericBlock(c *ui.Context, label, hint string) {
	// 高度是兜底占位（无缩略图可用）；宽度撑满气泡内容区，不再写死 240
	// 导致右边挤出气泡（2026-12-05）。
	ui.Box(c).WidthPercent(100).Height(mediaCardWidth / 2).Shrink(0).
		Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Label("媒体卡片：其他").Role(ui.RoleImage).
		Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(mediaPlaceholderFG(c))
				if hint != "" {
					ui.Text(c, hint).FontSize(11).TextColor(mediaPlaceholderFG(c))
				}
			})
		})
}

// mediaLinkCard 链接预览卡片：可选封面占位 + 标题（加粗）+ 描述（次色）+ URL 域名小字。
func mediaLinkCard(c *ui.Context, m *view.MessageMedia) {
	t := c.Theme()
	title := m.Title
	if title == "" {
		title = "链接"
	}
	// 卡片宽度交给外层气泡（FixedWidth 240 是 border-box），这里撑满内容区，
	// 封面同样按内容区宽度显示，避免卡片 + 气泡 padding 超过气泡右缘。
	ui.Box(c).WidthPercent(100).Radius(10).Background(t.SurfaceHover).
		Padding(10, 12).Label("媒体卡片：链接").Role(ui.RoleGroup).
		Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				if m.ThumbHint != "" {
					ui.Box(c).WidthPercent(100).Height(80).Shrink(0).Radius(6).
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
	if d := formatDuration(mediaDuration(m)); d != "" {
		parts = append(parts, d)
	}
	if s := formatSize(mediaSize(m)); s != "" {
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
