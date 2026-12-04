// Package mediadownload 负责把 Telegram 消息的缩略图 / 原文件下载到本地，
// 并以 cache.FileEntry 建立索引，供 view 层投影出可直接渲染的本地路径。
//
// 本包只依赖 pure Go（gotd/td 的 downloader），不依赖 FFMPEG / cgo。
// 所有下载日志只记录 id / 大小 / 类型等元数据，绝不打印媒体内容。
package mediadownload

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
)

// mediaDownloader 是包级下载器：允许 CDN 重定向（当客户端支持时），
// 与 internal/telegram/avatars.go 的 avatarDownloader 用法一致。
var mediaDownloader = downloader.NewDownloader().WithAllowCDN(true)

// Downloader 下载 Telegram 消息媒体并写入本地缓存。
type Downloader struct {
	api tg.Invoker  // Telegram RPC 调用入口
	ca  cache.Store // 文件索引 / 字节缓存
	dir string      // 本地媒体文件目录
}

// New 创建下载器。dir 是本地媒体目录（缩略图写 dir/thumbs，原文件写 dir/files）。
func New(api tg.Invoker, ca cache.Store, dir string) *Downloader {
	return &Downloader{api: api, ca: ca, dir: dir}
}

// Thumbnail 下载消息的服务端缩略图，返回本地文件路径。
// 图片取 Photo.Sizes，视频 / 文档取 Document.Thumbs；语音波形由服务端直接给出，无需下载。
func (d *Downloader) Thumbnail(ctx context.Context, msg *tg.Message) (string, error) {
	if d == nil || msg == nil {
		return "", fmt.Errorf("mediadownload: 空下载器或消息")
	}
	loc, id, sizeBytes, err := thumbLocation(msg)
	if err != nil {
		return "", err
	}
	return d.fetch(ctx, loc, id, peerIDOf(msg), sizeBytes, true)
}

// File 下载消息的原文件（图片原图 / 语音 / 视频 / 文档），返回本地文件路径。
// kind 仅用于日志标注（photo / audio / voice / video / file 等），不决定内容。
func (d *Downloader) File(ctx context.Context, msg *tg.Message, kind string) (string, error) {
	if d == nil || msg == nil {
		return "", fmt.Errorf("mediadownload: 空下载器或消息")
	}
	loc, id, sizeBytes, err := fileLocation(msg)
	if err != nil {
		return "", err
	}
	return d.fetch(ctx, loc, id, peerIDOf(msg), sizeBytes, false)
}

// CachedPath 按缓存 ID 判断是否已缓存，命中时返回本地文件路径。
// 缓存命中但本地文件缺失时（例如小文件只存 DB），按缓存字节重建文件。
func (d *Downloader) CachedPath(id string) (string, bool) {
	if d == nil || d.ca == nil || id == "" {
		return "", false
	}
	ctx := context.Background()
	data, ok, err := d.ca.LoadFile(ctx, id)
	if err != nil || !ok {
		return "", false
	}
	path := d.pathForID(id)
	if _, statErr := os.Stat(path); statErr != nil {
		if writeErr := writeLocal(path, data); writeErr != nil {
			slog.Warn("mediadownload 重建缓存文件失败", "file_id", id,
				"size", len(data), "err", writeErr)
			return "", false
		}
	}
	return path, true
}

