// Package thumbnail 负责消息缩略图（图片 / GIF / 视频封面 / 贴纸）的档位选择、
// 下载去重与本地落盘（docs/035 P2）。
//
// 约束（docs/026 §6）：
//   - 只缓存缩略图档位，不下载原图 / 原视频 / 原文件；
//   - 缓存写入统一交给 cache.Store 的 file 表：按 Telegram 声明的档位字节数
//     预判 16 KB 分流，≥16 KB 落 cache/files/thumbs/，小图进 cache.db；
//   - 本包不记录、不打印媒体内容，日志只写类型 / ID / 档位 / 字节数；
//   - tg.* 类型不出本包（与 docs/026 AC-C9 同思路：UI / view 不依赖 gotd）。
package thumbnail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
)

// 常见错误。
var (
	// ErrNoThumb：这条媒体没有可下载的缩略图档位（只有内联占位、位置消息等）。
	ErrNoThumb = errors.New("thumbnail: 无可下载的缩略图")
	// ErrExpired：Telegram 返回 FILE_REFERENCE_EXPIRED 等失效错误，需要刷新消息。
	ErrExpired = errors.New("thumbnail: 文件引用已失效")
)

// Source 是缩略图来源：图片走 Photo，文档（视频 / GIF / 贴纸）走 Document。
type Source string

const (
	SourcePhoto    Source = "photo"
	SourceDocument Source = "document"
)

// Spec 描述一次缩略图请求：从哪条消息的哪个媒体对象取哪一档。
type Spec struct {
	Source Source
	// ID 是 Telegram 侧的文件 ID（Photo.ID / Document.ID）。
	ID int64
	// Rank 是档位（PhotoSize.Type / VideoSize.Type）；空串表示取完整文件
	// （只用于体积受限的贴纸）。
	Rank string
	// SizeBytes 是该档位 Telegram 给出的字节数（未知为 0）。
	SizeBytes int64

	photo *tg.Photo
	doc   *tg.Document
}

// CacheKey 是缩略图的唯一键，形如 photo:12345:m。
func (s Spec) CacheKey() string {
	return string(s.Source) + ":" + formatID(s.ID) + ":" + sanitizeRank(s.rankOrFull())
}

// FileEntry 构造 cache.file 表的索引项（docs/026 §4.3）。
// peerID 是归属会话，供以后按会话清理使用；扩展名不影响索引。
func (s Spec) FileEntry(peerID int64) cache.FileEntry {
	return cache.FileEntry{
		ID:         s.CacheKey(),
		PeerID:     peerID,
		Source:     string(s.Source),
		TelegramID: s.ID,
		SizeKind:   sanitizeRank(s.rankOrFull()),
		SizeBytes:  s.SizeBytes,
	}
}

func (s Spec) rankOrFull() string {
	if s.Rank == "" {
		return "full"
	}
	return s.Rank
}

func (s Spec) empty() bool { return s.photo == nil && s.doc == nil }

const (
	// thumbTargetWidth 是选档时假定要覆盖的最大显示宽度（DIP，图片卡上限 430；
	// 贴纸上限 224 更小，统一按 430 选不会明显浪费）。
	thumbTargetWidth = 430
	// stickerFullCap 是允许整段下载的贴纸上限（字节）；超过时 P2 维持占位。
	stickerFullCap = 512 << 10
)

// photoRanks 是档位优先级：m（320px）、x（800px）、s（100px）、y（1280px）、
// w、b、a、c、d。选第一个能覆盖 thumbTargetWidth 的档位；都覆盖不了取 y（最大）。
// 新客户端会返回 p / i / u 等新档位，未识别时忽略。
var photoRanks = []string{"m", "x", "s", "y", "w", "b", "a", "c", "d"}

