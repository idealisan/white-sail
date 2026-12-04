// 媒体引擎内部实现：用 FFMPEG C API 完成音频解码、视频缩略图与时长读取。
// 注意：本文件里的所有 FFMPEG 类型都只在动态库内部流转，不出现在导出 ABI 中。
#include <stdlib.h>
#include <string.h>
#include <math.h>

#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/avutil.h>
#include <libavutil/channel_layout.h>
#include <libavutil/error.h>
#include <libavutil/imgutils.h>
#include <libavutil/mathematics.h>
#include <libavutil/samplefmt.h>
#include <libswresample/swresample.h>
#include <libswscale/swscale.h>

#include "ffmpeg.h"

// 版本号由构建脚本生成的 version.h 定义；直接 go build 时用这里的默认值。
#include "version.h"
#ifndef MEDIAKIT_VERSION
#define MEDIAKIT_VERSION "0.1.0"
#endif

// 把 FFMPEG 负错误码转换成稳定正数错误码（0 保留给成功）。
static int mk_err(int av_err) {
    return av_err < 0 ? -av_err : av_err;
}

void mk_free(void *ptr) {
    free(ptr);
}

const char *mk_version(void) {
    return MEDIAKIT_VERSION;
}

// cgo 导出层包装：用 void* 承载 void** 指针，再转回真正的类型。
int mk_decode_audio_p(void *path, int target_rate, void *out_pcm, int *out_len, int *out_rate) {
    return mk_decode_audio((const char *)path, target_rate,
                           (void **)out_pcm, out_len, out_rate);
}

int mk_video_thumbnail_p(void *path, int max_width, void *out_jpeg, int *out_len) {
    return mk_video_thumbnail((const char *)path, max_width,
                              (void **)out_jpeg, out_len);
}

