package mediadownload

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/idealisan/white-sail/internal/cache"
)

// fakeInvoker 是最小 tg.Invoker：upload.getFile 返回合成字节，其余方法返回空结果。
// 全部数据为测试合成数据，不接触任何真实用户媒体。
type fakeInvoker struct {
	data  []byte
	calls int
}

func (f *fakeInvoker) Invoke(_ context.Context, input bin.Encoder, output bin.Decoder) error {
	var buf bin.Buffer
	switch req := input.(type) {
	case *tg.UploadGetFileRequest:
		f.calls++
		// 只返回当前 offset 起的一段数据；长度小于 partSize 时下载器视为末尾。
		start := int(req.Offset)
		if start > len(f.data) {
			start = len(f.data)
		}
		end := start + req.Limit
		if end > len(f.data) {
			end = len(f.data)
		}
		file := &tg.UploadFile{Type: &tg.StorageFileJpeg{}, Bytes: f.data[start:end]}
		if err := file.Encode(&buf); err != nil {
			return err
		}
	case *tg.UploadGetFileHashesRequest:
		// 空 vector：下载器默认不校验哈希，这里只保证有合法响应。
		vec := &tg.FileHashVector{}
		if err := vec.Encode(&buf); err != nil {
			return err
		}
	default:
		return errors.New("fakeInvoker: 未预期的请求")
	}
	return output.Decode(&buf)
}

// fakeStore 只覆盖文件相关方法；内嵌接口让其余方法满足 cache.Store（本包不会调用）。
type fakeStore struct {
	cache.Store
	entries map[string][]byte
}

func (s *fakeStore) LoadFile(_ context.Context, id string) ([]byte, bool, error) {
	data, ok := s.entries[id]
	return data, ok, nil
}

func (s *fakeStore) SaveFile(_ context.Context, f cache.FileEntry, data []byte) error {
	if s.entries == nil {
		s.entries = make(map[string][]byte)
	}
	s.entries[f.ID] = append([]byte(nil), data...)
	return nil
}

func TestThumbnailPhoto(t *testing.T) {
	data := []byte("synthetic-thumbnail-jpeg")
	api := &fakeInvoker{data: data}
	store := &fakeStore{entries: make(map[string][]byte)}
	dir := t.TempDir()
	d := New(api, store, dir)

	msg := &tg.Message{
		ID: 42,
		Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{
			ID: 7001, AccessHash: 123, FileReference: []byte("ref"),
			Sizes: []tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 111},
				&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 222},
				&tg.PhotoSize{Type: "y", W: 800, H: 600, Size: 333},
			},
		}},
	}

	path, err := d.Thumbnail(context.Background(), msg)
	if err != nil {
		t.Fatalf("Thumbnail 失败: %v", err)
	}
	// 缩略图档位优先 "m"，ID 形如 photo:<id>:<thumb>。
	wantID := "photo:7001:m"
	wantPath := filepath.Join(dir, "thumbs", "photo-7001-m.jpg")
	if path != wantPath {
		t.Fatalf("路径=%q want %q", path, wantPath)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("本地文件不存在: %v", err)
	}
	got, ok := store.entries[wantID]
	if !ok || !bytes.Equal(got, data) {
		t.Fatalf("缓存 %s 未写入或内容不符: ok=%v got=%q", wantID, ok, got)
	}
	if api.calls == 0 {
		t.Fatal("fakeInvoker 未收到 upload.getFile 请求")
	}
	if hit, exists := d.CachedPath(wantID); !exists || hit != wantPath {
		t.Fatalf("CachedPath(%s)=%q,%v want %q,true", wantID, hit, exists, wantPath)
	}
}

