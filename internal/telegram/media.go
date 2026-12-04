package telegram

import (
	"fmt"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/domain"
)

// mediaFromTG 按 msg.Media 分支解析富媒体内容类型与展示元数据（018-B / docs/019 §7）。
// 无媒体时返回 (MessageKindText, nil)；只提取展示用的纯文本/数值，
// 不保留任何下载所需的 access hash / file reference / DCID。
func mediaFromTG(media tg.MessageMediaClass) (domain.MessageKind, *domain.MessageMedia) {
	switch m := media.(type) {
	case nil, *tg.MessageMediaEmpty:
		return domain.MessageKindText, nil
	case *tg.MessageMediaPhoto:
		return domain.MessageKindPhoto, photoMedia(m.Photo)
	case *tg.MessageMediaDocument:
		return documentMedia(m)
	case *tg.MessageMediaWebPage:
		return domain.MessageKindLink, webPageMedia(m.Webpage)
	default:
		// Contact / GeoPoint / GeoLive / Venue / Game / Invoice / Poll / Dice /
		// Story 等其余媒体统一归为 other，由渲染层用占位文案兜底。
		return domain.MessageKindOther, nil
	}
}

// photoMedia 从 Photo 的 Sizes 中选面积最大的尺寸作为展示尺寸（018-B）。
// PhotoSize 与 PhotoSizeProgressive 都带 W/H；PhotoStrippedSize 等无尺寸信息的忽略。
func photoMedia(photo tg.PhotoClass) *domain.MessageMedia {
	media := &domain.MessageMedia{}
	p, ok := photo.(*tg.Photo)
	if !ok || p == nil {
		return media
	}
	bestW, bestH := 0, 0
	for _, size := range p.Sizes {
		var w, h int
		switch s := size.(type) {
		case *tg.PhotoSize:
			w, h = s.W, s.H
		case *tg.PhotoSizeProgressive:
			w, h = s.W, s.H
		default:
			continue
		}
		if w*h > bestW*bestH {
			bestW, bestH = w, h
		}
	}
	media.Width, media.Height = bestW, bestH
	if bestW > 0 && bestH > 0 {
		media.ThumbHint = fmt.Sprintf("%d×%d", bestW, bestH)
	}
	return media
}

// documentMedia 按 Document.Attributes 判定 audio / video / file，贴纸归为 other（018-B）。
// MimeType、SizeBytes 取自 Document；FileName 取自 DocumentAttributeFilename。
func documentMedia(m *tg.MessageMediaDocument) (domain.MessageKind, *domain.MessageMedia) {
	media := &domain.MessageMedia{}
	doc, ok := m.Document.(*tg.Document)
	if !ok || doc == nil {
		// DocumentEmpty 没有可展示的元数据，归为 other 兜底。
		return domain.MessageKindOther, media
	}
	media.MimeType = doc.MimeType
	media.SizeBytes = doc.Size
	kind := domain.MessageKindFile
	for _, attr := range doc.Attributes {
		switch a := attr.(type) {
		case *tg.DocumentAttributeSticker:
			// 贴纸（新版 TL 层 imageSticker 已并入 sticker 属性）
			return domain.MessageKindOther, media
		case *tg.DocumentAttributeAudio:
			kind = domain.MessageKindAudio
			media.DurationSec = a.Duration
		case *tg.DocumentAttributeVideo:
			kind = domain.MessageKindVideo
			media.DurationSec = int(a.Duration)
			media.Width = a.W
			media.Height = a.H
		case *tg.DocumentAttributeFilename:
			media.FileName = a.FileName
		}
	}
	// 媒体级 Voice 标志（无 audio 属性时）也算 audio。
	if kind == domain.MessageKindFile && m.Voice {
		kind = domain.MessageKindAudio
	}
	return kind, media
}

// webPageMedia 提取链接预览元数据（018-B）。
// Description 保持原文，截断由渲染层负责（与 view.MessageMedia 的注释约定一致）。
func webPageMedia(wp tg.WebPageClass) *domain.MessageMedia {
	media := &domain.MessageMedia{}
	if page, ok := wp.(*tg.WebPage); ok && page != nil {
		media.URL = page.URL
		media.Title = page.Title
		media.Description = page.Description
	}
	return media
}
