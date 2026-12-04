# internal/mediaengine — purego 加载层

主项目保持 pure Go、无 cgo。本包通过 [purego](https://github.com/ebitengine/purego) 以 `dlopen` 方式加载由 `mediakit/` 子项目编译的单一自包含动态库 `libmediakit`，把 C ABI 封装成 Go 接口。契约见 `docs/028-media-engine-design.html` 第 2/3 节。

## 加载策略

`Open()` 按以下优先级查找动态库（取第一个存在的文件）：

1. 环境变量 `WHITE_SAIL_MEDIA_LIB`，值必须是具体的动态库文件路径。
2. 应用数据目录下 `cache/libmediakit.<ext>`（数据目录由 `internal/config.DataDir()` 解析，通常是程序同目录的 `white-sail-data` 或回退到 `~/.white-sail-data`）。
3. 可执行文件同目录下的 `libmediakit.<ext>`。

扩展名按 `runtime.GOOS` 选择：macOS `.dylib`、Linux `.so`、Windows `.dll`。

加载方式为 `purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)`，随后用 `purego.Dlsym` 解析 5 个 C ABI 符号（`mediakit_decode_audio`、`mediakit_video_thumbnail`、`mediakit_duration`、`mediakit_free`、`mediakit_version`）。任何一步失败都返回包装了 `ErrEngineUnavailable` 的错误。所有 C 函数调用都通过 `purego.SyscallN` 完成，不使用 `import "C"`。

## 环境变量

- `WHITE_SAIL_MEDIA_LIB`：覆盖自动查找，直接指定动态库文件。便于开发调试、灰度替换或测试。指向不存在的文件或不可加载的库时，`Open()` 返回 `ErrEngineUnavailable`。

## 优雅降级

动态库不随主项目分发，可能因为未下载、平台不支持或版本不兼容而缺失。约定：

- 库缺失 / 加载失败 / 符号缺失 → `Open()` 返回 `ErrEngineUnavailable`。
- 上层应用应捕获该错误（`errors.Is(err, mediaengine.ErrEngineUnavailable)`），显示占位图、禁用播放按钮、只展示时长/文件名等已有信息，**不要让错误冒泡到 UI 导致崩溃**。
- 所有方法在引擎不可用（零值 `Engine`、已 `Close`）时返回 `ErrEngineUnavailable` 或空值，不会 panic。
- `DecodeAudio` / `VideoThumbnail` 会把引擎分配的缓冲区复制到 Go 内存，并通过 `mediakit_free` 释放原缓冲区；调用方持有返回值，无需再释放。

Windows 平台因 purego 对 `Dlopen`/`SyscallN` 支持不完整，提供独立 stub（`engine_windows.go`），`Open()` 直接返回 `ErrEngineUnavailable`，同样走优雅降级路径。

## 测试

测试位于 `engine_test.go`，全部使用 `t.TempDir()` 下的合成文件，不读取任何真实用户数据：

- 环境变量指定路径的优先级；
- 数据目录 → 可执行文件同目录的回退顺序；
- 库缺失时 `ErrEngineUnavailable` 语义；
- 零值 `Engine` 各方法的安全降级。