// 解码音频为 s16le / 单声道 / target_rate 的 PCM。
// 分两遍：第一遍用 SwrContext 计算转换后的总采样数，第二遍真正填充 buffer。
int mk_decode_audio(const char *path, int target_rate,
                    void **pcm, int *len, int *rate) {
    AVFormatContext *fmt = NULL;
    AVCodecContext *dec = NULL;
    SwrContext *swr = NULL;
    uint8_t *out_buf = NULL;
    int ret = 0;
    int stream_idx = -1;
    const int out_ch_layout_nb = 1;

    if (!pcm || !len || !rate || target_rate <= 0 || target_rate > 192000) {
        return 22; // 无效参数
    }
    *pcm = NULL;
    *len = 0;
    *rate = 0;
    if (!path || !*path) {
        return 22;
    }

    ret = avformat_open_input(&fmt, path, NULL, NULL);
    if (ret < 0) {
        return mk_err(ret);
    }
    ret = avformat_find_stream_info(fmt, NULL);
    if (ret < 0) {
        goto done;
    }

    // 选第一个音频流。
    for (unsigned int i = 0; i < fmt->nb_streams; i++) {
        if (fmt->streams[i]->codecpar->codec_type == AVMEDIA_TYPE_AUDIO) {
            stream_idx = (int)i;
            break;
        }
    }
    if (stream_idx < 0) {
        ret = 100; // 未找到音频流
        goto done;
    }

    const AVCodec *codec = avcodec_find_decoder(
        fmt->streams[stream_idx]->codecpar->codec_id);
    if (!codec) {
        ret = 101; // 不支持的音频解码器
        goto done;
    }
    dec = avcodec_alloc_context3(codec);
    if (!dec) {
        ret = 12; // ENOMEM
        goto done;
    }
    ret = avcodec_parameters_to_context(dec, fmt->streams[stream_idx]->codecpar);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }
    ret = avcodec_open2(dec, codec, NULL);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }

    // 输入声道布局为空时按声道数构造默认布局。
    AVChannelLayout in_ch_layout;
    memset(&in_ch_layout, 0, sizeof(in_ch_layout));
    if (dec->ch_layout.nb_channels > 0) {
        ret = av_channel_layout_copy(&in_ch_layout, &dec->ch_layout);
        if (ret < 0) {
            ret = mk_err(ret);
            goto done;
        }
    } else {
        av_channel_layout_default(&in_ch_layout, dec->ch_layout.nb_channels > 0
                                                     ? dec->ch_layout.nb_channels
                                                     : 1);
    }

    AVChannelLayout out_ch_layout;
    memset(&out_ch_layout, 0, sizeof(out_ch_layout));
    av_channel_layout_default(&out_ch_layout, out_ch_layout_nb);

    ret = swr_alloc_set_opts2(&swr,
                              &out_ch_layout, AV_SAMPLE_FMT_S16, target_rate,
                              &in_ch_layout, dec->sample_fmt, dec->sample_rate,
                              0, NULL);
    av_channel_layout_uninit(&in_ch_layout);
    av_channel_layout_uninit(&out_ch_layout);
    if (ret < 0 || !swr) {
        ret = ret < 0 ? mk_err(ret) : 12;
        goto done;
    }
    ret = swr_init(swr);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }

    AVPacket *pkt = av_packet_alloc();
    AVFrame *frame = av_frame_alloc();
    if (!pkt || !frame) {
        av_packet_free(&pkt);
        av_frame_free(&frame);
        ret = 12;
        goto done;
    }

    int64_t total_samples = 0;
    int draining = 0;
    int eof = 0;

    for (;;) {
        if (!draining) {
            ret = av_read_frame(fmt, pkt);
            if (ret == AVERROR_EOF) {
                draining = 1;
            } else if (ret < 0) {
                ret = mk_err(ret);
                goto frames_done;
            } else if (pkt->stream_index != stream_idx) {
                av_packet_unref(pkt);
                continue;
            }
        }

        if (draining) {
            ret = avcodec_send_packet(dec, NULL);
        } else {
            ret = avcodec_send_packet(dec, pkt);
        }
        if (ret < 0) {
            av_packet_unref(pkt);
            ret = mk_err(ret);
            goto frames_done;
        }
        av_packet_unref(pkt);

        for (;;) {
            ret = avcodec_receive_frame(dec, frame);
            if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) {
                break;
            }
            if (ret < 0) {
                ret = mk_err(ret);
                goto frames_done;
            }
            int64_t converted = swr_get_delay(swr, frame->sample_rate) + frame->nb_samples;
            converted = av_rescale_rnd(converted, target_rate, frame->sample_rate, AV_ROUND_UP);
            int dst_nb = (int)converted;
            if (dst_nb > 0) {
                // 第一遍：仅推演延迟；第二遍：必须有足够空间。
                if (out_buf) {
                    int got = swr_convert(swr, &out_buf, dst_nb,
                                          (const uint8_t **)frame->data, frame->nb_samples);
                    if (got < 0) {
                        ret = mk_err(got);
                        goto frames_done;
                    }
                }
                total_samples += dst_nb;
            }
            av_frame_unref(frame);
        }
        if (draining) {
            eof = 1;
        }
        // swr_convert 消费输入；drain 阶段循环收尾帧直到 EOF。
        if (eof) {
            break;
        }
    }

    // 冲出重采样器里剩余的样本。
    int64_t tail = swr_get_delay(swr, target_rate);
    if (tail > 0) {
        int tail_nb = (int)tail;
        total_samples += tail_nb;
    }

