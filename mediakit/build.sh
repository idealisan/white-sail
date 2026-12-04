#!/usr/bin/env bash
# 构建媒体引擎自包含动态库（macOS / Linux）。
# 产物是单一文件：libmediakit-<os>-<arch>.{dylib,so}，FFMPEG 静态内置。
# 用法：
#   FFMPEG_DIR=/path/to/ffmpeg-static ./build.sh
#   TARGET_OS=linux TARGET_ARCH=arm64 FFMPEG_DIR=... ./build.sh   # 交叉编译
#
# FFMPEG_DIR 目录结构要求：
#   $FFMPEG_DIR/include/libavcodec/avcodec.h 等头文件
#   $FFMPEG_DIR/lib/libavcodec.a libavformat.a libavutil.a libswscale.a libswresample.a
#
# 静态库获取方式（任选其一，详见 README.md）：
#   - BtbN/FFmpeg-Builds 的 ffmpeg-master-latest-*-gpl-shared 同仓库的 dev 静态包
#     https://github.com/BtbN/FFmpeg-Builds/releases （下载 *-static 或 *-dev 包，
#     解开后把 include/ 与 lib/ 合并到同一个 FFMPEG_DIR）
#   - Linux 发行版静态开发包：apt install libavcodec-dev libavformat-dev \
#     libavutil-dev libswscale-dev libswresample-dev（注意 apt 默认同时装 .so，
#     本脚本会优先用 .a 显式链接；要完全自包含建议用 BtbN 静态包）
#   - vcpkg: vcpkg install ffmpeg[x64-linux] 等，再用其 installed/x64-linux 作为 FFMPEG_DIR
#   - macOS 若只有 brew 的 ffmpeg（动态库），不满足「单一自包含」，请用 BtbN macOS
#     静态包或从源码编译静态库（README 有命令）。
set -euo pipefail

cd "$(dirname "$0")"

# 目标平台，默认取本机；交叉编译时显式指定。
TARGET_OS="${TARGET_OS:-$(go env GOOS)}"
TARGET_ARCH="${TARGET_ARCH:-$(go env GOARCH)}"
VERSION="${MEDIAKIT_VERSION:-0.1.0}"
OUT_DIR="${OUT_DIR:-$(pwd)/out}"

case "$TARGET_OS" in
  darwin) EXT=dylib ;;
  linux)  EXT=so ;;
  *) echo "错误：build.sh 只支持 darwin/linux，Windows 请用 build.bat"; exit 1 ;;
esac

# 检查 FFMPEG_DIR。
if [ -z "${FFMPEG_DIR:-}" ]; then
  echo "错误：未设置 FFMPEG_DIR。" >&2
  echo "请把 FFMPEG_DIR 指向包含 include/ 与 lib/*.a 的 FFMPEG 静态开发库目录。" >&2
  echo "获取方式见 README.md（BtbN/FFmpeg-Builds 静态包、vcpkg、apt 等）。" >&2
  exit 1
fi
FFMPEG_DIR="$(cd "$FFMPEG_DIR" 2>/dev/null && pwd)" || {
  echo "错误：FFMPEG_DIR 不存在或不可访问：$FFMPEG_DIR" >&2
  exit 1
}

INC_DIR="$FFMPEG_DIR/include"
LIB_DIR="$FFMPEG_DIR/lib"
if [ ! -f "$INC_DIR/libavcodec/avcodec.h" ]; then
  echo "错误：在 $INC_DIR 下找不到 libavcodec/avcodec.h。" >&2
  echo "请确认 FFMPEG_DIR 指向的是「开发库」（含头文件），而不是只有 ffmpeg 可执行文件。" >&2
  exit 1
fi

# FFMPEG 静态库列表；要求全部存在，否则无法产出单一自包含动态库。
FFMPEG_LIBS=(avformat avcodec swscale swresample avutil)
MISSING=()
for lib in "${FFMPEG_LIBS[@]}"; do
  if [ ! -f "$LIB_DIR/lib${lib}.a" ]; then
    MISSING+=("lib${lib}.a")
  fi
done
if [ ${#MISSING[@]} -gt 0 ]; then
  echo "错误：FFMPEG 静态库缺失：${MISSING[*]}" >&2
  echo "目录：$LIB_DIR" >&2
  echo "请用 BtbN/FFmpeg-Builds 静态包或自行编译静态库；brew/apt 的 .so/.dylib 无法满足单一文件要求。" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"
OUT="$OUT_DIR/libmediakit-${TARGET_OS}-${TARGET_ARCH}.${EXT}"

# 显式写死 .a 路径，避免链接器在同目录下有 .dylib/.so 时优先选动态库。
# 顺序很重要：依赖者在前，被依赖者在后（avformat -> avcodec -> swscale -> swresample -> avutil）。
FFMPEG_STATIC_OBJS=""
for lib in "${FFMPEG_LIBS[@]}"; do
  FFMPEG_STATIC_OBJS="$FFMPEG_STATIC_OBJS $LIB_DIR/lib${lib}.a"
done

EXTRA_LDFLAGS=""
case "$TARGET_OS" in
  darwin)
    # macOS 系统框架与基础库（静态 FFMPEG 通常需要这些）。
    EXTRA_LDFLAGS="-framework AudioToolbox -framework VideoToolbox -framework CoreFoundation -framework CoreMedia -framework CoreVideo -framework CoreServices -liconv -lbz2 -lz -pthread -lm"
    ;;
  linux)
    EXTRA_LDFLAGS="-lbz2 -lz -lm -lpthread -ldl"
    ;;
esac

# 写入版本号头文件，保证 mediakit_version() 与发布版本一致。
printf '// 构建脚本生成的版本号头文件（请勿手工修改）。\n#ifndef MEDIAKIT_VERSION_H\n#define MEDIAKIT_VERSION_H\n#define MEDIAKIT_VERSION "%s"\n#endif\n' "$VERSION" > version.h

echo "构建 $TARGET_OS/$TARGET_ARCH 动态库：$OUT"
echo "FFMPEG_DIR=$FFMPEG_DIR"

# 某些静态 FFMPEG 包（如 brew 自编译的 .a）需要额外的编解码器依赖库，
# 可用 FFMPEG_EXTRA_LDFLAGS 补充；BtbN 静态包通常已全部内置，无需设置。
CGO_ENABLED=1 \
GOOS="$TARGET_OS" \
GOARCH="$TARGET_ARCH" \
CGO_CFLAGS="-I$INC_DIR" \
CGO_LDFLAGS="$FFMPEG_STATIC_OBJS $EXTRA_LDFLAGS ${FFMPEG_EXTRA_LDFLAGS:-}" \
  go build -buildmode=c-shared -ldflags="-w -s" -o "$OUT" .

echo "完成：$OUT"
if command -v otool >/dev/null 2>&1 && [ "$TARGET_OS" = darwin ]; then
  echo "依赖检查（应只剩系统库，无 libav*）："
  otool -L "$OUT" | grep -E 'libav|libsw' && {
    echo "警告：输出仍依赖 FFMPEG 动态库，不是单一自包含文件！" >&2
  } || echo "  OK：未发现 FFMPEG 动态库依赖。"
fi
if command -v ldd >/dev/null 2>&1 && [ "$TARGET_OS" = linux ]; then
  echo "依赖检查（应只剩系统库，无 libav*）："
  ldd "$OUT" | grep -E 'libav|libsw' && {
    echo "警告：输出仍依赖 FFMPEG 动态库，不是单一自包含文件！" >&2
  } || echo "  OK：未发现 FFMPEG 动态库依赖。"
fi
