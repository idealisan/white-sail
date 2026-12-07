package telegram

// 本文件：tg 媒体的归类 / 尺寸提取（原 domain/media.go，随充血模型下沉到适配器）。
// 归类结果是 domain.MessageKind 的字符串取值，与 view.MessageKind 一致。

import "github.com/gotd/td/tg"

// mediaKind 把 tg.MessageMediaClass 归类为字符串常量。
// nil / MessageMediaEmpty 归为 "text"（纯文本）。
func mediaKind(media tg.MessageMediaClass) string {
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

// mediaDimensions 返回媒体展示尺寸 (宽, 高)；未知返回 (0,0)。
func mediaDimensions(media tg.MessageMediaClass) (int, int) {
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

// mediaThumbHint 返回 "宽×高" 尺寸提示；未知返回空串。
func mediaThumbHint(media tg.MessageMediaClass) string {
	w, h := mediaDimensions(media)
	if w <= 0 || h <= 0 {
		return ""
	}
	return itoaTelegram(int64(w)) + "×" + itoaTelegram(int64(h))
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

// itoaTelegram 是极简 int64 转字符串（避免引入 strconv 依赖链，语义同 strconv.FormatInt）。
func itoaTelegram(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
