package tui

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/idealisan/white-sail/internal/view"
)

// 富媒体占位渲染（018-B / 019 §7）：终端无法画图，真实缩略图是后续任务，
// 这里只在气泡内生成文字占位块。宽度一律按显示单元格（中文 2 格）计算。

// isMediaKind 判断是否为富媒体类型；零值与 KindText 走现有纯文本路径。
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

// mediaBlock 按 Kind 生成气泡内的媒体占位块，每行显示宽都不超过 wrapW；
// 第二个返回值是占位块最宽行的显示宽（用于计算气泡宽）。
func mediaBlock(kind view.MessageKind, md *view.MessageMedia, wrapW int) ([]string, int) {
	if wrapW < 4 {
		wrapW = 4
	}
	if md == nil {
		md = &view.MessageMedia{}
	}
	var lines []string
	switch kind {
	case view.KindPhoto:
		dims := ""
		if md.Width > 0 && md.Height > 0 {
			dims = " " + strconv.Itoa(md.Width) + "×" + strconv.Itoa(md.Height)
		}
		lines = []string{truncateW("[📷 图片"+dims+"]", wrapW)}
	case view.KindVideo:
		var parts []string
		if md.DurationSec > 0 {
			parts = append(parts, formatDuration(md.DurationSec))
		}
		if md.Width > 0 && md.Height > 0 {
			parts = append(parts, strconv.Itoa(md.Width)+"×"+strconv.Itoa(md.Height))
		}
		inner := "视频"
		if len(parts) > 0 {
			inner += " " + strings.Join(parts, " · ")
		}
		lines = []string{truncateW("[▶ "+inner+"]", wrapW)}
	case view.KindAudio, view.KindVoice:
		label := "音频"
		if kind == view.KindVoice {
			label = "语音"
		}
		head := "[▶ " + label
		if md.DurationSec > 0 {
			head += " " + formatDuration(md.DurationSec)
		}
		head += "]"
		if md.FileName != "" {
			head += " " + md.FileName
		}
		lines = []string{truncateW(head, wrapW)}
	case view.KindVideoNote:
		lines = []string{truncateW("[▶ 视频消息]", wrapW)}
	case view.KindSticker:
		lines = []string{truncateW("[贴纸]", wrapW)}
	case view.KindGIF:
		lines = []string{truncateW("[动图]", wrapW)}
	case view.KindLocation:
		lines = []string{truncateW("[位置]", wrapW)}
	case view.KindContact:
		lines = []string{truncateW("[联系人]", wrapW)}
	case view.KindPoll:
		lines = []string{truncateW("[投票]", wrapW)}
	case view.KindDice:
		lines = []string{truncateW("[骰子]", wrapW)}
	case view.KindGame:
		lines = []string{truncateW("[游戏]", wrapW)}
	case view.KindStory:
		lines = []string{truncateW("[故事]", wrapW)}
	case view.KindFile:
		name := md.FileName
		if name == "" {
			name = "文件"
		}
		inner := "[📄 " + name
		if md.SizeBytes > 0 {
			inner += " " + formatSize(md.SizeBytes)
		}
		lines = []string{truncateW(inner+"]", wrapW)}
	case view.KindLink:
		lines = linkBlock(md, wrapW)
	default: // KindOther 及未识别类型的兜底占位
		lines = []string{truncateW("[附件]", wrapW)}
	}
	w := 0
	for _, l := range lines {
		w = max(w, dispW(l))
	}
	return lines, w
}

// linkBlock 链接预览：带左竖线的引用块——标题行（超宽折行）+ 描述（超宽截断）+ 域名行。
func linkBlock(md *view.MessageMedia, wrapW int) []string {
	const bar = "┃ "
	inner := wrapW - dispW(bar)
	if inner < 4 {
		inner = 4
	}
	host := urlHost(md.URL)
	title := md.Title
	if title == "" {
		title = host
		if title == "" {
			title = md.URL
		}
	}
	var lines []string
	for _, l := range wrapText(title, inner) {
		lines = append(lines, bar+truncateW(l, inner))
	}
	if md.Description != "" {
		lines = append(lines, bar+truncateW(md.Description, inner))
	}
	if host != "" {
		lines = append(lines, bar+truncateW(host, inner))
	}
	return lines
}

// formatSize 文件大小格式化（018-B）：B/KB/MB/GB（1024 进制，<10 保留一位小数）。
func formatSize(n int64) string {
	switch {
	case n < 1024:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1024*1024:
		return compactUnit(int(n), 1024, " KB")
	case n < 1024*1024*1024:
		return compactUnit(int(n), 1024*1024, " MB")
	default:
		return compactUnit(int(n), 1024*1024*1024, " GB")
	}
}

// formatDuration 时长格式化（018-B）：秒 → m:ss，超过 1 小时为 h:mm:ss。
func formatDuration(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return strconv.Itoa(h) + ":" + fmt.Sprintf("%02d:%02d", m, s)
	}
	return strconv.Itoa(m) + ":" + fmt.Sprintf("%02d", s)
}

// urlHost 从 URL 取 host（含端口）；解析不出时退化为去掉 scheme 与路径的前段。
func urlHost(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		return u.Host
	}
	s := rawURL
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return s
}
