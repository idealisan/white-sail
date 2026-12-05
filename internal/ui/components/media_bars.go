package components

// media_bars.go 条状媒体组件（docs/034 §5.4.4）：语音、音乐、文件。
// 三者永远渲染在气泡内，最小宽 268 DIP，结构为 44 元素 + 右侧两行文本；
// 时间与状态勾由气泡内右下（Default 型）承载，组件本身不画时间。

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// mediaBarMinWidth 是音乐 / 文件条状卡的最小总宽（msgFileMinWidth）；
// mygo 的 MinWidth 是 border-box，padding 已包含在 268 内。
const mediaBarMinWidth = 268

// mediaVoiceMinWidth 是语音条的最小总宽：以内容为准（29 播放钮 + 10 间距 +
// 波形 + 左右 padding），内容宽约 194，取 200 的默认宽，比 tdesktop 的平均
// 宽度窄一些，符合「播放钮 + 概括波形」的简洁形态。
const mediaVoiceMinWidth = 200

// mediaVoicePlaySize 是语音条播放圆钮直径：原 44 的 2/3（约 29），
// 2026-12-05 用户要求缩小。
const mediaVoicePlaySize = 29

// mediaPlayCircle 渲染条内的语音播放圆钮（黑底 33% + 播放符）。
func mediaPlayCircle(c *ui.Context) {
	ui.Box(c).Size(mediaVoicePlaySize, mediaVoicePlaySize).Radius(mediaVoicePlaySize / 2).
		Shrink(0).Background(ui.RGBA(0, 0, 0, 0.33)).
		AlignItems(ui.Center).Justify(ui.Center).Label("播放图标").Role(ui.RoleImage).
		Children(func() {
			ui.Text(c, "▶").FontSize(11).TextColor(white)
		})
}

// mediaWaveformHeights 是合成波形高度（12 根、5–16 DIP），固定序列保证
// 截图稳定（P1 不接真实波形数据）。
var mediaWaveformHeights = [12]float32{5, 9, 13, 7, 11, 15, 6, 10, 14, 8, 12, 16}

// mediaWaveform 渲染波形：默认 12 根合成竖条（宽 2、间距 1）；voice 非空时
// 取服务端给出的真实波形（每字节一个 0–31 采样，docs/026 缓存随消息保存），
// 等距铺开成概括波形。前半 accent、后半 muted 代表已播 / 未播；outgoing
// 气泡上用 AccentText 系颜色保证对比度。
func mediaWaveform(c *ui.Context, outgoing, grow bool, voice []byte) {
	t := c.Theme()
	active, inactive := t.Accent, t.TextMuted
	if outgoing {
		active = t.AccentText
		inactive = ui.RGBA(t.AccentText.R, t.AccentText.G, t.AccentText.B, 0.55)
	}
	row := ui.Row(c).Height(18).AlignItems(ui.Center).Label("媒体波形").Role(ui.RoleImage)
	if grow {
		row.Grow(1).Justify(ui.SpaceBetween)
	} else {
		row.Gap(1)
	}
	var heights []float32
	if len(voice) == 0 {
		heights = mediaWaveformHeights[:]
	} else {
		heights = waveformHeights(voice, len(mediaWaveformHeights))
	}
	width := float32(2)
	if len(heights) > len(mediaWaveformHeights) {
		// 真实波形条数多，缩窄竖条，仍铺满一行。
		width = 1
	}
	row.Children(func() {
		for i, h := range heights {
			col := inactive
			if i < len(heights)/2 {
				col = active
			}
			ui.Box(c).Size(width, h).Radius(width / 2).Background(col)
		}
	})
}

// waveformHeights 把 0–31 采样归一化成 5–16 DIP 的竖条高度，按桶取最大值，
// 使条数与显示宽度匹配（doc 026 缓存里保留原始采样，渲染时才归一化）。
func waveformHeights(samples []byte, bars int) []float32 {
	out := make([]float32, bars)
	for i := 0; i < bars; i++ {
		lo := i * len(samples) / bars
		hi := (i + 1) * len(samples) / bars
		if hi <= lo {
			hi = lo + 1
		}
		var peak byte
		for _, v := range samples[lo:hi] {
			if v > peak {
				peak = v
			}
		}
		if peak > 31 {
			peak = 31
		}
		out[i] = 5 + float32(peak)/31*11
	}
	return out
}

// mediaBarText 渲染条内右侧两行文本：标题（单行截断）+ 副行（时长 · 大小）。
// outgoing 气泡底色为 Accent，文字改用 AccentText 系颜色。
func mediaBarText(c *ui.Context, title, sub string, outgoing bool) {
	t := c.Theme()
	titleColor, subColor := t.Text, t.TextMuted
	if outgoing {
		titleColor = t.AccentText
		subColor = ui.RGBA(t.AccentText.R, t.AccentText.G, t.AccentText.B, 0.72)
	}
	ui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
		ui.Text(c, title).FontSize(13).TextColor(titleColor).MaxLines(1).Ellipsis("…")
		if sub != "" {
			ui.Text(c, sub).FontSize(11).TextColor(subColor)
		}
	})
}

