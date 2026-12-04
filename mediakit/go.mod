// 媒体引擎子项目使用独立 Go module，主项目保持 pure Go 无 cgo。
// 本模块本身没有 Go 第三方依赖，只依赖本机的 FFMPEG C 开发库。
module github.com/idealisan/white-sail/mediakit

go 1.24
