// Package media 提供通过 purego 调用操作系统原生媒体 API 的媒体文件支持。
//
// 本包与主项目隔离：独立 Go module，仅依赖 purego 调用 OS 原生媒体库，
// 不引入 cgo，不依赖主项目的 internal 包。主项目可通过 replace 引用。
//
// 支持的媒体类型：
//   - 缩略图（直接使用 Telegram 消息中已有的缩略图字节，不解码视频）
//   - 语音 / 音频文件消息
//   - 视频消息（单独窗口播放）
//   - 圆形视频消息（message block 内点击播放）
//
// 平台差异通过构建标签隔离：windows / darwin / linux，未命中平台时使用
// 存根实现，返回 ErrUnsupportedOS。
package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 错误定义。
var (
	// ErrUnsupportedFormat 表示媒体格式不受支持。
	ErrUnsupportedFormat = errors.New("unsupported media format")
	// ErrUnsupportedOS 表示当前操作系统不支持媒体播放。
	ErrUnsupportedOS = errors.New("media playback not supported on this OS")
	// ErrFileNotFound 表示媒体文件不存在。
	ErrFileNotFound = errors.New("media file not found")
	// ErrDecodeFailed 表示媒体解码失败。
	ErrDecodeFailed = errors.New("media decode failed")
	// ErrPlaybackFailed 表示媒体播放失败。
	ErrPlaybackFailed = errors.New("media playback failed")
)

// MediaKind 是媒体文件的类型，与 view.MessageKind 取值保持一致。
type MediaKind string

const (
	// KindAudio 是语音 / 音频文件。
	KindAudio MediaKind = "audio"
	// KindVideo 是普通视频（应在单独窗口中播放）。
	KindVideo MediaKind = "video"
	// KindVideoNote 是圆形视频（应在 message block 内点击播放）。
	KindVideoNote MediaKind = "video_note"
	// KindPhoto 是图片（用于缩略图）。
	KindPhoto MediaKind = "photo"
	// KindFile 是普通文件（无媒体渲染）。
	KindFile MediaKind = "file"
)

// MediaInfo 是媒体文件的元数据，由解析/缩略图阶段填充。
type MediaInfo struct {
	// Path 是媒体文件在本地的路径。
	Path string
	// Kind 是媒体类型。
	Kind MediaKind
	// MimeType 是文件的 MIME 类型。
	MimeType string
	// SizeBytes 是文件大小（字节）。
	SizeBytes int64
	// DurationSec 是音频/视频时长（秒），未知时为 0。
	DurationSec int
	// Width / Height 是视频/图片的尺寸（像素），未知时为 0。
	Width  int
	Height int
	// ThumbData 是 Telegram 消息中已有的缩略图原始字节（JPEG/PNG）。
	// 为空时表示没有现成缩略图，可回退到从视频首帧生成（由平台实现决定）。
	ThumbData []byte
	// ThumbPath 是已生成的缩略图路径，为空时表示尚未生成。
	ThumbPath string
	// ThumbHint 是缩略图占位文案（如 "📷 320×240"）。
	ThumbHint string
}

// IsPlayable 报告该媒体是否可播放（音频/视频/圆形视频）。
func (m *MediaInfo) IsPlayable() bool {
	switch m.Kind {
	case KindAudio, KindVideo, KindVideoNote:
		return true
	}
	return false
}

// IsRoundVideo 报告是否为圆形视频（应在 message block 内点击播放）。
func (m *MediaInfo) IsRoundVideo() bool {
	return m.Kind == KindVideoNote
}

// IsSeparateWindow 报告是否应在单独窗口播放（普通视频）。
func (m *MediaInfo) IsSeparateWindow() bool {
	return m.Kind == KindVideo
}

