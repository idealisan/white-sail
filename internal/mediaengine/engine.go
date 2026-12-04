//go:build !windows

// Package mediaengine 通过 purego 以 dlopen 方式加载由 mediakit 子项目产出的
// 单一自包含动态库（libmediakit），把 C ABI 封装成纯 Go 接口。
//
// 本包严格遵守 pure Go 无 cgo 的约束：不 import "C"，只依赖 purego。
// 动态库缺失或加载失败时返回 ErrEngineUnavailable，调用方应优雅降级
// （显示占位图 / 不播放），不要让错误冒泡到 UI 层导致崩溃。
package mediaengine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/idealisan/white-sail/internal/config"
)

// ErrEngineUnavailable 表示媒体引擎不可用（动态库缺失、不可加载或符号缺失）。
// 所有因环境问题导致的失败都应包装该错误，方便上层用 errors.Is 判断并降级。
var ErrEngineUnavailable = errors.New("媒体引擎不可用")

const (
	libBaseName  = "libmediakit"
	libEnvVar    = "WHITE_SAIL_MEDIA_LIB"
	cacheDirName = "cache"
)

// 便于测试注入，生产代码使用 dataDir / executablePath 的真实实现。
var (
	dataDirFn    = config.DataDir
	executableFn = os.Executable
	dlopenFn     = purego.Dlopen
	dlsymFn      = purego.Dlsym
	dlcloseFn    = purego.Dlclose
	syscallN     = purego.SyscallN
)

// Engine 持有 dlopen 句柄与各 C 函数符号地址。
// Engine 的方法可以被多个 goroutine 调用；Close 是幂等的。
type Engine struct {
	handle uintptr
	closed atomic.Bool

	decodeAudio    uintptr
	videoThumbnail uintptr
	duration       uintptr
	free           uintptr
	version        uintptr
}

// Open 按优先级定位并加载 libmediakit：
//  1. 环境变量 WHITE_SAIL_MEDIA_LIB 指定的路径（必须指向具体文件）；
//  2. 应用数据目录下 cache/libmediakit.<ext>；
//  3. 可执行文件同目录下的 libmediakit.<ext>。
//
// 找不到文件、加载失败或关键符号缺失时返回包装了 ErrEngineUnavailable 的错误。
func Open() (*Engine, error) {
	path, err := locate()
	if err != nil {
		return nil, err
	}
	return openPath(path)
}

// openPath 加载指定路径的动态库并解析全部 C ABI 符号。
func openPath(path string) (*Engine, error) {
	handle, err := dlopenFn(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("%w: 加载 %q 失败: %v", ErrEngineUnavailable, path, err)
	}

	e := &Engine{handle: handle}
	symbols := []struct {
		name string
		dst  *uintptr
	}{
		{"mediakit_decode_audio", &e.decodeAudio},
		{"mediakit_video_thumbnail", &e.videoThumbnail},
		{"mediakit_duration", &e.duration},
		{"mediakit_free", &e.free},
		{"mediakit_version", &e.version},
	}
	for _, s := range symbols {
		addr, symErr := dlsymFn(handle, s.name)
		if symErr != nil || addr == 0 {
			_ = dlcloseFn(handle)
			if symErr == nil {
				symErr = errors.New("符号地址为空")
			}
			return nil, fmt.Errorf("%w: 库 %q 缺少符号 %s: %v", ErrEngineUnavailable, path, s.name, symErr)
		}
		*s.dst = addr
	}
	return e, nil
}

// locate 按优先级返回第一个存在的动态库路径。
func locate() (string, error) {
	var candidates []string

	if p := os.Getenv(libEnvVar); p != "" {
		candidates = append(candidates, p)
	}
	if dir, err := dataDirFn(); err == nil && dir != "" {
		candidates = append(candidates, filepath.Join(dir, cacheDirName, libFileName()))
	}
	if exe, err := executableFn(); err == nil && exe != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), libFileName()))
	}

	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: 未找到 %s（已尝试 %d 个候选路径）", ErrEngineUnavailable, libFileName(), len(candidates))
}

// libFileName 按当前操作系统返回动态库文件名。
func libFileName() string {
	switch runtime.GOOS {
	case "darwin":
		return libBaseName + ".dylib"
	case "linux":
		return libBaseName + ".so"
	case "windows":
		return libBaseName + ".dll"
	default:
		return libBaseName + ".so"
	}
}

// callInt 调用返回 int 的 C 函数，返回码 0 表示成功。
func (e *Engine) callInt(fn uintptr, args ...uintptr) error {
	if e == nil || e.closed.Load() || fn == 0 {
		return ErrEngineUnavailable
	}
	r1, _, _ := syscallN(fn, args...)
	if int(r1) != 0 {
		return fmt.Errorf("媒体引擎调用失败（返回码 %d）", int(r1))
	}
	return nil
}

