// 媒体引擎对外稳定 C ABI（契约文档 docs/028 §2）。
// 只传 char*/void**/int*/double* 等标量或指针，绝不暴露 FFMPEG 结构体。
// 所有函数返回 0 成功、非 0 失败；内存由引擎分配，调用方用 mediakit_free 释放。
// 注意：此头文件与 cgo -buildmode=c-shared 自动生成的头文件签名保持一致
// （char* 非 const，便于 purego 侧直接绑定）。
#ifndef MEDIAKIT_EXPORT_H
#define MEDIAKIT_EXPORT_H

#ifdef __cplusplus
extern "C" {
#endif

#if defined(_WIN32)
#  if defined(MEDIAKIT_BUILDING_DLL)
#    define MEDIAKIT_API __declspec(dllexport)
#  else
#    define MEDIAKIT_API __declspec(dllimport)
#  endif
#else
#  define MEDIAKIT_API __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
#define MEDIAKIT_EXTERN extern "C" MEDIAKIT_API
#else
#define MEDIAKIT_EXTERN extern MEDIAKIT_API
#endif

// 解码音频文件为 PCM（s16le，单声道，指定采样率）。
// out_pcm: 引擎分配 buffer；out_len: 采样数（int16 个数）；out_rate: 实际采样率。
MEDIAKIT_EXTERN int mediakit_decode_audio(char *path, int target_rate,
                                          void **out_pcm, int *out_len, int *out_rate);

// 从视频文件提取一帧缩略图，编码为 JPEG。
// out_jpeg: 引擎分配 buffer；out_len: 字节数。
MEDIAKIT_EXTERN int mediakit_video_thumbnail(char *path, int max_width,
                                              void **out_jpeg, int *out_len);

// 读取音频/视频时长（秒）。
MEDIAKIT_EXTERN int mediakit_duration(char *path, double *out_seconds);

// 释放引擎分配的 buffer（包括 mediakit_version 返回的字符串）；传入 NULL 安全。
MEDIAKIT_EXTERN void mediakit_free(void *ptr);

// 版本字符串，返回的是静态只读字符串，请勿释放（也可传给 mediakit_free，无副作用）。
MEDIAKIT_EXTERN char *mediakit_version(void);

#ifdef __cplusplus
}
#endif

#endif // MEDIAKIT_EXPORT_H
