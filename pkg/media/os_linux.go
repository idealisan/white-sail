//go:build linux

package media

/*
Linux 媒体支持通过 purego 调用 GStreamer 库实现。

主要依赖的系统库：
- libgstreamer-1.0.so：GStreamer 核心（pipeline、element、bus）
- libgstbase-1.0.so：GStreamer 基础类
- libgstapp-1.0.so：appsink/appsrc（用于缩略图提取）
- libglib-2.0.so：GLib 基础类型与主循环
- libgobject-2.0.so：GObject 类型系统

GStreamer 使用 pipeline 构建媒体处理流程：
filesrc ! decodebin ! videoconvert ! appsink（缩略图）
filesrc ! decodebin ! autovideosink autoaudiosink（播放）

本文件提供库加载、函数绑定与基础类型声明。
*/

import (
	"fmt"
	"strings"

	"github.com/ebitengine/purego"
)

// Linux 系统库名。
const (
	libGStreamer   = "libgstreamer-1.0.so.0"
	libGSTBase     = "libgstbase-1.0.so.0"
	libGSTApp      = "libgstapp-1.0.so.0"
	libGlib        = "libglib-2.0.so.0"
	libGObject     = "libgobject-2.0.so.0"
)

// linuxPlayer 是 Linux 上的 GStreamer 播放器。
type linuxPlayer struct {
	gstreamer *purego.Library
	gstBase   *purego.Library
	glib      *purego.Library
	gobject   *purego.Library
	initialized bool
	pipeline   uintptr
}

// linuxRoundVideoPlayer 是 Linux 上的圆形视频播放器。
type linuxRoundVideoPlayer struct {
	linuxPlayer
	playX, playY, playW, playH float32
}

// linuxThumbnailer 是 Linux 上的缩略图生成器。
type linuxThumbnailer struct {
	gstreamer *purego.Library
	gstApp    *purego.Library
	glib      *purego.Library
	gobject   *purego.Library
}

func newPlayerOS(info *MediaInfo) (Player, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	p := &linuxPlayer{}
	if err := p.init(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlaybackFailed, err)
	}
	if info.IsRoundVideo() {
		return &linuxRoundVideoPlayer{linuxPlayer: *p}, nil
	}
	return p, nil
}

func (p *linuxPlayer) init() error {
	var err error
	p.gstreamer, err = purego.Open(libGStreamer)
	if err != nil {
		return fmt.Errorf("open libgstreamer: %w", err)
	}
	p.gstBase, err = purego.Open(libGSTBase)
	if err != nil {
		return fmt.Errorf("open libgstbase: %w", err)
	}
	p.glib, err = purego.Open(libGlib)
	if err != nil {
		return fmt.Errorf("open libglib: %w", err)
	}
	p.gobject, err = purego.Open(libGObject)
	if err != nil {
		return fmt.Errorf("open libgobject: %w", err)
	}
	p.initialized = true
	return nil
}

func (p *linuxPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	// 构建 GStreamer pipeline 播放文件。
	// 普通视频使用 autovideosink + autoaudiosink（单独窗口）。
	_ = info
	return fmt.Errorf("%w: linux GStreamer playback not yet wired", ErrPlaybackFailed)
}

func (p *linuxPlayer) Pause() error { return nil }
func (p *linuxPlayer) Stop() error  { return nil }
func (p *linuxPlayer) IsPlaying() bool {
	return false
}

func (p *linuxRoundVideoPlayer) SetPlayRect(x, y, w, h float32) {
	p.playX, p.playY, p.playW, p.playH = x, y, w, h
}

func (p *linuxRoundVideoPlayer) Play(info *MediaInfo) error {
	if !p.initialized {
		return ErrPlaybackFailed
	}
	// 圆形视频在 message block 内的矩形区域播放，使用 gtkovideosink 或
	// 自定义 widgetsink 渲染到指定区域。
	_ = info
	return fmt.Errorf("%w: linux round video playback not yet wired", ErrPlaybackFailed)
}

func newThumbnailerOS() (Thumbnailer, error) {
	if !supportedOS() {
		return nil, ErrUnsupportedOS
	}
	t := &linuxThumbnailer{}
	var err error
	t.gstreamer, err = purego.Open(libGStreamer)
	if err != nil {
		return nil, fmt.Errorf("open libgstreamer: %w", err)
	}
	t.gstApp, err = purego.Open(libGSTApp)
	if err != nil {
		return nil, fmt.Errorf("open libgstapp: %w", err)
	}
	t.glib, err = purego.Open(libGlib)
	if err != nil {
		return nil, fmt.Errorf("open libglib: %w", err)
	}
	t.gobject, err = purego.Open(libGObject)
	if err != nil {
		return nil, fmt.Errorf("open libgobject: %w", err)
	}
	return t, nil
}

func (t *linuxThumbnailer) GenerateThumbnail(info *MediaInfo) (string, error) {
	// 使用 GStreamer pipeline filesrc ! decodebin ! videoconvert ! jpegenc ! filesink
	// 生成缩略图。
	_ = info
	return "", fmt.Errorf("%w: linux thumbnail generation not yet wired", ErrDecodeFailed)
}

func supportedOS() bool {
	return true
}

var _ = strings.TrimSuffix // 保留 strings 导入
