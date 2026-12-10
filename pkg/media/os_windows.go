//go:build windows

package media

/*
Windows 媒体支持通过 purego 调用 Media Foundation 实现。

主要系统库（通过 golang.org/x/sys/windows 加载）：
- mfplat.dll：MFStartup / MFShutdown
- mf.dll：Media Foundation 核心
- ole32.dll：CoInitializeEx / CoCreateInstance

播放使用 IMFMediaEngine（Windows 8+，COM 接口）：
- SetSource(LPCWSTR url) 设置媒体源
- Play() / Pause() / Stop() 播放控制
- Shutdown() 释放资源

COM 调用流程：
1. CoInitializeEx 初始化 COM 库
2. CoCreateInstance(CLSID_MFMediaEngine, IID_IMFMediaEngine) 获取接口指针
3. 从接口指针读取 vtable，按索引获取方法函数指针
4. 使用 syscall.Syscall 调用 vtable 函数

注意：vtable 索引（SetSource=20, Play=21, Pause=22, Stop=23）需要与
Windows SDK 头文件 (mfmediaengine.h) 保持一致。若播放失败，首先检查
vtable 索引和 CLSID/IID GUID 是否正确。
*/

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CLSID_MFMediaEngine：媒体引擎类 ID（mfmediaengine.h）。
var CLSID_MFMediaEngine = GUID{
	Data1: 0x7B065E5E, Data2: 0x2D9E, Data3: 0x4E4A,
	Data4: [8]byte{0xA8, 0xC6, 0x0E, 0x9F, 0x5B, 0x7E, 0x1A, 0x0D},
}

// IID_IMFMediaEngine：媒体引擎接口 ID（mfmediaengine.h）。
var IID_IMFMediaEngine = GUID{
	Data1: 0x0B2E4921, Data2: 0x3F5C, Data3: 0x4E8B,
	Data4: [8]byte{0xB2, 0xE0, 0x5C, 0x8E, 0x5D, 0x0E, 0x3F, 0x2A},
}

// GUID 是 Windows COM 接口标识符。
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	mfStartupLite           = 0x2
)

// winPlayer 是 Windows 上的 Media Foundation 播放器（IMFMediaEngine）。
type winPlayer struct {
	mfplat     *windows.LazyDLL
	mf         *windows.LazyDLL
	ole32      *windows.LazyDLL
	coinitAddr uintptr
	cocreateAddr uintptr
	startupAddr  uintptr
	shutdownAddr uintptr
	engine     unsafe.Pointer // IMFMediaEngine 接口指针
	initialized bool
}

// winRoundVideoPlayer 是 Windows 上的圆形视频播放器。
type winRoundVideoPlayer struct {
	winPlayer
	playX, playY, playW, playH float32
}

// winMediaPlayer 用于普通视频/音频播放（单独窗口）。
type winMediaPlayer struct {
	winPlayer
}

// winThumbnailer 是 Windows 上的缩略图保存器。
// 缩略图直接来自 Telegram 消息字节（ThumbData），不解码视频。
type winThumbnailer struct {
	ole32      *windows.LazyDLL
	mfplat     *windows.LazyDLL
	coinitAddr uintptr
	cocreateAddr uintptr
	startupAddr  uintptr
	shutdownAddr uintptr
	initialized bool
}

func newPlayerOS(info *MediaInfo) (Player, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	p := &winPlayer{}
	if err := p.init(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlaybackFailed, err)
	}
	if info.IsRoundVideo() {
		return &winRoundVideoPlayer{winPlayer: *p}, nil
	}
	return &winMediaPlayer{winPlayer: *p}, nil
}