frames_done:
    av_frame_free(&frame);
    av_packet_free(&pkt);
    if (ret != 0 && ret != AVERROR_EOF) {
        goto done;
    }
    ret = 0;

    if (total_samples <= 0 || total_samples > INT32_MAX) {
        ret = 102; // 无有效音频样本或样本数过大
        goto done;
    }

    // 第二遍：重置解码器与重采样器，重新解码并真正填充 buffer。
    avcodec_flush_buffers(dec);
    swr_free(&swr);
    // 重新构造重采样器。
    {
        AVChannelLayout in_ch_layout2;
        memset(&in_ch_layout2, 0, sizeof(in_ch_layout2));
        if (dec->ch_layout.nb_channels > 0) {
            ret = av_channel_layout_copy(&in_ch_layout2, &dec->ch_layout);
        } else {
            av_channel_layout_default(&in_ch_layout2, 1);
        }
        AVChannelLayout out_ch_layout2;
        memset(&out_ch_layout2, 0, sizeof(out_ch_layout2));
        av_channel_layout_default(&out_ch_layout2, out_ch_layout_nb);
        if (ret >= 0) {
            ret = swr_alloc_set_opts2(&swr, &out_ch_layout2, AV_SAMPLE_FMT_S16, target_rate,
                                      &in_ch_layout2, dec->sample_fmt, dec->sample_rate, 0, NULL);
        }
        av_channel_layout_uninit(&in_ch_layout2);
        av_channel_layout_uninit(&out_ch_layout2);
        if (ret < 0 || !swr) {
            ret = ret < 0 ? mk_err(ret) : 12;
            goto done;
        }
        ret = swr_init(swr);
        if (ret < 0) {
            ret = mk_err(ret);
            goto done;
        }
    }

    out_buf = (uint8_t *)calloc((size_t)total_samples, sizeof(int16_t));
    if (!out_buf) {
        ret = 12;
        goto done;
    }

    int64_t written = 0;
    int64_t remaining = total_samples;
    {
        uint8_t *write_ptr = out_buf;
        AVPacket *pkt2 = av_packet_alloc();
        AVFrame *frame2 = av_frame_alloc();
        if (!pkt2 || !frame2) {
            av_packet_free(&pkt2);
            av_frame_free(&frame2);
            ret = 12;
            goto done;
        }

        // 重新读文件（avformat 需 seek 回开头）。
        ret = avformat_seek_file(fmt, -1, INT64_MIN, 0, INT64_MAX, 0);
        if (ret < 0) {
            av_packet_free(&pkt2);
            av_frame_free(&frame2);
            ret = mk_err(ret);
            goto done;
        }

        draining = 0;
        for (;;) {
            if (!draining) {
                ret = av_read_frame(fmt, pkt2);
                if (ret == AVERROR_EOF) {
                    draining = 1;
                } else if (ret < 0) {
                    ret = mk_err(ret);
                    goto fill_done;
                } else if (pkt2->stream_index != stream_idx) {
                    av_packet_unref(pkt2);
                    continue;
                }
            }
            ret = avcodec_send_packet(dec, draining ? NULL : pkt2);
            av_packet_unref(pkt2);
            if (ret < 0) {
                ret = mk_err(ret);
                goto fill_done;
            }
            for (;;) {
                ret = avcodec_receive_frame(dec, frame2);
                if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) {
                    break;
                }
                if (ret < 0) {
                    ret = mk_err(ret);
                    goto fill_done;
                }
                int64_t conv = swr_get_delay(swr, frame2->sample_rate) + frame2->nb_samples;
                conv = av_rescale_rnd(conv, target_rate, frame2->sample_rate, AV_ROUND_UP);
                int dst_nb = (int)conv;
                if (dst_nb > remaining) {
                    dst_nb = (int)remaining;
                }
                if (dst_nb > 0) {
                    int got = swr_convert(swr, &write_ptr, dst_nb,
                                          (const uint8_t **)frame2->data, frame2->nb_samples);
                    if (got < 0) {
                        ret = mk_err(got);
                        goto fill_done;
                    }
                    written += got;
                    remaining -= got;
                    write_ptr += (size_t)got * sizeof(int16_t);
                }
                av_frame_unref(frame2);
            }
            if (draining) {
                break;
            }
        }
        // 尾样本。
        int64_t tail2 = swr_get_delay(swr, target_rate);
        if (tail2 > 0 && remaining > 0) {
            int tail_nb = (int)(tail2 < remaining ? tail2 : remaining);
            int got = swr_convert(swr, &write_ptr, tail_nb, NULL, 0);
            if (got > 0) {
                written += got;
            }
        }
    fill_done:
        av_frame_free(&frame2);
        av_packet_free(&pkt2);
        if (ret != 0 && ret != AVERROR_EOF) {
            goto done;
        }
        ret = 0;
    }

    *pcm = out_buf;
    *len = (int)written;
    *rate = target_rate;
    out_buf = NULL;
    ret = 0;

done:
    free(out_buf);
    if (swr) {
        swr_free(&swr);
    }
    avcodec_free_context(&dec);
    avformat_close_input(&fmt);
    return ret;
}

