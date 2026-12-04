package domain

import "github.com/gotd/td/tg"

// Kind 把 tg.MessageMediaClass 归类为字符串常量，取值与 view.MessageKind 一致。
// nil / MessageMediaEmpty 归为 "text"（纯文本）。
func Kind(media tg.MessageMediaClass) string {
	switch m := media.(type) {
	case nil, *tg.MessageMediaEmpty:
		return "text"
	case *tg.MessageMediaPhoto:
		return "photo"
	case *tg.MessageMediaDocument:
		return documentKind(m)
	case *tg.MessageMediaWebPage:
		return "link"
	case *tg.MessageMediaGeo, *tg.MessageMediaGeoLive, *tg.MessageMediaVenue:
		return "location"
	case *tg.MessageMediaContact:
		return "contact"
	case *tg.MessageMediaPoll:
		return "poll"
	case *tg.MessageMediaDice:
		return "dice"
	case *tg.MessageMediaGame:
		return "game"
	case *tg.MessageMediaStory:
		return "story"
	default:
		return "other"
	}
}

// documentKind 按 Document.Attributes 判定 voice / audio / video / video_note /
// sticker / gif / file。
func documentKind(m *tg.MessageMediaDocument) string {
	doc, ok := m.Document.(*tg.Document)
	if !ok || doc == nil {
		return "other"
	}
	kind := "file"
	for _, attr := range doc.Attributes {
		switch a := attr.(type) {
		case *tg.DocumentAttributeSticker:
			kind = "sticker"
		case *tg.DocumentAttributeAnimated:
			if kind == "file" {
				kind = "gif"
			}
		case *tg.DocumentAttributeAudio:
			if a.Voice {
				kind = "voice"
			} else {
				kind = "audio"
			}
		case *tg.DocumentAttributeVideo:
			if a.RoundMessage {
				kind = "video_note"
			} else {
				kind = "video"
			}
		}
	}
	if kind == "file" && m.Voice {
		kind = "voice"
	}
	return kind
}

// Dimensions 返回媒体展示尺寸 (宽, 高)；未知返回 (0,0)。
func Dimensions(media tg.MessageMediaClass) (int, int) {
	return dimensions(media)
}

// AspectRatio 返回媒体宽高比；未知返回 0。
func AspectRatio(media tg.MessageMediaClass) float32 {
	w, h := dimensions(media)
	if w <= 0 || h <= 0 {
		return 0
	}
	return float32(w) / float32(h)
}

// ThumbHint 返回 "宽×高" 尺寸提示；未知返回空串。
func ThumbHint(media tg.MessageMediaClass) string {
	w, h := dimensions(media)
	if w <= 0 || h <= 0 {
		return ""
	}
	return itoa(int64(w)) + "×" + itoa(int64(h))
}

// dimensions 从图片 / 视频媒体中提取展示尺寸。
func dimensions(media tg.MessageMediaClass) (int, int) {
	switch m := media.(type) {
	case *tg.MessageMediaPhoto:
		if p, ok := m.Photo.(*tg.Photo); ok {
			return largestSize(p.Sizes)
		}
	case *tg.MessageMediaDocument:
		if doc, ok := m.Document.(*tg.Document); ok {
			for _, attr := range doc.Attributes {
				if a, ok := attr.(*tg.DocumentAttributeVideo); ok {
					return a.W, a.H
				}
				if a, ok := attr.(*tg.DocumentAttributeImageSize); ok {
					return a.W, a.H
				}
			}
		}
	}
	return 0, 0
}

func largestSize(sizes []tg.PhotoSizeClass) (int, int) {
	bestW, bestH := 0, 0
	for _, size := range sizes {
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
	return bestW, bestH
}
