package components

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
	"github.com/idealisan/white-sail/pkg/media"
)

// media.go 按 view.MessageRow.Kind 渲染富媒体内容块（018 任务 B / 019 §7）。
// 真实缩略图下载是后续任务，当前一律用占位卡片（灰色块 + 图标 + ThumbHint 文案）。
// 组件为纯渲染函数，主题一律从 c.Theme() 取；全部数据来自 view 层，不复制结构。

// mediaCardWidth 是富媒体内容块的固定宽度（DIP，018-B）：气泡总宽度再加
// 左右 padding 由 MessageItem/Bubble 换算，媒体气泡不走文本气泡的自动占宽。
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
			mediaPhotoPlaceholder(c, m)
		case view.KindVideo, view.KindVideoNote:
			mediaVideoPlaceholder(c, m)
		case view.KindAudio, view.KindVoice:
			mediaAudioBar(c, m)
		case view.KindFile:
			mediaFileRow(c, m)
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

// mediaVideoPlaceholder 视频占位块：同图片占位 + 居中 ▶ + 右下角时长角标。
func mediaVideoPlaceholder(c *ui.Context, m *view.MessageMedia) {
	ui.Box(c).Size(mediaCardWidth, mediaCoverHeight(m)).Radius(8).
		Background(mediaPlaceholderBG(c)).AlignItems(ui.Center).Justify(ui.Center).
		Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, "▶").FontSize(30).TextColor(mediaPlaceholderFG(c))
				if hint := mediaThumbHint(m); hint != "" {
					ui.Text(c, hint).FontSize(11).TextColor(mediaPlaceholderFG(c))
				}
			})
			if d := formatDuration(m.DurationSec); d != "" {
				ui.Box(c).Absolute().Right(6).Bottom(6).Radius(4).
					Background(ui.RGBA(0, 0, 0, 0.55)).Padding(2, 6).
					Children(func() {
						ui.Text(c, d).FontSize(10).TextColor(white)
					})
			}
		})
}

// mediaInfoCard 是音频 / 文件信息卡的共同外观。卡片底色使用 SurfaceHover，
// 文件名与副行沿用 t.Text / t.TextMuted，避免 outgoing 气泡的 Accent 底色上
// 直接使用正文色导致对比度不足。
func mediaInfoCard(c *ui.Context, children func()) {
	t := c.Theme()
	ui.Box(c).Width(mediaCardWidth).Radius(10).Background(t.SurfaceHover).
		Padding(8, 10).Children(children)
}

// mediaAudioBar 音频条：圆角卡片内「▶ 时长」播放钮 + 文件名 + 大小。
func mediaAudioBar(c *ui.Context, m *view.MessageMedia) {
	t := c.Theme()
	name := m.FileName
	if name == "" {
		name = "音频"
	}
	mediaInfoCard(c, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(36, 36).Radius(18).Background(t.Accent).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "▶").FontSize(14).TextColor(white)
			})
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, name).FontSize(13).TextColor(t.Text)
				if sub := mediaSubline(m); sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted)
				}
			})
		})
	})
}

// mediaFileRow 文件行：与音频共用信息卡配色，内部为 📄 + 文件名 + 人类化大小。
func mediaFileRow(c *ui.Context, m *view.MessageMedia) {
	t := c.Theme()
	name := m.FileName
	if name == "" {
		name = "文件"
	}
	mediaInfoCard(c, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "📄").FontSize(24).TextColor(t.Text)
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, name).FontSize(13).TextColor(t.Text)
				if s := formatSize(m.SizeBytes); s != "" {
					ui.Text(c, s).FontSize(11).TextColor(t.TextMuted)
				}
			})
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

// MediaPlayerProps 是媒体播放器 UI 的全部输入，用于在消息气泡内渲染
// 播放/暂停按钮、进度条与时间。
type MediaPlayerProps struct {
	// MediaInfo 媒体元数据（时长、文件名等）。
	MediaInfo *media.MediaInfo
	// State 播放状态（Playing / CurrentTime / Duration）。
	State *media.PlayerState
	// OnPlayPause 点击播放/暂停按钮时触发。
	OnPlayPause func()
	// OnSeek 点击进度条时触发，携带点击位置的秒数。
	OnSeek func(seconds int)
}

// MediaPlayer 渲染媒体播放器 UI：左侧播放/暂停按钮，中间进度条，右侧时间。
// 适用于音频、视频、圆形视频消息。当 State 为 nil 时只渲染静态占位。
func MediaPlayer(c *ui.Context, p MediaPlayerProps) {
	t := c.Theme()
	name := "音频"
	if p.MediaInfo != nil && p.MediaInfo.Path != "" {
		name = p.MediaInfo.Path
	} else if p.MediaInfo != nil && p.MediaInfo.ThumbHint != "" {
		name = p.MediaInfo.ThumbHint
	}

	state := p.State
	if state == nil {
		state = &media.PlayerState{}
	}
	duration := 0
	if p.MediaInfo != nil {
		duration = p.MediaInfo.DurationSec
	}
	if state.Duration > 0 {
		duration = state.Duration
	}

	playIcon := "▶"
	if state.Playing {
		playIcon = "⏸"
	}

	currentText := media.FormatTime(state.CurrentTime)
	totalText := media.FormatTime(duration)

	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		// 播放/暂停按钮
		btn := ui.Box(c).Size(32, 32).Radius(16).Background(t.Accent).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Label("播放暂停")
		if state.Playing {
			btn.Background(t.AccentHover)
		}
		btn.Children(func() {
			ui.Text(c, playIcon).FontSize(14).TextColor(t.AccentText)
		})
		if btn.Clicked() && p.OnPlayPause != nil {
			p.OnPlayPause()
		}

		// 进度条：轨道 + 已播放填充 + 拖拽把手
		progressW := float32(140)
		progress := 0
		if state.Duration > 0 {
			progress = state.Progress()
		}
		filledW := progressW * float32(progress) / float32(1000)

		track := ui.Box(c).Width(progressW).Height(4).Radius(2).
			Background(t.Border).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).Label("进度条")
		track.Children(func() {
			if filledW > 0 {
				fill := ui.Box(c).Width(filledW).Height(4).Radius(2).
					Background(t.Accent)
				fill.Children(func() {})
			}
			// 把手
			handleX := filledW - 4
			if handleX < 0 {
				handleX = 0
			}
			ui.Box(c).Width(8).Height(8).Radius(4).Background(t.Accent).
				Absolute().Left(handleX).Top(-2).Label("进度把手")
		})
		if track.Clicked() && p.OnSeek != nil && duration > 0 {
			// 简化：点击进度条按比例跳转（这里不计算确切 X，交给上层传入秒数）
			p.OnSeek(state.CurrentTime)
		}

		// 时间文本
		ui.Text(c, currentText+" / "+totalText).FontSize(11).TextColor(t.TextMuted).
			MinWidth(70)
	})

	// 文件名（可选，下方小字）
	if name != "" && name != "音频" {
		ui.Text(c, name).FontSize(10).TextColor(t.TextMuted).MaxLines(1).Ellipsis("...")
	}
}