// 取视频中一帧缩略图，编码为 JPEG。优先取靠近中间的关键帧，其次第一帧。
int mk_video_thumbnail(const char *path, int max_width,
                       void **jpeg, int *len) {
    AVFormatContext *fmt = NULL;
    AVCodecContext *dec = NULL;
    AVFrame *frame = NULL;
    AVFrame *converted = NULL;
    struct SwsContext *sws = NULL;
    AVPacket *pkt = NULL;
    uint8_t *out_buf = NULL;
    int ret = 0;
    int stream_idx = -1;

    if (!jpeg || !len || max_width <= 0 || max_width > 8192) {
        return 22;
    }
    *jpeg = NULL;
    *len = 0;
    if (!path || !*path) {
        return 22;
    }

    ret = avformat_open_input(&fmt, path, NULL, NULL);
    if (ret < 0) {
        return mk_err(ret);
    }
    ret = avformat_find_stream_info(fmt, NULL);
    if (ret < 0) {
        goto done;
    }
    for (unsigned int i = 0; i < fmt->nb_streams; i++) {
        if (fmt->streams[i]->codecpar->codec_type == AVMEDIA_TYPE_VIDEO) {
            stream_idx = (int)i;
            break;
        }
    }
    if (stream_idx < 0) {
        ret = 100; // 未找到视频流
        goto done;
    }

    const AVCodec *codec = avcodec_find_decoder(
        fmt->streams[stream_idx]->codecpar->codec_id);
    if (!codec) {
        ret = 101;
        goto done;
    }
    dec = avcodec_alloc_context3(codec);
    if (!dec) {
        ret = 12;
        goto done;
    }
    ret = avcodec_parameters_to_context(dec, fmt->streams[stream_idx]->codecpar);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }
    ret = avcodec_open2(dec, codec, NULL);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }

    frame = av_frame_alloc();
    converted = av_frame_alloc();
    pkt = av_packet_alloc();
    if (!frame || !converted || !pkt) {
        ret = 12;
        goto done;
    }

    // 跳到靠近视频中部，尝试抓一帧；失败或拿不到帧再退回转储首帧。
    int64_t seek_ts = (int64_t)(fmt->duration / 2);
    if (seek_ts > 0) {
        av_seek_frame(fmt, stream_idx, seek_ts, AVSEEK_FLAG_BACKWARD);
    }

    int got_frame = 0;
    for (;;) {
        ret = av_read_frame(fmt, pkt);
        if (ret < 0) {
            break;
        }
        if (pkt->stream_index != stream_idx) {
            av_packet_unref(pkt);
            continue;
        }
        ret = avcodec_send_packet(dec, pkt);
        av_packet_unref(pkt);
        if (ret < 0) {
            break;
        }
        ret = avcodec_receive_frame(dec, frame);
        if (ret == 0) {
            got_frame = 1;
            break;
        }
        if (ret == AVERROR(EAGAIN)) {
            continue;
        }
        break;
    }
    if (!got_frame) {
        // 回退：从头读一帧。
        avcodec_flush_buffers(dec);
        avformat_seek_file(fmt, stream_idx, INT64_MIN, 0, INT64_MAX, 0);
        for (;;) {
            ret = av_read_frame(fmt, pkt);
            if (ret < 0) {
                break;
            }
            if (pkt->stream_index != stream_idx) {
                av_packet_unref(pkt);
                continue;
            }
            ret = avcodec_send_packet(dec, pkt);
            av_packet_unref(pkt);
            if (ret < 0) {
                break;
            }
            ret = avcodec_receive_frame(dec, frame);
            if (ret == 0) {
                got_frame = 1;
                break;
            }
            if (ret == AVERROR(EAGAIN)) {
                continue;
            }
            break;
        }
    }
    if (!got_frame) {
        ret = 102; // 解码不到任何帧
        goto done;
    }

    // 等比缩放，宽度不超过 max_width；高度取偶数以兼容 yuv420p。
    int src_w = frame->width;
    int src_h = frame->height;
    if (src_w <= 0 || src_h <= 0) {
        ret = 102;
        goto done;
    }
    int out_w = src_w;
    int out_h = src_h;
    if (out_w > max_width) {
        out_w = max_width;
        out_h = av_rescale(out_h, out_w, src_w);
    }
    if (out_w < 2) out_w = 2;
    if (out_h < 2) out_h = 2;
    out_h &= ~1;

    converted->format = AV_PIX_FMT_YUVJ420P; // MJPEG 使用 full-range yuv420p
    converted->width = out_w;
    converted->height = out_h;
    ret = av_frame_get_buffer(converted, 32);
    if (ret < 0) {
        ret = mk_err(ret);
        goto done;
    }
    sws = sws_getContext(src_w, src_h, (enum AVPixelFormat)frame->format,
                         out_w, out_h, AV_PIX_FMT_YUVJ420P,
                         SWS_BICUBIC, NULL, NULL, NULL);
    if (!sws) {
        ret = 103; // 无法创建缩放上下文
        goto done;
    }
    sws_scale(sws, (const uint8_t *const *)frame->data, frame->linesize,
              0, src_h, converted->data, converted->linesize);

    // 用 MJPEG 编码器把缩放后的帧编码成 JPEG。
    const AVCodec *mjpeg = avcodec_find_encoder(AV_CODEC_ID_MJPEG);
    if (!mjpeg) {
        ret = 101;
        goto done;
    }
    AVCodecContext *enc = avcodec_alloc_context3(mjpeg);
    if (!enc) {
        ret = 12;
        goto done;
    }
    enc->width = out_w;
    enc->height = out_h;
    enc->pix_fmt = AV_PIX_FMT_YUVJ420P;
    enc->time_base = (AVRational){1, 25};
    // 用 global_quality 控制 JPEG 质量（qscale2 范围 2~31，数值越小质量越高）。
    enc->global_quality = 3 * FF_QP2LAMBDA;
    ret = avcodec_open2(enc, mjpeg, NULL);
    if (ret < 0) {
        avcodec_free_context(&enc);
        ret = mk_err(ret);
        goto done;
    }

    AVPacket *out_pkt = av_packet_alloc();
    if (!out_pkt) {
        avcodec_free_context(&enc);
        ret = 12;
        goto done;
    }
    ret = avcodec_send_frame(enc, converted);
    if (ret >= 0) {
        ret = avcodec_receive_packet(enc, out_pkt);
    }
    if (ret < 0) {
        av_packet_free(&out_pkt);
        avcodec_free_context(&enc);
        ret = mk_err(ret);
        goto done;
    }
    out_buf = (uint8_t *)malloc((size_t)out_pkt->size);
    if (!out_buf) {
        av_packet_unref(out_pkt);
        av_packet_free(&out_pkt);
        avcodec_free_context(&enc);
        ret = 12;
        goto done;
    }
    memcpy(out_buf, out_pkt->data, (size_t)out_pkt->size);
    *len = out_pkt->size;
    *jpeg = out_buf;
    out_buf = NULL;

    av_packet_unref(out_pkt);
    av_packet_free(&out_pkt);
    avcodec_free_context(&enc);
    ret = 0;