// mediaVoiceBar 语音条：最左 44 播放钮，右侧整块是概括波形（充当进度条）；
// 不显示文件名 / 大小等元数据（那是音频文件消息，见 mediaAudioBar）。
// 一行布局，时长由气泡时间行承载。
func mediaVoiceBar(c *ui.Context, p MediaProps) {
	bar := ui.Box(c).MinWidth(mediaVoiceMinWidth).Padding(mediaCaptionPadY, mediaCaptionPadX).
		Label("媒体卡片：语音").Role(ui.RoleGroup)
	bar.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			mediaPlayCircle(c)
			mediaWaveform(c, p.Outgoing, true, p.Media.Waveform)
		})
	})
}

// mediaAudioBar 音乐条：44 圆形封面占位 + 标题 / 时长·大小。
func mediaAudioBar(c *ui.Context, p MediaProps) {
	t := c.Theme()
	m := p.Media
	title := mediaTitle(m)
	bar := ui.Box(c).MinWidth(mediaBarMinWidth).Padding(mediaCaptionPadY, mediaCaptionPadX).
		Label("媒体卡片：音乐").Role(ui.RoleGroup)
	bar.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(44, 44).Radius(22).Background(t.SurfaceHover).
				AlignItems(ui.Center).Justify(ui.Center).Label("音乐封面").Role(ui.RoleImage).
				Children(func() {
					ui.Text(c, "♪").FontSize(18).TextColor(t.TextMuted)
				})
			mediaBarText(c, title, mediaSubline(m), p.Outgoing)
		})
	})
}

// mediaFileRow 文件行：44 类型图标 + 文件名（单行截断）/ 大小。
func mediaFileRow(c *ui.Context, p MediaProps) {
	m := p.Media
	name := mediaFileName(m, "文件")
	bar := ui.Box(c).MinWidth(mediaBarMinWidth).Padding(mediaCaptionPadY, mediaCaptionPadX).
		Label("媒体卡片：文件").Role(ui.RoleGroup)
	bar.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			mediaFileIcon(c, name)
			mediaBarText(c, name, formatSize(mediaSize(m)), p.Outgoing)
		})
	})
}

// mediaFileIcon 按扩展名渲染 44×44 异色文档图标（不依赖 emoji 字体）。
func mediaFileIcon(c *ui.Context, name string) {
	bg, label := mediaFileIconSpec(name)
	ui.Box(c).Size(44, 44).Radius(8).Background(bg).
		AlignItems(ui.Center).Justify(ui.Center).Label("文件图标").Role(ui.RoleImage).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(white)
		})
}

// mediaFileIconSpec 返回文件类型图标的底色与 3–4 字标签。
func mediaFileIconSpec(name string) (ui.Color, string) {
	ext := ""
	if i := strings.LastIndexByte(name, '.'); i >= 0 && i+1 < len(name) {
		ext = strings.ToLower(name[i+1:])
	}
	switch ext {
	case "pdf":
		return ui.Hex("#dc2626"), "PDF"
	case "doc", "docx", "rtf", "odt":
		return ui.Hex("#2563eb"), "DOC"
	case "xls", "xlsx", "csv", "ods":
		return ui.Hex("#16a34a"), "XLS"
	case "ppt", "pptx", "odp":
		return ui.Hex("#ea580c"), "PPT"
	case "zip", "rar", "7z", "gz", "tar", "bz2":
		return ui.Hex("#d97706"), "ZIP"
	case "jpg", "jpeg", "png", "gif", "webp", "bmp", "heic":
		return ui.Hex("#0d9488"), "IMG"
	case "mp3", "ogg", "wav", "m4a", "flac", "aac":
		return ui.Hex("#7c3aed"), "AUD"
	case "mp4", "mov", "mkv", "webm", "avi":
		return ui.Hex("#db2777"), "VID"
	case "go", "js", "ts", "py", "java", "c", "h", "cpp", "rs", "rb", "sh":
		return ui.Hex("#4f46e5"), "SRC"
	case "txt", "md", "log", "json", "yaml", "yml", "toml", "xml":
		return ui.Hex("#64748b"), "TXT"
	default:
		return ui.Hex("#64748b"), "FILE"
	}
}

// mediaFileName 取文件名，空时回退 fallback。
func mediaFileName(m *view.MessageMedia, fallback string) string {
	if m != nil && m.FileName != "" {
		return m.FileName
	}
	return fallback
}

// mediaTitle 取音乐标题：Title 回退 FileName，最后回退「音乐」。
func mediaTitle(m *view.MessageMedia) string {
	if m == nil {
		return "音乐"
	}
	if m.Title != "" {
		return m.Title
	}
	if m.FileName != "" {
		return m.FileName
	}
	return "音乐"
}

// mediaSize 取字节数，nil 安全。
func mediaSize(m *view.MessageMedia) int64 {
	if m == nil {
		return 0
	}
	return m.SizeBytes
}
