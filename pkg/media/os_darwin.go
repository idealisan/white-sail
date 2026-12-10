//go:build darwin

package media

/*
macOS 媒体支持通过 purego 调用 AVFoundation 框架（Objective-C）实现。

主要系统框架：
- AVFoundation：AVURLAsset、AVPlayerItem、AVPlayer、AVAssetImageGenerator
- CoreMedia：CMTime
- CoreFoundation：CFURL、CFString
- libobjc.dylib：objc_getClass / objc_msgSend / sel_registerName

在 macOS 上，purego 使用 dlopen/dlsym 加载框架符号（不使用 cgo）。
由于 objc_msgSend 是可变参数函数，不同参数数量需要不同的函数签名。

播放使用 AVPlayer：
1. NSString.stringWithUTF8String_ 创建文件路径字符串
2. NSURL.fileURLWithPath_ 创建文件 URL
3. AVURLAsset.URLAssetWithURL_ 创建媒体资源
4. AVPlayerItem.playerItemWithAsset_ 创建播放项
5. AVPlayer.playerWithPlayerItem_ 创建播放器
6. AVPlayer.play 播放

圆形视频在 message block 内播放，需要 AVPlayerLayer 关联到自定义视图。
具体的 objc_msgSend 调用链需在 macOS 上根据 AVFoundation API 逐步补充。
*/

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// macOS 系统框架路径。
const (
	frameworkAVFoundation   = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"
	frameworkCoreMedia      = "/System/Library/Frameworks/CoreMedia.framework/CoreMedia"
	frameworkCoreFoundation = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	libObjC                 = "/usr/lib/libobjc.dylib"
)

// Objective-C 运行时函数签名（固定参数数量，供 purego.RegisterFunc 绑定）。
type (
	funcObjcGetClass     func(*int8) unsafe.Pointer // id
	funcObjcMsgSend0     func(unsafe.Pointer, unsafe.Pointer) unsafe.Pointer // id, 0 参数
	funcObjcMsgSend1     func(unsafe.Pointer, unsafe.Pointer, unsafe.Pointer) unsafe.Pointer // id, 1 参数
	funcObjcMsgSend2     func(unsafe.Pointer, unsafe.Pointer, unsafe.Pointer, unsafe.Pointer) unsafe.Pointer // id, 2 参数
	funcObjcMsgSend3     func(unsafe.Pointer, unsafe.Pointer, unsafe.Pointer, unsafe.Pointer, unsafe.Pointer) unsafe.Pointer // id, 3 参数
	funcSelRegisterName  func(*int8) unsafe.Pointer // SEL
)

// darwinPlayer 是 macOS 上的 AVFoundation 播放器。
type darwinPlayer struct {
	avFoundation   uintptr
	coreMedia      uintptr
	coreFoundation uintptr
	libobjc        uintptr
	objcGetClass   funcObjcGetClass
	objcMsgSend0   funcObjcMsgSend0
	objcMsgSend1   funcObjcMsgSend1
	objcMsgSend2   funcObjcMsgSend2
	objcMsgSend3   funcObjcMsgSend3
	selRegisterName funcSelRegisterName
	player         unsafe.Pointer // AVPlayer 实例 (id)
	initialized    bool
}

// darwinRoundVideoPlayer 是 macOS 上的圆形视频播放器。
type darwinRoundVideoPlayer struct {
	darwinPlayer
	playX, playY, playW, playH float32
}

// darwinMediaPlayer 用于普通视频/音频播放（单独窗口）。
type darwinMediaPlayer struct {
	darwinPlayer
}

// darwinThumbnailer 是 macOS 上的缩略图保存器。
// 缩略图直接来自 Telegram 消息字节（ThumbData），不解码视频。
type darwinThumbnailer struct {
	libobjc        uintptr
	objcGetClass   funcObjcGetClass
	objcMsgSend0   funcObjcMsgSend0
	objcMsgSend1   funcObjcMsgSend1
	objcMsgSend2   funcObjcMsgSend2
	objcMsgSend3   funcObjcMsgSend3
	selRegisterName funcSelRegisterName
	initialized    bool
}

