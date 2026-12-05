package ui

// 缩略图解码缓存的回归测试（docs/026 §6、§10）：缓存清理 / 淘汰后 app 会重写
// 同名渲染文件，UI 必须按 CacheEpoch 作废解码结果，否则会一直显示旧图或占位。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/idealisan/white-sail/internal/view"
)

// writeSyntheticPNG 在测试目录写一张纯色 PNG（合成数据，不读真实媒体）。
func writeSyntheticPNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestThumbnailSourceInvalidatedOnCacheEpoch 验证 CacheEpoch 变化后解码缓存作废。
func TestThumbnailSourceInvalidatedOnCacheEpoch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo-x.jpg")
	writeSyntheticPNG(t, path, color.RGBA{10, 200, 30, 255})
	app := New(State{Screen: view.ScreenMain, SelectedChatID: 1}, Callbacks{})

	first := app.thumbnailSource(path)
	if first == nil {
		t.Fatal("首次读取应解码成功")
	}
	if again := app.thumbnailSource(path); again != first {
		t.Fatal("未变化时应复用解码缓存")
	}

	// 模拟缓存清理：文件内容被重写（路径不变），并推送递增的 CacheEpoch。
	writeSyntheticPNG(t, path, color.RGBA{240, 20, 20, 255})
	next := app.state
	next.CacheEpoch = app.state.CacheEpoch + 1
	app.SetState(next)

	if src := app.thumbnailSource(path); src == nil {
		t.Fatal("CacheEpoch 变化后应重新解码")
	}
	if app.thumbnailSources[path] == first {
		t.Fatal("CacheEpoch 变化后应作废旧解码结果")
	}
}
