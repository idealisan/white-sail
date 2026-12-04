package ui

import (
	"os"

	"github.com/egoist/mygo/ui"
)

// avatarSource 读取并缓存本地头像图片；同一文件只解码一次，失败后不再重试，
// 避免每帧重复读盘。返回 nil 时调用方回退首字母占位。
func (a *App) avatarSource(path string) ui.ImageSource {
	if path == "" || a.avatarFailed[path] {
		return nil
	}
	if src, ok := a.avatarSources[path]; ok {
		return src
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.avatarFailed[path] = true
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		a.avatarFailed[path] = true
		return nil
	}
	a.avatarSources[path] = src
	return src
}