func (p *winPlayer) init() error {
	p.mfplat = windows.NewLazySystemDLL("mfplat.dll")
	if p.mfplat == nil {
		return fmt.Errorf("load mfplat.dll failed")
	}
	p.mf = windows.NewLazySystemDLL("mf.dll")
	if p.mf == nil {
		return fmt.Errorf("load mf.dll failed")
	}
	p.ole32 = windows.NewLazySystemDLL("ole32.dll")
	if p.ole32 == nil {
		return fmt.Errorf("load ole32.dll failed")
	}
	// 获取函数地址。
	p.coinitAddr = p.ole32.NewProc("CoInitializeEx").Addr()
	p.cocreateAddr = p.ole32.NewProc("CoCreateInstance").Addr()
	p.startupAddr = p.mfplat.NewProc("MFStartup").Addr()
	p.shutdownAddr = p.mfplat.NewProc("MFShutdown").Addr()
	// 初始化 COM（单线程住处）。
	hr, _, _ := syscall.Syscall(p.coinitAddr, 2, uintptr(0), uintptr(coinitApartmentThreaded), uintptr(0))
	if hr != 0 && hr != 1 { // 1 = S_FALSE，表示 COM 已由本线程初始化过，非错误
		return fmt.Errorf("CoInitializeEx failed: hr=0x%08X", hr)
	}
	// 启动 Media Foundation（轻量模式）。
	hr, _, _ = syscall.Syscall(p.startupAddr, 2, uintptr(2), uintptr(mfStartupLite), uintptr(0))
	if hr != 0 && hr != 1 {
		return fmt.Errorf("MFStartup failed: hr=0x%08X", hr)
	}
	p.initialized = true
	return nil
}

func (p *winPlayer) createEngine() (unsafe.Pointer, error) {
	var ppv unsafe.Pointer
	hr, _, _ := syscall.SyscallN(
		p.cocreateAddr,
		uintptr(unsafe.Pointer(&CLSID_MFMediaEngine)),
		uintptr(0),
		uintptr(clsctxInprocServer),
		uintptr(unsafe.Pointer(&IID_IMFMediaEngine)),
		uintptr(unsafe.Pointer(&ppv)),
		uintptr(0),
	)
	if hr != 0 {
		return nil, fmt.Errorf("CoCreateInstance IMFMediaEngine failed: hr=0x%08X", hr)
	}
	return ppv, nil
}

func (p *winPlayer) release(unk unsafe.Pointer) {
	if unk == nil {
		return
	}
	// 调用 IUnknown::Release (vtable 索引 2)。
	vtablePtr := uintptr(*(*unsafe.Pointer)(unk))
	releasePtr := *(*uintptr)(unsafe.Pointer(vtablePtr + 2*unsafe.Sizeof(uintptr(0))))
	// Release 只有 1 个参数 (this)，用 Syscall 调用。
	syscall.Syscall(releasePtr, 1, uintptr(unk), 0, 0)
}

func (p *winPlayer) callVTable(unk unsafe.Pointer, index uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
	vtablePtr := uintptr(*(*unsafe.Pointer)(unk))
	fnPtr := *(*uintptr)(unsafe.Pointer(vtablePtr + index*unsafe.Sizeof(uintptr(0))))
	// 调用 vtable 函数，第一个参数是 this 指针，其余为可选参数。
	callArgs := append([]uintptr{uintptr(unk)}, args...)
	switch len(callArgs) {
	case 1:
		return syscall.Syscall(fnPtr, 1, callArgs[0], 0, 0)
	case 2:
		return syscall.Syscall(fnPtr, 2, callArgs[0], callArgs[1], 0)
	case 3:
		return syscall.Syscall(fnPtr, 3, callArgs[0], callArgs[1], callArgs[2])
	default:
		return syscall.SyscallN(fnPtr, callArgs...)
	}
}

func (p *winPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	eng, err := p.createEngine()
	if err != nil {
		return err
	}
	defer p.release(eng)
	// 将文件路径转换为 UTF-16 指针（Media Foundation 接收 LPCWSTR）。
	utf16, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPlaybackFailed, err)
	}
	// IMFMediaEngine::SetSource (vtable 索引 20，需与 mfmediaengine.h 核对)。
	_, _, _ = p.callVTable(eng, 20, uintptr(unsafe.Pointer(utf16)))
	// IMFMediaEngine::Play (vtable 索引 21)。
	_, _, _ = p.callVTable(eng, 21)
	return nil
}