// DecodeAudio 把音频文件解码为 s16le 单声道 PCM。
// 返回的采样率来自引擎（out_rate），PCM 数据会从引擎缓冲区复制到 Go 内存。
// 无论成功失败，引擎分配的缓冲区都会通过 mediakit_free 释放。
func (e *Engine) DecodeAudio(path string, rate int) ([]int16, int, error) {
	if e == nil || e.closed.Load() || e.decodeAudio == 0 || e.free == 0 {
		return nil, 0, ErrEngineUnavailable
	}
	cPath, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: 路径含 NUL 字节", ErrEngineUnavailable)
	}

	var outPCM *byte
	var outLen int32
	var outRate int32
	callErr := e.callInt(e.decodeAudio,
		uintptr(unsafe.Pointer(cPath)),
		uintptr(rate),
		uintptr(unsafe.Pointer(&outPCM)),
		uintptr(unsafe.Pointer(&outLen)),
		uintptr(unsafe.Pointer(&outRate)),
	)
	if outPCM != nil {
		defer e.freePtr(unsafe.Pointer(outPCM))
	}
	if callErr != nil {
		return nil, 0, callErr
	}
	if outLen <= 0 || outPCM == nil {
		return nil, 0, errors.New("媒体引擎返回空 PCM")
	}
	if outRate <= 0 || outRate > math.MaxInt32 {
		return nil, 0, fmt.Errorf("媒体引擎返回非法采样率 %d", outRate)
	}

	// 长度是采样数（int16 个数），不是字节数。
	samples := int(outLen)
	if samples > int(^uint(0)>>1)/int(unsafe.Sizeof(int16(0))) {
		return nil, 0, errors.New("PCM 长度溢出")
	}
	src := unsafe.Slice(outPCM, samples*int(unsafe.Sizeof(int16(0))))
	pcm := make([]int16, samples)
	for i := range pcm {
		off := i * 2
		pcm[i] = int16(uint16(src[off]) | uint16(src[off+1])<<8) // s16le
	}
	return pcm, int(outRate), nil
}

// VideoThumbnail 从视频文件提取一帧并编码为 JPEG。
// 返回的字节切片是引擎缓冲区的副本，缓冲区会被 mediakit_free 释放。
func (e *Engine) VideoThumbnail(path string, maxW int) ([]byte, error) {
	if e == nil || e.closed.Load() || e.videoThumbnail == 0 || e.free == 0 {
		return nil, ErrEngineUnavailable
	}
	cPath, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("%w: 路径含 NUL 字节", ErrEngineUnavailable)
	}

	var outJPEG *byte
	var outLen int32
	callErr := e.callInt(e.videoThumbnail,
		uintptr(unsafe.Pointer(cPath)),
		uintptr(maxW),
		uintptr(unsafe.Pointer(&outJPEG)),
		uintptr(unsafe.Pointer(&outLen)),
	)
	if outJPEG != nil {
		defer e.freePtr(unsafe.Pointer(outJPEG))
	}
	if callErr != nil {
		return nil, callErr
	}
	if outLen <= 0 || outJPEG == nil {
		return nil, errors.New("媒体引擎返回空缩略图")
	}
	return append([]byte(nil), unsafe.Slice(outJPEG, int(outLen))...), nil
}

// Duration 读取音频/视频时长，单位由秒转换为 time.Duration。
func (e *Engine) Duration(path string) (time.Duration, error) {
	if e == nil || e.closed.Load() || e.duration == 0 {
		return 0, ErrEngineUnavailable
	}
	cPath, err := syscall.BytePtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("%w: 路径含 NUL 字节", ErrEngineUnavailable)
	}

	var seconds float64
	if callErr := e.callInt(e.duration,
		uintptr(unsafe.Pointer(cPath)),
		uintptr(unsafe.Pointer(&seconds)),
	); callErr != nil {
		return 0, callErr
	}
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > float64(math.MaxInt64)/float64(time.Second) {
		return 0, fmt.Errorf("媒体引擎返回非法时长 %v", seconds)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

// Version 返回引擎版本字符串；引擎不可用时返回空字符串。
func (e *Engine) Version() string {
	if e == nil || e.closed.Load() || e.version == 0 {
		return ""
	}
	addr, _, _ := syscallN(e.version)
	if addr == 0 {
		return ""
	}
	// 通过 Go 变量的地址做 uintptr -> unsafe.Pointer 转换，避免直接把整数当指针，
	// 同时让 GC 看到这段内存（SyscallN 的返回值是纯标量）。
	p := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	return goString((*byte)(p))
}

// goString 读取引擎返回的 NUL 结尾 C 字符串。
func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for ptr := p; *ptr != 0; ptr = (*byte)(unsafe.Add(unsafe.Pointer(ptr), 1)) {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Close 释放 dlopen 句柄，幂等。
func (e *Engine) Close() error {
	if e == nil || e.closed.Swap(true) {
		return nil
	}
	return dlcloseFn(e.handle)
}

// freePtr 调用 mediakit_free 释放引擎分配的缓冲区。
func (e *Engine) freePtr(p unsafe.Pointer) {
	if e.free == 0 || p == nil {
		return
	}
	_, _, _ = syscallN(e.free, uintptr(p))
}