done:
    free(out_buf);
    if (sws) sws_freeContext(sws);
    av_frame_free(&converted);
    av_frame_free(&frame);
    av_packet_free(&pkt);
    avcodec_free_context(&dec);
    avformat_close_input(&fmt);
    return ret;
}

// 读取容器时长（秒）。容器没有时长时退化为按流估算。
int mk_duration(const char *path, double *seconds) {
    AVFormatContext *fmt = NULL;
    int ret = 0;

    if (!seconds || !path || !*path) {
        return 22;
    }
    *seconds = 0;
    ret = avformat_open_input(&fmt, path, NULL, NULL);
    if (ret < 0) {
        return mk_err(ret);
    }
    ret = avformat_find_stream_info(fmt, NULL);
    if (ret >= 0) {
        if (fmt->duration != AV_NOPTS_VALUE && fmt->duration > 0) {
            *seconds = (double)fmt->duration / (double)AV_TIME_BASE;
        } else {
            // 容器无时长：用各流的 duration 估算最大值。
            double best = 0;
            for (unsigned int i = 0; i < fmt->nb_streams; i++) {
                AVStream *st = fmt->streams[i];
                if (st->duration != AV_NOPTS_VALUE && st->time_base.den > 0) {
                    double d = (double)st->duration * (double)st->time_base.num /
                               (double)st->time_base.den;
                    if (d > best) best = d;
                }
            }
            *seconds = best;
        }
        ret = 0;
    } else {
        ret = mk_err(ret);
    }
    avformat_close_input(&fmt);
    return ret;
}
