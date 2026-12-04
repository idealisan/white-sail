// 媒体引擎内部使用的 FFMPEG C 辅助函数声明。
// 这些类型只在本动态库内部使用；导出的 C ABI 见 export.h，绝不暴露 FFMPEG 结构体。
#ifndef MEDIAKIT_FFMPEG_H
#define MEDIAKIT_FFMPEG_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// 解码音频文件为 s16le、单声道、指定采样率的 PCM。
// 返回 0 成功；非 0 为错误码。pcm/len/rate 为输出参数。
int mk_decode_audio(const char *path, int target_rate,
                    void **pcm, int *len, int *rate);

// 从视频文件提取一帧缩略图并编码为 JPEG。
// 返回 0 成功；非 0 为错误码。jpeg/len 为输出参数。
int mk_video_thumbnail(const char *path, int max_width,
                       void **jpeg, int *len);

// 读取音频/视频时长（秒）。
// 返回 0 成功；非 0 为错误码。
int mk_duration(const char *path, double *seconds);

// 释放由上述函数分配的 buffer。
void mk_free(void *ptr);

// 返回静态版本字符串（不要释放）。
const char *mk_version(void);

// 以下两个包装函数供 cgo 导出层调用：cgo 无法直接把 **void 传给 C 函数，
// 这里用 void* 承载 void** 指针，内部再转回。
int mk_decode_audio_p(void *path, int target_rate, void *out_pcm, int *out_len, int *out_rate);
int mk_video_thumbnail_p(void *path, int max_width, void *out_jpeg, int *out_len);

#ifdef __cplusplus
}
#endif

#endif // MEDIAKIT_FFMPEG_H