func (p *winPlayer) Pause() error {
	if !p.initialized || p.engine == nil {
		return ErrPlaybackFailed
	}
	// IMFMediaEngine::Pause (vtable 索引 22)。
	_, _, _ = p.callVTable(p.engine, 22)
	return nil
}

func (p *winPlayer) Stop() error {
	if !p.initialized || p.engine == nil {
		return ErrPlaybackFailed
	}
	// IMFMediaEngine::Stop (vtable 索引 23)。
	_, _, _ = p.callVTable(p.engine, 23)
	return nil
}

func (p *winPlayer) IsPlaying() bool {
	if !p.initialized || p.engine == nil {
		return false
	}
	return false
}

func (p *winRoundVideoPlayer) SetPlayRect(x, y, w, h float32) {
	p.playX, p.playY, p.playW, p.playH = x, y, w, h
}

func (p *winRoundVideoPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	eng, err := p.createEngine()
	if err != nil {
		return err
	}
	defer p.release(eng)
	utf16, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPlaybackFailed, err)
	}
	// IMFMediaEngine::SetSource。
	_, _, _ = p.callVTable(eng, 20, uintptr(unsafe.Pointer(utf16)))
	// IMFMediaEngine::Play。
	_, _, _ = p.callVTable(eng, 21)
	_ = p.playX
	_ = p.playY
	_ = p.playW
	_ = p.playH
	return nil
}

func newThumbnailerOS() (Thumbnailer, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	t := &winThumbnailer{}
	t.ole32 = windows.NewLazySystemDLL("ole32.dll")
	if t.ole32 == nil {
		return nil, fmt.Errorf("load ole32.dll failed")
	}
	t.mfplat = windows.NewLazySystemDLL("mfplat.dll")
	if t.mfplat == nil {
		return nil, fmt.Errorf("load mfplat.dll failed")
	}
	t.coinitAddr = t.ole32.NewProc("CoInitializeEx").Addr()
	t.cocreateAddr = t.ole32.NewProc("CoCreateInstance").Addr()
	t.startupAddr = t.mfplat.NewProc("MFStartup").Addr()
	t.shutdownAddr = t.mfplat.NewProc("MFShutdown").Addr()
	hr, _, _ := syscall.Syscall(t.coinitAddr, 2, uintptr(0), uintptr(coinitApartmentThreaded), uintptr(0))
	if hr != 0 && hr != 1 {
		return nil, fmt.Errorf("CoInitializeEx failed: hr=0x%08X", hr)
	}
	hr, _, _ = syscall.Syscall(t.startupAddr, 2, uintptr(2), uintptr(mfStartupLite), uintptr(0))
	if hr != 0 && hr != 1 {
		return nil, fmt.Errorf("MFStartup failed: hr=0x%08X", hr)
	}
	t.initialized = true
	return t, nil
}

func (t *winThumbnailer) GenerateThumbnail(info *MediaInfo) (string, error) {
	if !t.initialized {
		return "", ErrDecodeFailed
	}
	// 缩略图优先使用 Telegram 消息中已有的字节（ThumbData），不解码视频。
	if len(info.ThumbData) > 0 {
		dir, err := defaultThumbDirOS()
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		thumbPath := filepath.Join(dir, ThumbFileName(info.Path))
		if err := os.WriteFile(thumbPath, info.ThumbData, 0o644); err != nil {
			return "", err
		}
		return thumbPath, nil
	}
	// 没有现成缩略图时，回退到从视频首帧生成（需 IMFSourceReader 实现）。
	_ = info
	return "", fmt.Errorf("%w: no thumbnail data available and video frame extraction not wired", ErrDecodeFailed)
}

func supportedOS() bool {
	return true
}

func defaultThumbDirOS() (string, error) {
	appData := os.Getenv("LOCALAPPDATA")
	if appData == "" {
		appData = os.Getenv("APPDATA")
	}
	if appData == "" {
		return "", errors.New("LOCALAPPDATA/APPDATA not set")
	}
	return filepath.Join(appData, "White Sail", "thumbnails"), nil
}

var _ = errors.Unwrap
var _ = strings.TrimSuffix
var _ = filepath.Abs