// FromMessage 从 tg.Message 的媒体构造缩略图请求；没有可用档位时 ok=false。
func FromMessage(m *tg.Message) (Spec, bool) {
	if m == nil || m.Media == nil {
		return Spec{}, false
	}
	switch media := m.Media.(type) {
	case *tg.MessageMediaPhoto:
		photo, _ := media.Photo.(*tg.Photo)
		if photo == nil {
			return Spec{}, false
		}
		if rank, size, ok := pickRank(sizesOf(photo.Sizes)); ok {
			return Spec{Source: SourcePhoto, ID: photo.ID, Rank: rank, SizeBytes: size, photo: photo}, true
		}
		return Spec{}, false
	case *tg.MessageMediaDocument:
		doc, _ := media.Document.(*tg.Document)
		if doc == nil {
			return Spec{}, false
		}
		if rank, size, ok := pickRank(sizesOf(doc.Thumbs)); ok {
			return Spec{Source: SourceDocument, ID: doc.ID, Rank: rank, SizeBytes: size, doc: doc}, true
		}
		if rank, size, ok := pickVideoRank(doc.VideoThumbs); ok {
			return Spec{Source: SourceDocument, ID: doc.ID, Rank: rank, SizeBytes: size, doc: doc}, true
		}
		// 贴纸通常没有 Thumbs，只能整段取；限制体积，太大则维持占位。
		if isSticker(doc) && doc.Size > 0 && doc.Size <= stickerFullCap {
			return Spec{Source: SourceDocument, ID: doc.ID, SizeBytes: doc.Size, doc: doc}, true
		}
		return Spec{}, false
	}
	return Spec{}, false
}

// rankSize 是候选档位的简化视图。
type rankSize struct {
	rank string
	// bytes 是该档位字节数；0 表示未知（stripped / cached 占位）。
	bytes int64
	// pixels 是长边像素（Telegram PhotoSize 的 W；如 "m" 档 320×240 的 W=320）；
	// 0 表示未知。
	pixels int
}

// sizesOf 把 PhotoSizeClass 列表归一成 rankSize，跳过无像素信息的内联占位。
func sizesOf(sizes []tg.PhotoSizeClass) []rankSize {
	out := make([]rankSize, 0, len(sizes))
	for _, s := range sizes {
		switch v := s.(type) {
		case *tg.PhotoSize:
			out = append(out, rankSize{rank: v.Type, bytes: int64(v.Size), pixels: int(v.W)})
		case *tg.PhotoSizeProgressive:
			var b int64
			if n := len(v.Sizes); n > 0 {
				b = int64(v.Sizes[n-1])
			}
			out = append(out, rankSize{rank: v.Type, bytes: b, pixels: int(v.W)})
		}
	}
	return out
}

// pickVideoRank 为视频封面（VideoThumbs）选档，规则同 pickRank。
func pickVideoRank(thumbs []tg.VideoSizeClass) (string, int64, bool) {
	sizes := make([]rankSize, 0, len(thumbs))
	for _, t := range thumbs {
		if v, ok := t.(*tg.VideoSize); ok {
			sizes = append(sizes, rankSize{rank: v.Type, bytes: int64(v.Size), pixels: int(v.W)})
		}
	}
	return pickRank(sizes)
}

