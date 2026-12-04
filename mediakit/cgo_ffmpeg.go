// 本文件提供 cgo 编译/链接参数。
// 本地开发默认用 pkg-config；生产构建由 build.sh/build.bat 设置 CGO_CFLAGS/CGO_LDFLAGS
// 指向 FFMPEG_DIR 下的静态 .a 与头文件，覆盖这里的 pkg-config 设置，实现自包含动态库。
package main

/*
#cgo pkg-config: libavcodec libavformat libavutil libswscale libswresample
*/
import "C"
