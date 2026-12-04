# MediaKit — 媒体引擎子项目

MediaKit 是 White Sail 的媒体解码引擎：**Go + cgo 调用 FFMPEG C API**，编译成**单一自包含动态库**，FFMPEG 静态链接进去，对外只暴露一组极简、稳定的 C ABI。主项目保持 pure Go 无 cgo，通过 purego `dlopen` 调用本动态库。

> 契约文档：[docs/028-media-engine-design.html](../docs/028-media-engine-design.html)（§2 是 C ABI 契约）。

## 1. 架构

```
主项目（pure Go，无 cgo）
  └── internal/mediaengine/   purego 加载 libmediakit，封装简单接口

mediakit/ 子项目（本目录，Go + cgo，独立 module，后续独立建仓）
  ├── mediakit.go             //export 导出稳定 C ABI
  ├── ffmpeg.c / ffmpeg.h     FFMPEG C API 内部实现（结构体不对外）
  ├── export.h                对外 C ABI 头文件（main 项目可复制参考）
  ├── cgo_ffmpeg.go           cgo 编译参数（默认 pkg-config，构建脚本覆盖）
  ├── build.sh / build.bat    多平台构建
  └── .github/workflows/      CI → GitHub Release 发布单一动态库

产物（GitHub Release，不进 Git）：
  libmediakit-darwin-amd64.dylib / libmediakit-darwin-arm64.dylib
  libmediakit-linux-amd64.so     / libmediakit-linux-arm64.so
  libmediakit-windows-amd64.dll  / libmediakit-windows-arm64.dll
```

**自包含的含义**：动态库产物除操作系统自带库（macOS 的 CoreFoundation/VideoToolbox 等框架、Linux 的 libc/libz 等、Windows 系统 DLL）外，不依赖任何 `libav*.dylib/.so/.dll`。FFMPEG 及其编解码器全部静态链接进动态库。构建脚本构建后会检查并打印依赖，发现 `libav*` 动态依赖会给出警告。

## 2. 许可证隔离（重要）

- 本子项目**后续独立建仓**。FFMPEG 可能是 LGPL 或 GPL（取决于构建时启用的编解码器，如 x264 为 GPL）；相关许可证义务（源码提供、动态库许可证、专利/编解码器授权）**全部由本子项目承担**，不污染主项目。
- 主项目（White Sail）保持 pure Go + 无 cgo，**不以任何形式链接 FFMPEG**，仅通过 purego 在运行时加载已发布的动态库。
- 发布动态库时请在 Release 说明中标注所用 FFMPEG 构建的许可证（LGPL/GPL）与来源（见下表）。若主项目是闭源分发，请选择 **LGPL 构建**并遵守动态链接相关条款；若需要 x264/x265 等 GPL 编解码器，则动态库为 GPL，分发时需遵守 GPL 义务。

## 3. 静态 FFMPEG 开发库获取（每个平台）

构建需要 **开发库**（`include/libavcodec/avcodec.h` 等头文件 + `lib/libavcodec.a` 等静态库），不是 `ffmpeg` 可执行文件。

| 平台 | 推荐来源 | 获取命令 / URL |
|------|----------|----------------|
| Windows x64 | vcpkg 静态 triplet（首选） | `vcpkg install ffmpeg:x64-windows-static`，`FFMPEG_DIR=vcpkg/installed/x64-windows-static` |
| Windows arm64 | vcpkg 静态 triplet | `vcpkg install ffmpeg:arm64-windows-static` |
| Linux x64/arm64 | vcpkg 静态 triplet | `vcpkg install ffmpeg:x64-linux` / `ffmpeg:arm64-linux`，`FFMPEG_DIR=vcpkg/installed/<triplet>` |
| Linux（备选） | apt 开发包 | `sudo apt-get install libavcodec-dev libavformat-dev libavutil-dev libswscale-dev libswresample-dev`。注意 apt 同时装 `.so`，本仓库 build.sh 显式链接 `.a`；要完全自包含建议用 vcpkg 或自编译静态库 |
| macOS x64/arm64 | vcpkg（首选） | `vcpkg install ffmpeg:x64-osx` / `ffmpeg:arm64-osx`，`FFMPEG_DIR=vcpkg/installed/<triplet>` |
| macOS（备选） | brew | `brew install ffmpeg@6`。**注意：brew 提供的是动态库**，链接后产物会依赖 `/opt/homebrew/opt/ffmpeg/lib/*.dylib`，不满足「单一自包含」。仅可用于本地开发调试（`go build -buildmode=c-shared` 默认走 pkg-config） |

### BtbN/FFmpeg-Builds 说明

[BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds/releases) 提供 win64/winarm64/linux64/linuxarm64 的静态 **ffmpeg 可执行文件**，但 releases 里**不含开发头文件与 `.a`**（只有 `bin/` 和 `doc/`），因此**不能直接**作为本项目的 `FFMPEG_DIR`。若要用它，需要配合其源码构建脚本自行产出 dev 库；README 下文给出通用自编译方案。

### 从源码编译静态库（当预编译 dev 包不可用时）

