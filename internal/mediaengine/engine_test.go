//go:build !windows

package mediaengine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// 测试全部使用 TMP 下的合成文件，不读取任何真实用户消息或媒体内容。
func TestLocateEnvOverride(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "synthetic-"+libFileName())
	writeFakeLib(t, fake)

	t.Setenv(libEnvVar, fake)

	got, err := locate()
	if err != nil {
		t.Fatalf("locate: %v", err)
	}
	if got != fake {
		t.Fatalf("locate() = %q, 期望环境变量路径 %q", got, fake)
	}
}

func TestLocatePriority(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	exeDir := filepath.Join(dir, "exe")
	if err := os.MkdirAll(filepath.Join(dataDir, cacheDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	dataLib := filepath.Join(dataDir, cacheDirName, libFileName())
	exeLib := filepath.Join(exeDir, libFileName())
	writeFakeLib(t, dataLib)
	writeFakeLib(t, exeLib)

	t.Setenv(libEnvVar, "")
	restore := swapLocators(t, dataDir, filepath.Join(exeDir, "white-sail"))
	defer restore()

	got, err := locate()
	if err != nil {
		t.Fatalf("locate: %v", err)
	}
	if got != dataLib {
		t.Fatalf("locate() = %q, 期望数据目录优先 %q", got, dataLib)
	}

	// 去掉数据目录候选后，应回退到可执行文件同目录。
	restore2 := swapLocators(t, filepath.Join(dir, "missing-data"), filepath.Join(exeDir, "white-sail"))
	defer restore2()
	got, err = locate()
	if err != nil {
		t.Fatalf("locate: %v", err)
	}
	if got != exeLib {
		t.Fatalf("locate() = %q, 期望可执行文件同目录 %q", got, exeLib)
	}
}

func TestOpenMissingReturnsErrEngineUnavailable(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.lib")
	t.Setenv(libEnvVar, missing)

	// 指向不存在的路径时，locate 会跳过该候选，最终找不到任何库；
	// openPath 直接加载不存在的路径也必须返回 ErrEngineUnavailable。
	if _, err := locate(); !errors.Is(err, ErrEngineUnavailable) {
		t.Fatalf("locate() err = %v, 期望包装 ErrEngineUnavailable", err)
	}
	if _, err := openPath(missing); !errors.Is(err, ErrEngineUnavailable) {
		t.Fatalf("openPath() err = %v, 期望包装 ErrEngineUnavailable", err)
	}
}

func TestLibFileName(t *testing.T) {
	// 当前平台上必定是对应扩展名之一，且带 libmediakit 前缀。
	name := libFileName()
	if name != "libmediakit.dylib" && name != "libmediakit.so" && name != "libmediakit.dll" {
		t.Fatalf("libFileName() = %q", name)
	}
}

func TestEngineMethodsWithoutLibrary(t *testing.T) {
	// 零值 Engine（未 Open）的所有方法应返回 ErrEngineUnavailable / 空值，
	// 保证上层在库缺失时不会 panic。
	var e *Engine
	if _, _, err := e.DecodeAudio("synthetic.wav", 44100); !errors.Is(err, ErrEngineUnavailable) {
		t.Fatalf("DecodeAudio err = %v", err)
	}
	if _, err := e.VideoThumbnail("synthetic.mp4", 320); !errors.Is(err, ErrEngineUnavailable) {
		t.Fatalf("VideoThumbnail err = %v", err)
	}
	if _, err := e.Duration("synthetic.wav"); !errors.Is(err, ErrEngineUnavailable) {
		t.Fatalf("Duration err = %v", err)
	}
	if got := e.Version(); got != "" {
		t.Fatalf("Version() = %q, 期望空字符串", got)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("Close err = %v", err)
	}
}

func writeFakeLib(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("synthetic fixture, not a real library"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// swapLocators 临时替换定位函数，返回恢复函数。
func swapLocators(t *testing.T, dataDir, exePath string) func() {
	t.Helper()
	oldData, oldExe := dataDirFn, executableFn
	dataDirFn = func() (string, error) { return dataDir, nil }
	executableFn = func() (string, error) { return exePath, nil }
	return func() { dataDirFn, executableFn = oldData, oldExe }
}
