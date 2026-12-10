//go:build !windows && !darwin && !linux

package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// stubPlayer 是不支持平台的存根播放器。
type stubPlayer struct{}

func (p *stubPlayer) Play(info *MediaInfo) error {
	return fmt.Errorf("%w: %s", ErrUnsupportedOS, info.Kind)
}
func (p *stubPlayer) Pause() error { return nil }
func (p *stubPlayer) Stop() error  { return nil }
func (p *stubPlayer) IsPlaying() bool {
	return false
}

// stubRoundVideoPlayer 是不支持平台的存根圆形视频播放器。
type stubRoundVideoPlayer struct {
	stubPlayer
	rectX, rectY, rectW, rectH float32
}

func (p *stubRoundVideoPlayer) SetPlayRect(x, y, w, h float32) {
	p.rectX, p.rectY, p.rectW, p.rectH = x, y, w, h
}

// stubThumbnailer 是不支持平台的存根缩略图生成器。
type stubThumbnailer struct{}

func (t *stubThumbnailer) GenerateThumbnail(info *MediaInfo) (string, error) {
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
	return "", fmt.Errorf("%w: no thumbnail data available", ErrDecodeFailed)
}

func newPlayerOS(info *MediaInfo) (Player, error) {
	if info.IsRoundVideo() {
		return &stubRoundVideoPlayer{}, nil
	}
	return &stubPlayer{}, nil
}

func newThumbnailerOS() (Thumbnailer, error) {
	return &stubThumbnailer{}, nil
}

func supportedOS() bool {
	return false
}

func defaultThumbDirOS() (string, error) {
	return "", errors.New("media playback not supported on this OS")
}

var _ = errors.Unwrap
