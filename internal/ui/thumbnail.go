package ui

import (
	"os"

	"github.com/egoist/mygo/ui"
)

// thumbnailSource 读取并缓存消息缩略图（docs/026 §6 / docs/035 P2）。
// 与头像不同，缩略图在下载完成后路径才出现，所以解码失败时按 nil 返回、
// 但不写入失败表——文件可能正在原子改写，下一帧再试即可。
func (a *App) thumbnailSource(path string) ui.ImageSource {
	if path == "" {
		return nil
	}
	if src, ok := a.thumbnailSources[path]; ok {
		return src
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	a.thumbnailSources[path] = src
	return src
}