func TestThumbnailDocument(t *testing.T) {
	data := []byte("synthetic-doc-thumb")
	api := &fakeInvoker{data: data}
	store := &fakeStore{entries: make(map[string][]byte)}
	dir := t.TempDir()
	d := New(api, store, dir)

	msg := &tg.Message{
		ID: 43,
		Media: &tg.MessageMediaDocument{Document: &tg.Document{
			ID: 8002, AccessHash: 456, FileReference: []byte("ref"),
			Thumbs: []tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "y", W: 800, H: 600, Size: 333},
				&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 222},
			},
		}},
	}

	path, err := d.Thumbnail(context.Background(), msg)
	if err != nil {
		t.Fatalf("Thumbnail 失败: %v", err)
	}
	wantID := "document:8002:m"
	wantPath := filepath.Join(dir, "thumbs", "document-8002-m.jpg")
	if path != wantPath {
		t.Fatalf("路径=%q want %q", path, wantPath)
	}
	if _, ok := store.entries[wantID]; !ok {
		t.Fatalf("缓存 %s 未写入", wantID)
	}
}

func TestFileOriginal(t *testing.T) {
	data := []byte("synthetic-original-file")
	api := &fakeInvoker{data: data}
	store := &fakeStore{entries: make(map[string][]byte)}
	dir := t.TempDir()
	d := New(api, store, dir)

	msg := &tg.Message{
		ID: 44,
		Media: &tg.MessageMediaDocument{Document: &tg.Document{
			ID: 9003, AccessHash: 789, FileReference: []byte("ref"), Size: int64(len(data)),
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeAudio{Voice: true, Duration: 7, Waveform: []byte{1, 2, 3}},
			},
		}},
	}

	path, err := d.File(context.Background(), msg, "voice")
	if err != nil {
		t.Fatalf("File 失败: %v", err)
	}
	// 原文件档位为空，ID 形如 document:<id>:。
	wantID := "document:9003:"
	wantPath := filepath.Join(dir, "files", "document-9003")
	if path != wantPath {
		t.Fatalf("路径=%q want %q", path, wantPath)
	}
	if got := store.entries[wantID]; !bytes.Equal(got, data) {
		t.Fatalf("缓存内容不符: got=%q want=%q", got, data)
	}
}

func TestPickPhotoSize(t *testing.T) {
	sizes := []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "y", W: 800, H: 600, Size: 333},
		&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 111},
		&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 222},
	}
	if got, ok := pickPhotoSize(sizes, false); !ok || got.GetType() != "m" {
		t.Fatalf("缩略图档位=%v,%v want m,true", got, ok)
	}
	if got, ok := pickPhotoSize(sizes, true); !ok || got.GetType() != "y" {
		t.Fatalf("原图档位=%v,%v want y,true", got, ok)
	}
	if _, ok := pickPhotoSize(nil, false); ok {
		t.Fatal("空 sizes 不应选中档位")
	}
	// 无已知档位时按面积回退：缩略图取最小、原图取最大。
	fallback := []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "q", Size: 10},
		&tg.PhotoSize{Type: "r", Size: 50},
	}
	if got, ok := pickPhotoSize(fallback, false); !ok || photoSizeBytes(got) != 10 {
		t.Fatalf("回退缩略图=%v,%v want 10,true", got, ok)
	}
	if got, ok := pickPhotoSize(fallback, true); !ok || photoSizeBytes(got) != 50 {
		t.Fatalf("回退原图=%v,%v want 50,true", got, ok)
	}
}

func TestMediaIDAndEntry(t *testing.T) {
	id := mediaID("photo", 7001, "m")
	if id != "photo:7001:m" {
		t.Fatalf("mediaID=%q", id)
	}
	entry, err := fileEntryFromID(id, 55)
	if err != nil {
		t.Fatalf("fileEntryFromID: %v", err)
	}
	if entry.ID != id || entry.Source != "photo" || entry.TelegramID != 7001 ||
		entry.SizeKind != "m" || entry.PeerID != 55 {
		t.Fatalf("entry=%+v", entry)
	}
	if _, err := fileEntryFromID("bad-id", 0); err == nil {
		t.Fatal("非法 ID 应返回错误")
	}
}

func TestCachedPathMiss(t *testing.T) {
	d := New(&fakeInvoker{}, &fakeStore{entries: make(map[string][]byte)}, t.TempDir())
	if _, ok := d.CachedPath("photo:1:m"); ok {
		t.Fatal("未缓存的 ID 不应命中")
	}
}