// fetch 下载位置到内存，写入本地文件与缓存，返回本地路径。
func (d *Downloader) fetch(ctx context.Context, loc tg.InputFileLocationClass, id string,
	peerID int64, sizeBytes int64, thumb bool) (string, error) {
	if d.api == nil || d.ca == nil {
		return "", fmt.Errorf("mediadownload: 未配置 Telegram 客户端或缓存")
	}
	started := time.Now()
	var buf bytes.Buffer
	builder := mediaDownloader.Download(tg.NewClient(d.api), loc)
	if sizeBytes > 0 {
		builder = builder.WithSize(sizeBytes)
	}
	if _, err := builder.Stream(ctx, &buf); err != nil {
		slog.Warn("mediadownload 下载失败", "file_id", id, "size", sizeBytes,
			"elapsed_ms", time.Since(started).Milliseconds(), "err", err)
		return "", fmt.Errorf("下载媒体 %s: %w", id, err)
	}
	data := buf.Bytes()
	path := d.pathForID(id)
	if err := writeLocal(path, data); err != nil {
		return "", fmt.Errorf("写入媒体文件 %s: %w", id, err)
	}
	entry, err := fileEntryFromID(id, peerID)
	if err != nil {
		return "", err
	}
	entry.SizeBytes = int64(len(data))
	if err := d.ca.SaveFile(ctx, entry, data); err != nil {
		// 本地文件已落盘；缓存写失败按未命中处理，但保留文件避免重复下载失败时丢失。
		slog.Warn("mediadownload 写入缓存失败", "file_id", id, "size", len(data), "err", err)
		return "", fmt.Errorf("缓存媒体 %s: %w", id, err)
	}
	slog.Info("mediadownload 下载完成", "file_id", id, "thumb", thumb,
		"size", len(data), "elapsed_ms", time.Since(started).Milliseconds())
	return path, nil
}

// writeLocal 原子写入本地文件（先写临时文件再改名），目录自动创建。
func writeLocal(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".part-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// peerIDOf 从消息的 PeerID 取会话 / 用户 ID；取不到返回 0。
func peerIDOf(msg *tg.Message) int64 {
	if msg == nil {
		return 0
	}
	switch p := msg.PeerID.(type) {
	case *tg.PeerUser:
		return p.UserID
	case *tg.PeerChat:
		return p.ChatID
	case *tg.PeerChannel:
		return p.ChannelID
	default:
		return 0
	}
}

// thumbLocation 从消息提取服务端缩略图的下载位置、缓存 ID 与大小。
func thumbLocation(msg *tg.Message) (tg.InputFileLocationClass, string, int64, error) {
	if msg == nil || msg.Media == nil {
		return nil, "", 0, fmt.Errorf("mediadownload: 消息无媒体")
	}
	switch m := msg.Media.(type) {
	case *tg.MessageMediaPhoto:
		photo, ok := m.Photo.(*tg.Photo)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 空图片")
		}
		size, ok := pickPhotoSize(photo.Sizes, false)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 图片无可用档位")
		}
		kind := size.GetType()
		loc := photo.AsInputPhotoFileLocation(kind)
		return loc, mediaID("photo", photo.ID, kind), photoSizeBytes(size), nil
	case *tg.MessageMediaDocument:
		doc, ok := m.Document.(*tg.Document)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 空文档")
		}
		size, ok := pickPhotoSize(doc.Thumbs, false)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 文档无缩略图")
		}
		kind := size.GetType()
		loc := doc.AsInputDocumentFileLocation(kind)
		return loc, mediaID("document", doc.ID, kind), photoSizeBytes(size), nil
	default:
		return nil, "", 0, fmt.Errorf("mediadownload: 媒体不支持缩略图下载: %T", msg.Media)
	}
}

// fileLocation 从消息提取原文件的下载位置、缓存 ID 与大小。
func fileLocation(msg *tg.Message) (tg.InputFileLocationClass, string, int64, error) {
	if msg == nil || msg.Media == nil {
		return nil, "", 0, fmt.Errorf("mediadownload: 消息无媒体")
	}
	switch m := msg.Media.(type) {
	case *tg.MessageMediaPhoto:
		photo, ok := m.Photo.(*tg.Photo)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 空图片")
		}
		// 原图：ThumbSize 留空；用最大档的尺寸作为 WithSize 提示。
		size, _ := pickPhotoSize(photo.Sizes, true)
		return photo.AsInputPhotoFileLocation(""), mediaID("photo", photo.ID, ""), photoSizeBytes(size), nil
	case *tg.MessageMediaDocument:
		doc, ok := m.Document.(*tg.Document)
		if !ok {
			return nil, "", 0, fmt.Errorf("mediadownload: 空文档")
		}
		return doc.AsInputDocumentFileLocation(""), mediaID("document", doc.ID, ""), doc.Size, nil
	default:
		return nil, "", 0, fmt.Errorf("mediadownload: 媒体不支持原文件下载: %T", msg.Media)
	}
}