// ExtToKind 根据文件扩展名推断媒体类型。
func ExtToKind(ext string) MediaKind {
	e := strings.ToLower(strings.TrimPrefix(ext, "."))
	switch e {
	case "ogg", "mp3", "wav", "m4a", "aac", "opus":
		return KindAudio
	case "mp4", "mov", "mkv", "avi", "webm":
		return KindVideo
	case "jpg", "jpeg", "png", "webp", "tiff", "bmp":
		return KindPhoto
	default:
		return KindFile
	}
}

// EnsureAbsPath 把相对路径转为绝对路径，空路径返回空。
func EnsureAbsPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if filepath.IsAbs(p) {
		return p, nil
	}
	return filepath.Abs(p)
}

// Thumbnailer 是缩略图生成器的接口。
// 生成的缩略图应适合在消息气泡内作为占位预览展示。
// 优先使用 Telegram 消息中已有的缩略图字节（ThumbData），不解码视频。
type Thumbnailer interface {
	// GenerateThumbnail 为媒体文件生成/保存缩略图，返回缩略图文件路径。
	// 若 info.ThumbData 非空，直接写入文件返回；否则按平台实现从视频首帧生成。
	GenerateThumbnail(info *MediaInfo) (thumbPath string, err error)
}

// Player 是媒体播放器的接口。
type Player interface {
	// Play 播放媒体文件。对圆形视频，应在调用方提供的矩形区域内播放；
	// 对普通视频，应打开单独窗口播放。
	Play(info *MediaInfo) error
	// Pause 暂停播放。
	Pause() error
	// Stop 停止播放并释放资源。
	Stop() error
	// IsPlaying 报告当前是否正在播放。
	IsPlaying() bool
}

// RoundVideoPlayer 是圆形视频的专用播放器接口。
// 播放区域由调用方（message block）提供的矩形界定。
type RoundVideoPlayer interface {
	Player
	// SetPlayRect 设置圆形视频在 message block 内的播放矩形（DIP）。
	SetPlayRect(x, y, w, h float32)
}

// NewPlayer 根据媒体类型创建对应的播放器。
// 圆形视频返回 RoundVideoPlayer，普通视频/音频返回 Player。
func NewPlayer(info *MediaInfo) (Player, error) {
	if !info.IsPlayable() {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, info.Kind)
	}
	return newPlayerOS(info)
}

// NewThumbnailer 创建缩略图生成器。
func NewThumbnailer() (Thumbnailer, error) {
	return newThumbnailerOS()
}

// IsSupportedOS 报告当前操作系统是否支持媒体播放。
func IsSupportedOS() bool {
	return supportedOS()
}

// DefaultThumbDir 返回缩略图默认保存目录，由平台实现提供。
func DefaultThumbDir() (string, error) {
	return defaultThumbDirOS()
}

// ThumbFileName 为媒体文件生成缩略图文件名。
func ThumbFileName(mediaPath string) string {
	base := strings.TrimSuffix(filepath.Base(mediaPath), filepath.Ext(mediaPath))
	return base + ".thumb.jpg"
}

// PlayerState 是媒体播放器的播放状态，供 UI 渲染层使用。
type PlayerState struct {
	// Playing 是否正在播放。
	Playing bool
	// CurrentTime 当前播放位置（秒）。
	CurrentTime int
	// Duration 总时长（秒），未知时为 0。
	Duration int
}

// FormatTime 把秒数格式化为 m:ss（超过 1 小时为 h:mm:ss）。
func FormatTime(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// Progress 把当前播放位置换算为 0~1000 的千分比进度。
func (ps *PlayerState) Progress() int {
	if ps.Duration <= 0 {
		return 0
	}
	p := ps.CurrentTime * 1000 / ps.Duration
	if p > 1000 {
		p = 1000
	}
	if p < 0 {
		p = 0
	}
	return p
}

// CheckFile 检查媒体文件是否存在并可读。
func CheckFile(path string) error {
	if path == "" {
		return ErrFileNotFound
	}
	abs, err := EnsureAbsPath(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return ErrFileNotFound
	}
	if info.IsDir() {
		return fmt.Errorf("%w: %s is a directory", ErrFileNotFound, abs)
	}
	return nil
}