func newPlayerOS(info *MediaInfo) (Player, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	p := &darwinPlayer{}
	if err := p.init(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlaybackFailed, err)
	}
	if info.IsRoundVideo() {
		return &darwinRoundVideoPlayer{darwinPlayer: *p}, nil
	}
	return &darwinMediaPlayer{darwinPlayer: *p}, nil
}

func (p *darwinPlayer) init() error {
	var err error
	p.avFoundation, err = purego.Dlopen(frameworkAVFoundation, 0)
	if err != nil {
		return fmt.Errorf("open AVFoundation: %w", err)
	}
	p.coreMedia, err = purego.Dlopen(frameworkCoreMedia, 0)
	if err != nil {
		return fmt.Errorf("open CoreMedia: %w", err)
	}
	p.coreFoundation, err = purego.Dlopen(frameworkCoreFoundation, 0)
	if err != nil {
		return fmt.Errorf("open CoreFoundation: %w", err)
	}
	p.libobjc, err = purego.Dlopen(libObjC, 0)
	if err != nil {
		return fmt.Errorf("open libobjc: %w", err)
	}
	// 获取 Objective-C 运行时函数地址。
	addr, err := purego.Dlsym(p.libobjc, "objc_getClass")
	if err != nil {
		return fmt.Errorf("dlsym objc_getClass: %w", err)
	}
	var f funcObjcGetClass
	purego.RegisterFunc(&f, addr)
	p.objcGetClass = f

	addr, err = purego.Dlsym(p.libobjc, "objc_msgSend")
	if err != nil {
		return fmt.Errorf("dlsym objc_msgSend: %w", err)
	}
	var f0 funcObjcMsgSend0
	purego.RegisterFunc(&f0, addr)
	p.objcMsgSend0 = f0
	var f1 funcObjcMsgSend1
	purego.RegisterFunc(&f1, addr)
	p.objcMsgSend1 = f1
	var f2 funcObjcMsgSend2
	purego.RegisterFunc(&f2, addr)
	p.objcMsgSend2 = f2
	var f3 funcObjcMsgSend3
	purego.RegisterFunc(&f3, addr)
	p.objcMsgSend3 = f3

	addr, err = purego.Dlsym(p.libobjc, "sel_registerName")
	if err != nil {
		return fmt.Errorf("dlsym sel_registerName: %w", err)
	}
	var fSel funcSelRegisterName
	purego.RegisterFunc(&fSel, addr)
	p.selRegisterName = fSel

	p.initialized = true
	return nil
}

func (p *darwinPlayer) class(name string) unsafe.Pointer {
	cname := syscallString(name)
	return p.objcGetClass(cname)
}

func (p *darwinPlayer) sel(name string) unsafe.Pointer {
	cname := syscallString(name)
	return p.selRegisterName(cname)
}

func (p *darwinPlayer) msgSend0(receiver, selector unsafe.Pointer) unsafe.Pointer {
	return p.objcMsgSend0(receiver, selector)
}

func (p *darwinPlayer) msgSend1(receiver, selector, arg1 unsafe.Pointer) unsafe.Pointer {
	return p.objcMsgSend1(receiver, selector, arg1)
}

func (p *darwinPlayer) msgSend2(receiver, selector, arg1, arg2 unsafe.Pointer) unsafe.Pointer {
	return p.objcMsgSend2(receiver, selector, arg1, arg2)
}

func (p *darwinPlayer) msgSend3(receiver, selector, arg1, arg2, arg3 unsafe.Pointer) unsafe.Pointer {
	return p.objcMsgSend3(receiver, selector, arg1, arg2, arg3)
}