// thumbRanks / fileRanks 是 Telegram photoSize.type 的常见档位优先级。
// 缩略图优先中等尺寸（列表显示够用且省流量）；原图优先最大档。
var (
	thumbRanks = []string{"m", "s", "x", "y", "w", "b", "a", "c", "d", "f"}
	fileRanks  = []string{"w", "y", "x", "m", "s", "b", "a", "c", "d", "f"}
)

// pickPhotoSize 按用途从 sizes 中选择档位。
// original 为真时取最大档，否则取适合列表展示的中等档；
// 都不匹配时按字节面积回退（原图取最大、缩略图取最小）。
func pickPhotoSize(sizes []tg.PhotoSizeClass, original bool) (tg.PhotoSizeClass, bool) {
	if len(sizes) == 0 {
		return nil, false
	}
	ranks := thumbRanks
	if original {
		ranks = fileRanks
	}
	for _, want := range ranks {
		for _, s := range sizes {
			if s != nil && s.GetType() == want {
				return s, true
			}
		}
	}
	// 回退：按字节大小排序；同时过滤掉类型为空的非法档位。
	var best tg.PhotoSizeClass
	for _, s := range sizes {
		if s == nil || s.GetType() == "" {
			continue
		}
		if best == nil {
			best = s
			continue
		}
		bs, fs := photoSizeBytes(s), photoSizeBytes(best)
		if (!original && bs < fs) || (original && bs > fs) {
			best = s
		}
	}
	return best, best != nil
}

// photoSizeBytes 取 PhotoSizeClass 的字节数，兼容渐进式 JPEG（取最大前缀）。
func photoSizeBytes(s tg.PhotoSizeClass) int64 {
	switch v := s.(type) {
	case *tg.PhotoSize:
		if v == nil {
			return 0
		}
		return int64(v.Size)
	case *tg.PhotoSizeProgressive:
		if v == nil || len(v.Sizes) == 0 {
			return 0
		}
		return int64(v.Sizes[len(v.Sizes)-1])
	default:
		return 0
	}
}

// mediaID 生成缓存 ID：photo:<id>:<档位> / document:<id>:<档位>。
// 档位为空表示原文件。
func mediaID(source string, id int64, thumb string) string {
	return source + ":" + strconv.FormatInt(id, 10) + ":" + thumb
}

// fileEntryFromID 从缓存 ID 还原 FileEntry（不含 SizeBytes，由调用方填）。
func fileEntryFromID(id string, peerID int64) (cache.FileEntry, error) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return cache.FileEntry{}, fmt.Errorf("mediadownload: 非法缓存 ID %q", id)
	}
	telegramID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return cache.FileEntry{}, fmt.Errorf("mediadownload: 非法缓存 ID %q: %w", id, err)
	}
	return cache.FileEntry{
		ID:         id,
		PeerID:     peerID,
		Source:     safeName(parts[0]),
		TelegramID: telegramID,
		SizeKind:   safeName(parts[2]),
	}, nil
}

// pathForID 按缓存 ID 约定返回本地文件路径：
// 缩略图 dir/thumbs/<source>-<id>-<档位>.jpg，原文件 dir/files/<source>-<id>。
func (d *Downloader) pathForID(id string) string {
	parts := strings.Split(id, ":")
	source, num, thumb := "unknown", "0", ""
	if len(parts) == 3 {
		source, num, thumb = parts[0], parts[1], parts[2]
	}
	source = safeName(source)
	if thumb == "" {
		return filepath.Join(d.dir, "files", source+"-"+safeName(num))
	}
	return filepath.Join(d.dir, "thumbs", source+"-"+safeName(num)+"-"+safeName(thumb)+".jpg")
}

// safeName 把外部字符串收敛成安全的文件名片段，避免路径穿越。
func safeName(s string) string {
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}