任意平台都可以用 FFMPEG 官方源码编译出静态开发库，产物即 `FFMPEG_DIR`：

```bash
# 以 Linux/macOS 为例（依赖：nasm/yasm、pkg-config、C 编译器）
git clone --depth 1 https://git.ffmpeg.org/ffmpeg.git ffmpeg-static
cd ffmpeg-static
./configure --prefix=$PWD/out \
  --disable-shared --enable-static \
  --disable-programs --disable-doc \
  --disable-autodetect \
  --enable-pic \
  --cc=cc
make -j$(nproc 2>/dev/null || sysctl -n hw.ncpu)
make install
# FFMPEG_DIR=$PWD/out （内含 include/ 与 lib/*.a）
```

CI 在 vcpkg triplet 不可用时可按此方式交叉编译，并把 `out/` 作为 `FFMPEG_DIR`。

## 4. 本地构建

### 开发环境（非自包含，快速验证）

本机装了 FFMPEG 开发库且可用 pkg-config 时，直接：

```bash
cd mediakit
go build -buildmode=c-shared -o libmediakit.dylib .    # macOS
# 或 go build -buildmode=c-shared -o libmediakit.so . # Linux
```

此时 cgo 通过 `pkg-config` 找到 FFMPEG，**产物会动态依赖 FFMPEG 的 .so/.dylib**，仅用于本地开发验证，不可发布。

### 发布构建（自包含）

用构建脚本，指向静态开发库目录：

```bash
# macOS / Linux
FFMPEG_DIR=/path/to/ffmpeg-static ./build.sh
# 交叉编译
TARGET_OS=linux TARGET_ARCH=arm64 FFMPEG_DIR=/path/to/linux-arm64-static ./build.sh
# 输出：out/libmediakit-<os>-<arch>.{dylib,so}

# Windows（cmd）
set FFMPEG_DIR=C:\vcpkg\installed\x64-windows-static
set TARGET_ARCH=amd64
build.bat
# 输出：out\libmediakit-windows-amd64.dll
```

`FFMPEG_DIR` 需包含 `include/` 与 `lib/`；脚本会校验头文件和 5 个静态库是否存在，缺失时打印清晰错误并退出。若静态 FFMPEG 还依赖外部编解码库（例如 brew 自编译的 `.a` 需要 x264/openssl 等），可用 `FFMPEG_EXTRA_LDFLAGS="-lx264 -lssl ..."` 补充；vcpkg 静态包通常已全部内置，无需设置。

## 5. 被主项目 purego 调用

主项目 `internal/mediaengine/` 使用 [purego](https://github.com/ebitengine/purego)：

```go
lib, err := purego.Dlopen(libPath, purego.RTLD_NOW|purego.RTLD_LOCAL)
purego.RegisterLibFunc(&decodeAudio, lib, "mediakit_decode_audio")
```

- 动态库定位优先级：`WHITE_SAIL_MEDIA_LIB` 环境变量 → 应用数据目录 `cache/libmediakit.<ext>` → 可执行文件同目录。
- 加载失败时所有方法返回 `ErrEngineUnavailable`，上层优雅降级（占位/不播放）。
- 调用方负责用 `mediakit_free` 释放引擎返回的内存。`mediakit_version()` 返回静态字符串，不要释放。
- `char*` 参数在 purego 侧用 `uintptr(unsafe.Pointer(...))` 传入；`void**` 用 `*unsafe.Pointer`。

## 6. C ABI（契约 §2）

头文件见 [export.h](export.h)；cgo 生成的头文件 `libmediakit.h` 随动态库一起产出，签名与之等价。

```c
// 所有函数返回 0 成功、非 0 失败码。内存由引擎分配，调用方用 mediakit_free 释放。

// 解码音频为 s16le、单声道、指定采样率的 PCM。
// out_len 是采样数（int16 个数），out_rate 是实际采样率。
int  mediakit_decode_audio(char *path, int target_rate,
                           void **out_pcm, int *out_len, int *out_rate);

// 取视频帧缩略图，编码为 JPEG。out_len 是字节数。
int  mediakit_video_thumbnail(char *path, int max_width,
                              void **out_jpeg, int *out_len);

// 读取音视频时长（秒）。
int  mediakit_duration(char *path, double *out_seconds);

// 释放引擎分配的 buffer；传入 NULL 安全。
void mediakit_free(void *ptr);

// 版本字符串（静态只读，不要释放；也可传给 mediakit_free，无副作用）。
char *mediakit_version(void);
```

FFMPEG 结构体**绝不**出现在 ABI 中；FFMPEG 升级只要保持这组函数不变，主项目无需改动。

## 7. CI 与发布

`.github/workflows/mediakit-release.yml`：打 `mediakit-v*` tag 时，在 macOS(x64/arm64)、Linux(x64/arm64)、Windows(x64) 上用 vcpkg 安装静态 FFMPEG，调用 build.sh/build.bat 编译，上传单一动态库到 GitHub Release。Windows arm64 若 vcpkg triplet 可用可按同样方式扩展。

> 注意：本子项目独立建仓后，工作流路径中的 `mediakit/go.mod`、`mediakit/` 需相应调整为仓库根目录。