func (p *darwinPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	// 构建 AVPlayer 播放链（Objective-C 调用）：
	// 1. NSString *path = [NSString stringWithUTF8String: info.Path]
	// 2. NSURL *url = [NSURL fileURLWithPath: path]
	// 3. AVURLAsset *asset = [AVURLAsset URLAssetWithURL: url]
	// 4. AVPlayerItem *item = [AVPlayerItem playerItemWithAsset: asset]
	// 5. AVPlayer *player = [AVPlayer playerWithPlayerItem: item]
	// 6. [player play]
	// 具体的 objc_msgSend 调用链需在 macOS 上根据 AVFoundation API 补充。
	_ = info
	return fmt.Errorf("%w: darwin AVFoundation playback not yet wired", ErrPlaybackFailed)
}

func (p *darwinPlayer) Pause() error {
	if !p.initialized || p.player == nil {
		return ErrPlaybackFailed
	}
	p.msgSend0(p.player, p.sel("pause"))
	return nil
}

func (p *darwinPlayer) Stop() error {
	if !p.initialized || p.player == nil {
		return ErrPlaybackFailed
	}
	p.msgSend0(p.player, p.sel("pause"))
	return nil
}

func (p *darwinPlayer) IsPlaying() bool {
	if !p.initialized || p.player == nil {
		return false
	}
	return false
}

func (p *darwinRoundVideoPlayer) SetPlayRect(x, y, w, h float32) {
	p.playX, p.playY, p.playW, p.playH = x, y, w, h
}

func (p *darwinRoundVideoPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	// 圆形视频在 message block 内的矩形区域播放，需要 AVPlayerLayer 关联到自定义视图。
	_ = p.playX
	_ = p.playY
	_ = p.playW
	_ = p.playH
	_ = info
	return fmt.Errorf("%w: darwin round video playback not yet wired", ErrPlaybackFailed)
}

func newThumbnailerOS() (Thumbnailer, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	t := &darwinThumbnailer{}
	var err error
	t.libobjc, err = purego.Dlopen(libObjC, 0)
	if err != nil {
		return nil, fmt.Errorf("open libobjc: %w", err)
	}
	addr, err := purego.Dlsym(t.libobjc, "objc_getClass")
	if err != nil {
		return nil, fmt.Errorf("dlsym objc_getClass: %w", err)
	}
	var f funcObjcGetClass
	purego.RegisterFunc(&f, addr)
	t.objcGetClass = f

	addr, err = purego.Dlsym(t.libobjc, "objc_msgSend")
	if err != nil {
		return nil, fmt.Errorf("dlsym objc_msgSend: %w", err)
	}
	var f0 funcObjcMsgSend0
	purego.RegisterFunc(&f0, addr)
	t.objcMsgSend0 = f0
	var f1 funcObjcMsgSend1
	purego.RegisterFunc(&f1, addr)
	t.objcMsgSend1 = f1
	var f2 funcObjcMsgSend2
	purego.RegisterFunc(&f2, addr)
	t.objcMsgSend2 = f2
	var f3 funcObjcMsgSend3
	purego.RegisterFunc(&f3, addr)
	t.objcMsgSend3 = f3

	addr, err = purego.Dlsym(t.libobjc, "sel_registerName")
	if err != nil {
		return nil, fmt.Errorf("dlsym sel_registerName: %w", err)
	}
	var fSel funcSelRegisterName
	purego.RegisterFunc(&fSel, addr)
	t.selRegisterName = fSel

	t.initialized = true
	return t, nil
}

func (t *darwinThumbnailer) GenerateThumbnail(info *MediaInfo) (string, error) {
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
	// 没有现成缩略图时，回退到从视频首帧生成（需 AVAssetImageGenerator 实现）。
	_ = info
	return "", fmt.Errorf("%w: no thumbnail data available and video frame extraction not wired", ErrDecodeFailed)
}

func supportedOS() bool {
	return true
}

func defaultThumbDirOS() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Caches", "White Sail", "thumbnails"), nil
}

func syscallString(s string) *int8 {
	buf := make([]int8, len(s)+1)
	copy(buf, []byte(s))
	return &buf[0]
}

var _ = errors.Unwrap
var _ = strings.TrimSuffix
var _ = unsafe.Pointer(nil)
