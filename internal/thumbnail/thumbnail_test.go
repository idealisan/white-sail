package thumbnail

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
)

// 数据全部为合成构造，不涉及真实会话。

func photoMsg(sizes ...tg.PhotoSizeClass) *tg.Message {
	return &tg.Message{Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{
		ID: 9999, Sizes: sizes,
	}}}
}

// TestPickRankPrefersSmallestCovering 选档：优先能覆盖目标显示宽度（430 DIP）
// 的最小档；"m" 只有 320px 不够，应升到 "x"（800px）。
func TestPickRankPrefersSmallestCovering(t *testing.T) {
	msg := photoMsg(
		&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 3000},
		&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 20000},
		&tg.PhotoSize{Type: "x", W: 800, H: 800, Size: 60000},
		&tg.PhotoSize{Type: "y", W: 1280, H: 1280, Size: 240000},
	)
	spec, ok := FromMessage(msg)
	if !ok {
		t.Fatal("应选出缩略图档位")
	}
	if spec.Source != SourcePhoto || spec.Rank != "x" || spec.SizeBytes != 60000 {
		t.Fatalf("应选 x(800px) 档: %+v", spec)
	}
	if spec.CacheKey() != "photo:9999:x" {
		t.Fatalf("缓存键 = %q", spec.CacheKey())
	}
	entry := spec.FileEntry(42)
	if entry.ID != "photo:9999:x" || entry.Source != "photo" || entry.TelegramID != 9999 ||
		entry.SizeKind != "x" || entry.SizeBytes != 60000 || entry.PeerID != 42 {
		t.Fatalf("file 表索引项 = %+v", entry)
	}
}

// TestPickRankPrefersMWhenPresent 有 "m"（320px）但没有更大档时，在不超过显示
// 宽度的小图里仍优先 "m" 这类中档而不是最小 "s"。
func TestPickRankPrefersMWhenPresent(t *testing.T) {
	spec, ok := FromMessage(photoMsg(
		&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 3000},
		&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 20000},
	))
	if !ok || spec.Rank != "m" {
		t.Fatalf("应取最大档 m: %+v ok=%v", spec, ok)
	}
}

// TestPickRankFallsBackToLargest 小图只有小档时取最大档（此例 "m" 体积最大）。
func TestPickRankFallsBackToLargest(t *testing.T) {
	spec, ok := FromMessage(photoMsg(
		&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 3000},
		&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 20000},
	))
	if !ok || spec.Rank != "m" {
		t.Fatalf("应回退到最大档 m: %+v ok=%v", spec, ok)
	}
}

// TestPickRankSkipsStripped 只有内联占位（stripped / cached）时不下缩略图。
func TestPickRankSkipsStripped(t *testing.T) {
	msg := photoMsg(
		&tg.PhotoStrippedSize{Type: "i", Bytes: []byte{1, 2, 3}},
		&tg.PhotoCachedSize{Type: "b", W: 50, H: 50, Bytes: []byte{4}},
	)
	if _, ok := FromMessage(msg); ok {
		t.Fatal("只有 stripped / cached 占位时不应选档")
	}
}

// TestPickRankProgressive 渐进式 JPEG 用最后一档字节数。
func TestPickRankProgressive(t *testing.T) {
	msg := photoMsg(&tg.PhotoSizeProgressive{Type: "m", W: 320, H: 320, Sizes: []int{100, 9000}})
	spec, ok := FromMessage(msg)
	if !ok || spec.Rank != "m" || spec.SizeBytes != 9000 {
		t.Fatalf("渐进式应取最后一档字节: %+v ok=%v", spec, ok)
	}
}

// TestFromMessageDocument 文档：优先 Thumbs，其次 VideoThumbs，贴纸整段取。
func TestFromMessageDocument(t *testing.T) {
	docMsg := func(doc *tg.Document) *tg.Message {
		return &tg.Message{Media: &tg.MessageMediaDocument{Document: doc}}
	}
	// 普通视频：Thumbs 里选 m。
	spec, ok := FromMessage(docMsg(&tg.Document{ID: 5555, Thumbs: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "m", W: 320, H: 180, Size: 7000},
	}}))
	if !ok || spec.Source != SourceDocument || spec.Rank != "m" || spec.CacheKey() != "document:5555:m" {
		t.Fatalf("视频缩略图: %+v ok=%v", spec, ok)
	}
	// 只有 VideoThumbs：从帧图里选。
	spec, ok = FromMessage(docMsg(&tg.Document{ID: 6666, VideoThumbs: []tg.VideoSizeClass{
		&tg.VideoSize{Type: "m", W: 320, H: 180, Size: 8000},
	}}))
	if !ok || spec.Rank != "m" {
		t.Fatalf("VideoThumbs: %+v ok=%v", spec, ok)
	}
	// 贴纸：无 Thumbs，整段取（扩展名 webp）。
	spec, ok = FromMessage(docMsg(&tg.Document{ID: 7777, Size: 40000,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{}}}))
	if !ok || spec.Rank != "" || spec.CacheKey() != "document:7777:full" {
		t.Fatalf("贴纸: %+v ok=%v", spec, ok)
	}
	// 超大动态贴纸：维持占位。
	if _, ok := FromMessage(docMsg(&tg.Document{ID: 8888, Size: 4 << 20,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{}}})); ok {
		t.Fatal("超过上限的贴纸不应整段下载")
	}
}

