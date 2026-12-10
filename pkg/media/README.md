# pkg/media — 操作系统原生媒体支持（purego）

本模块与主项目 `github.com/idealisan/white-sail` 隔离，是一个独立的 Go module，
通过 [purego](https://github.com/ebitengine/purego) 调用操作系统内置的媒体相关库和 API，
实现媒体文件的缩略图生成与播放。不引入 cgo，不依赖主项目的 `internal` 包。

## 设计目标

- **隔离**：独立 module，可独立交叉编译、单独版本管理。
- **纯 Go / purego**：所有系统调用通过 purego 完成，无 `import "C"`，无 cgo。
- **平台隔离**：通过构建标签（`windows` / `darwin` / `linux`）分离平台实现，
  未命中平台时使用存根（stub），返回 `ErrUnsupportedOS`。
- **不在本机测试**：代码仅作为框架准备，平台特定的 purego 绑定与 COM/Obj-C/GStreamer
  调用细节由集成方在目标平台上补全。

## 支持的媒体类型

| 类型 | 常量 | 播放方式 | 说明 |
|------|------|----------|------|
| 语音 / 音频 | `KindAudio` | `Player.Play()` | 音频文件消息 |
| 普通视频 | `KindVideo` | `Player.Play()`（单独窗口） | 在独立窗口中播放 |
| 圆形视频 | `KindVideoNote` | `RoundVideoPlayer.Play()` + `SetPlayRect()` | 在 message block 内点击播放 |
| 图片 | `KindPhoto` | `Thumbnailer.GenerateThumbnail()` | 生成缩略图占位 |
| 普通文件 | `KindFile` | 无 | 不做媒体渲染 |

## 核心接口

### MediaInfo

媒体文件元数据，包含路径、类型、MIME、大小、时长、尺寸、缩略图路径等。

```go
type MediaInfo struct {
    Path        string
    Kind        MediaKind
    MimeType    string
    SizeBytes   int64
    DurationSec int
    Width       int
    Height      int
    ThumbPath   string
    ThumbHint   string
}
```

辅助方法：
- `IsPlayable()` — 是否可播放（音频/视频/圆形视频）
- `IsRoundVideo()` — 是否为圆形视频（message block 内播放）
- `IsSeparateWindow()` — 是否应在单独窗口播放（普通视频）
- `ExtToKind(ext)` — 根据扩展名推断类型

### Thumbnailer

```go
type Thumbnailer interface {
    GenerateThumbnail(info *MediaInfo) (thumbPath string, err error)
}
```

为媒体文件生成适合在消息气泡内展示的缩略图（缺省 240×240 DIP）。

### Player

```go
type Player interface {
    Play(info *MediaInfo) error
    Pause() error
    Stop() error
    IsPlaying() bool
}
```

### RoundVideoPlayer

```go
type RoundVideoPlayer interface {
    Player
    SetPlayRect(x, y, w, h float32)
}
```

圆形视频播放器，播放矩形由调用方（message block）提供。

## 工厂函数

```go
func NewPlayer(info *MediaInfo) (Player, error)
func NewThumbnailer() (Thumbnailer, error)
func IsSupportedOS() bool
```

`NewPlayer` 根据 `MediaInfo.Kind` 返回对应的播放器：圆形视频返回 `RoundVideoPlayer`，
普通视频/音频返回 `Player`。

## 平台实现

| 平台 | 文件 | 系统库 / 框架 |
|------|------|---------------|
| Windows | `os_windows.go` | Media Foundation (`mfplat.dll`, `mf.dll`, `mfreadwrite.dll`, `mfplay.dll`, `ole32.dll`) |
| macOS | `os_darwin.go` | AVFoundation + CoreMedia + CoreFoundation + libobjc |
| Linux | `os_linux.go` | GStreamer (`libgstreamer`, `libgstapp`, `libglib`, `libgobject`) |
| 其他 | `os_stub.go` | 存根，返回 `ErrUnsupportedOS` |

## 错误

- `ErrUnsupportedFormat` — 媒体格式不受支持
- `ErrUnsupportedOS` — 当前操作系统不支持媒体播放
- `ErrFileNotFound` — 媒体文件不存在
- `ErrDecodeFailed` — 媒体解码失败
- `ErrPlaybackFailed` — 媒体播放失败

## 主项目集成示例

主项目可通过 `replace` 引用本模块：

```go
// white-sail/go.mod
replace github.com/idealisan/white-sail/pkg/media => ./pkg/media
```

在 UI 渲染层（`internal/ui/components`）中：

```go
import "github.com/idealisan/white-sail/pkg/media"

// 构造媒体信息
info := &media.MediaInfo{
    Path:      msg.Media.ThumbPath 或文件路径,
    Kind:      media.ExtToKind(filepath.Ext(path)),
    DurationSec: int(msg.Media.DurationSec),
    Width:     int(msg.Media.Width),
    Height:    int(msg.Media.Height),
}

// 生成缩略图
thumb, err := media.NewThumbnailer()
if err == nil {
    if path, err := thumb.GenerateThumbnail(info); err == nil {
        info.ThumbPath = path
    }
}

// 播放：圆形视频在 message block 内
if info.IsRoundVideo() {
    player, _ := media.NewPlayer(info)
    if rvp, ok := player.(media.RoundVideoPlayer); ok {
        rvp.SetPlayRect(x, y, w, h)
        rvp.Play(info)
    }
}

// 播放：普通视频在单独窗口
if info.IsSeparateWindow() {
    player, _ := media.NewPlayer(info)
    player.Play(info)
}
```

## 注意事项

1. 本模块仅提供框架与平台声明，具体的 purego 绑定（COM vtable 调用、
   Objective-C `objc_msgSend`、GStreamer GObject 调用）需在目标平台上
   补充完整后才能真正播放。
2. 不要在开发机上直接运行测试；集成后在目标平台（Windows/macOS/Linux）
   上分别验证缩略图生成与播放。
3. 圆形视频的 `SetPlayRect` 矩形单位为 DIP，需与 message block 的布局
   尺寸保持一致。