// pickRank 按 photoRanks 优先级选档。
// Telegram 的 PhotoSize.W/H 是短边/长边像素（如 "m" 档是 320×240 表示宽 320、
// 高 240，W 即长边），因此按长边（W）与 thumbTargetWidth 比较：
//   - 取第一个长边 >= thumbTargetWidth 的档位（更小档位都会糊）；
//   - 都覆盖不了则取最大档。
func pickRank(sizes []rankSize) (string, int64, bool) {
	if len(sizes) == 0 {
		return "", 0, false
	}
	// 按优先级收集可用档位，同档位出现多次时取字节数最大的（质量最好）。
	var ordered []rankSize
	seen := map[string]bool{}
	for _, rank := range photoRanks {
		best := -1
		for i, s := range sizes {
			if s.rank != rank || (s.bytes == 0 && s.pixels == 0) {
				continue
			}
			if best < 0 || s.bytes > sizes[best].bytes {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		ordered = append(ordered, sizes[best])
		seen[rank] = true
	}
	// 未识别的新档位（p / i / u 等）按字节数排序放在末尾。
	for _, s := range sizes {
		if !seen[s.rank] && s.bytes > 0 {
			ordered = append(ordered, s)
		}
	}
	if len(ordered) == 0 {
		return "", 0, false
	}
	for _, s := range ordered {
		if s.pixels >= thumbTargetWidth {
			return s.rank, s.bytes, true
		}
	}
	largest := ordered[0]
	for _, s := range ordered[1:] {
		if s.bytes > largest.bytes {
			largest = s
		}
	}
	return largest.rank, largest.bytes, true
}

func isSticker(doc *tg.Document) bool {
	for _, a := range doc.Attributes {
		if _, ok := a.(*tg.DocumentAttributeSticker); ok {
			return true
		}
	}
	return false
}

// Fetcher 把 Telegram 文件位置的内容写成字节：客户端层注入，便于测试替换。
type Fetcher func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error)

// Store 是 Loader 需要的最小缓存接口（cache.Store 的子集）。
type Store interface {
	LoadFile(ctx context.Context, id string) ([]byte, bool, error)
	SaveFile(ctx context.Context, f cache.FileEntry, data []byte) error
}

// Loader 按需下载缩略图并写入缓存；同一缩略图并发请求只下载一次。
type Loader struct {
	// Store 是缓存库（cache.Store）。
	Store Store
	// Fetch 是注入的下载实现。
	Fetch Fetcher

	mu       sync.Mutex
	inflight map[string]*entry
}

type entry struct {
	done chan struct{}
	data []byte
	err  error
}

// NewLoader 构造 Loader。
func NewLoader(store Store, fetch Fetcher) *Loader {
	return &Loader{Store: store, Fetch: fetch, inflight: map[string]*entry{}}
}

// Load 返回缩略图内容；未缓存时下载并写入缓存。未命中且下载失败返回错误。
func (l *Loader) Load(ctx context.Context, spec Spec) ([]byte, error) {
	if l == nil || spec.empty() {
		return nil, ErrNoThumb
	}
	if l.Store == nil || l.Fetch == nil {
		return nil, errors.New("thumbnail: Loader 未配置")
	}
	key := spec.CacheKey()
	if data, ok, err := l.Store.LoadFile(ctx, key); err == nil && ok && len(data) > 0 {
		return data, nil
	}

	l.mu.Lock()
	if l.inflight == nil {
		l.inflight = map[string]*entry{}
	}
	if e, ok := l.inflight[key]; ok {
		l.mu.Unlock()
		select {
		case <-e.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return e.data, e.err
	}
	e := &entry{done: make(chan struct{})}
	l.inflight[key] = e
	l.mu.Unlock()

	data, err := l.download(ctx, spec)
	l.mu.Lock()
	delete(l.inflight, key)
	l.mu.Unlock()
	e.data, e.err = data, err
	close(e.done)
	return data, err
}

// download 执行一次下载并写入缓存库。
func (l *Loader) download(ctx context.Context, spec Spec) ([]byte, error) {
	loc, err := spec.location()
	if err != nil {
		return nil, err
	}
	data, err := l.Fetch(ctx, loc)
	if err != nil {
		if isExpired(err) {
			return nil, ErrExpired
		}
		return nil, fmt.Errorf("thumbnail: 下载失败: %w", err)
	}
	if len(data) == 0 {
		return nil, ErrNoThumb
	}
	if err := l.Store.SaveFile(ctx, spec.FileEntry(0), data); err != nil {
		return nil, fmt.Errorf("thumbnail: 写入缓存: %w", err)
	}
	slog.Debug("缩略图已缓存", "source", spec.Source, "id", spec.ID,
		"rank", spec.Rank, "bytes", len(data))
	return data, nil
}

func (s Spec) location() (tg.InputFileLocationClass, error) {
	switch {
	case s.photo != nil:
		return s.photo.AsInputPhotoFileLocation(s.rankOrEmpty()), nil
	case s.doc != nil:
		return s.doc.AsInputDocumentFileLocation(s.rankOrEmpty()), nil
	}
	return nil, ErrNoThumb
}

// rankOrEmpty 返回档位；完整文件（贴纸）传空串，Telegram 约定为取原文件。
func (s Spec) rankOrEmpty() string { return s.Rank }

// isExpired 识别文件引用失效类错误：这些情况需要重新拉取消息拿新 reference。
func isExpired(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToUpper(err.Error())
	return strings.Contains(msg, "FILE_REFERENCE_EXPIRED") ||
		strings.Contains(msg, "FILE_REFERENCE_INVALID") ||
		strings.Contains(msg, "FILEREF_UPGRADE_NEEDED")
}

func formatID(id int64) string { return fmt.Sprintf("%d", id) }

// sanitizeRank 把档位名收敛为安全文件名；空串返回 x。
func sanitizeRank(rank string) string {
	var b strings.Builder
	for _, r := range rank {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "x"
	}
	return b.String()
}