// memStore 是最小的内存缓存实现，用于 Loader 单测。
type memStore struct {
	mu    sync.Mutex
	files map[string][]byte
	entry map[string]cache.FileEntry
}

func newMemStore() *memStore {
	return &memStore{files: map[string][]byte{}, entry: map[string]cache.FileEntry{}}
}

func (m *memStore) LoadFile(_ context.Context, id string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.files[id]
	return data, ok, nil
}

func (m *memStore) SaveFile(_ context.Context, f cache.FileEntry, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[f.ID] = append([]byte(nil), data...)
	m.entry[f.ID] = f
	return nil
}

// TestLoaderLoadAndCache Loader 首次下载写入缓存，第二次命中不再下载（AC-C6 分流靠 SaveFile）。
func TestLoaderLoadAndCache(t *testing.T) {
	store := newMemStore()
	var calls atomic.Int32
	l := NewLoader(store, func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error) {
		calls.Add(1)
		if _, ok := loc.(*tg.InputPhotoFileLocation); !ok {
			t.Fatalf("应使用 InputPhotoFileLocation，实际 %T", loc)
		}
		return []byte("jpeg-bytes"), nil
	})
	spec, ok := FromMessage(photoMsg(&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 2048}))
	if !ok {
		t.Fatal("应选出档位")
	}
	data, err := l.Load(context.Background(), spec)
	if err != nil || string(data) != "jpeg-bytes" {
		t.Fatalf("Load: %q %v", data, err)
	}
	if got := store.entry["photo:9999:m"]; got.SizeBytes != 2048 || got.Source != "photo" {
		t.Fatalf("缓存索引项不对: %+v", got)
	}
	if _, err := l.Load(context.Background(), spec); err != nil {
		t.Fatalf("第二次 Load: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("命中缓存不应重复下载，实际下载 %d 次", calls.Load())
	}
}

// TestLoaderSingleFlight 并发请求同一缩略图只下载一次。
func TestLoaderSingleFlight(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	l := NewLoader(newMemStore(), func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error) {
		calls.Add(1)
		<-gate
		return []byte("once"), nil
	})
	spec, _ := FromMessage(photoMsg(&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 4}))

	// 先让一个 goroutine 进入下载并把 inflight 登记好，再放开其余并发请求；
	// 否则全部 goroutine 可能同时判定「无人下载」，各自发起一次请求。
	started := make(chan struct{})
	l2fetch := l.Fetch
	l.Fetch = func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error) {
		select {
		case <-started:
		default:
			close(started)
		}
		return l2fetch(ctx, loc)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := l.Load(context.Background(), spec); err != nil {
			errs <- err
		}
	}()
	<-started
	for i := 0; i < 7; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := l.Load(context.Background(), spec); err != nil {
				errs <- err
			}
		}()
	}
	close(gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发 Load: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("并发去重后应只下载 1 次，实际 %d", calls.Load())
	}
}

// TestLoaderExpired 文件引用失效映射为 ErrExpired。
func TestLoaderExpired(t *testing.T) {
	l := NewLoader(newMemStore(), func(ctx context.Context, loc tg.InputFileLocationClass) ([]byte, error) {
		return nil, errors.New("rpc error: FILE_REFERENCE_EXPIRED")
	})
	spec, _ := FromMessage(photoMsg(&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 4}))
	if _, err := l.Load(context.Background(), spec); !errors.Is(err, ErrExpired) {
		t.Fatalf("应返回 ErrExpired，实际 %v", err)
	}
}

// TestLoaderNoFetch 无 Fetch 或空 spec 直接报错，不 panic。
func TestLoaderNoFetch(t *testing.T) {
	if _, err := NewLoader(nil, nil).Load(context.Background(), Spec{}); !errors.Is(err, ErrNoThumb) {
		t.Fatalf("空 spec 应返回 ErrNoThumb: %v", err)
	}
}

// TestSanitizeRank 档位名收敛成安全文件名。
func TestSanitizeRank(t *testing.T) {
	cases := map[string]string{"m": "m", "p": "p", "": "x", "a/b": "a_b"}
	for in, want := range cases {
		if got := sanitizeRank(in); got != want {
			t.Fatalf("sanitizeRank(%q) = %q, want %q", in, got, want)
		}
	}
}
