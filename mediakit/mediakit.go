// Package main 构建成 -buildmode=c-shared 动态库，只导出稳定 C ABI。
// Go 侧仅做参数校验与转发；FFMPEG 结构体封装在内部 C 辅助层中，不暴露给外部。
package main

/*
#cgo CFLAGS: -I${SRCDIR}
#include <stdlib.h>
#include "ffmpeg.h"
*/
import "C"

import "unsafe"

// mediakit_decode_audio 解码音频为 s16le PCM。
// 返回 0 成功、非 0 失败码；输出 buffer 用 mediakit_free 释放。
//
//export mediakit_decode_audio
func mediakit_decode_audio(path *C.char, target_rate C.int, out_pcm **C.void, out_len *C.int, out_rate *C.int) C.int {
	if path == nil || out_pcm == nil || out_len == nil || out_rate == nil {
		return C.int(22) // EINVAL
	}
	return C.mk_decode_audio_p(unsafe.Pointer(path), target_rate, unsafe.Pointer(out_pcm), out_len, out_rate)
}

// mediakit_video_thumbnail 取视频帧缩略图并编码为 JPEG。
// 返回 0 成功、非 0 失败码；输出 buffer 用 mediakit_free 释放。
//
//export mediakit_video_thumbnail
func mediakit_video_thumbnail(path *C.char, max_width C.int, out_jpeg **C.void, out_len *C.int) C.int {
	if path == nil || out_jpeg == nil || out_len == nil {
		return C.int(22) // EINVAL
	}
	return C.mk_video_thumbnail_p(unsafe.Pointer(path), max_width, unsafe.Pointer(out_jpeg), out_len)
}

// mediakit_duration 读取音视频时长（秒）。返回 0 成功、非 0 失败码。
//
//export mediakit_duration
func mediakit_duration(path *C.char, out_seconds *C.double) C.int {
	if path == nil || out_seconds == nil {
		return C.int(22) // EINVAL
	}
	return C.mk_duration(path, out_seconds)
}

// mediakit_free 释放由本引擎分配的 buffer；传入 NULL 安全。
//
//export mediakit_free
func mediakit_free(ptr unsafe.Pointer) {
	C.mk_free(ptr)
}

// mediakit_version 返回静态版本字符串，调用方不要释放（也可传给 mediakit_free，无副作用）。
//
//export mediakit_version
func mediakit_version() *C.char {
	return C.mk_version()
}

func main() {}
