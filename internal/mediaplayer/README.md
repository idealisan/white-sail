# internal/mediaplayer — 语音消息播放层

职责：把解码后的 PCM 通过 [oto](https://github.com/ebitengine/oto) 播放。对应 `docs/028-media-engine-design.html` 第 7 节「音频播放输出」。

## 链路

```
媒体文件（本地缓存）
  → internal/mediaengine.DecodeAudio(path, 48000)  // s16le PCM，purego 调用 libmediakit
  → mediaplayer.Player.Play(DecodedAudio{PCM, SampleRate})
  → oto.Context.NewPlayer(bytes.Reader) → 系统音频设备
```

约束与设计：

- **纯 Go 无 cgo**：oto v3 在 darwin / linux / windows 目标走各平台原生音频 API（CoreAudio / WASAPI / ALSA / PulseAudio），这些目标不含 cgo 文件；仅 Android / 游戏主机目标含 cgo，本项目不发布这些目标。
- **与 mediaengine 解耦**：本包不 import `internal/mediaengine`。解码器通过 `Decoder` 接口注入（签名与 `mediaengine.Engine.DecodeAudio` 一致），接口匹配即可传入，避免与另一团队的集成顺序耦合。
- **统一采样率**：oto 上下文固定 48kHz 单声道 s16le。`PlayFile` 以 48000 请求解码；`Play` 遇到其它采样率会做线性插值重采样，避免音调变化。
- **单实例**：oto.Context 是进程级单例，重复 `New()` 会报错。上层应只创建一个 `Player` 并复用；同一时间只播一段，新的 `Play` 会先关闭旧的。

## 无音频设备时降级

`New()` 在打开音频设备失败（无设备、无权限、被占用等）时返回错误。上层应优雅降级：

- 仅展示时长 / 波形（来自 `DocumentAttributeAudio.Waveform` 与 `Duration`），不尝试播放；
- 不把错误暴露给用户为「崩溃」，可记一条 `slog` 调试日志后忽略；
- TUI / 无头环境通常无设备，测试环境同理——`player_test.go` 在设备不可用时跳过播放断言。

## 接线示例（app 层）

```go
// 启动时创建一次；失败则降级为「只展示波形」。
voicePlayer, err := mediaplayer.New()
if err != nil {
    slog.Warn("音频输出不可用，语音播放降级", "err", err)
    voicePlayer = nil
}

// 点击语音消息时：
if voicePlayer != nil {
    // engine 是 *mediaengine.Engine，方法签名匹配 Decoder 接口，
    // 无需 mediaengine 包导入本包，也没有编译期依赖。
    if err := voicePlayer.PlayFile(engine, localPath); err != nil {
        slog.Warn("语音播放失败", "err", err) // 仅记元数据，不记消息内容
    }
}

// 退出时：
if voicePlayer != nil {
    _ = voicePlayer.Close()
}
```

也可以分两步：先 `pcm, rate, err := engine.DecodeAudio(path, mediaplayer.DefaultSampleRate)`，
再 `player.Play(mediaplayer.DecodedAudio{PCM: pcm, SampleRate: rate})`。

日志约定（docs/005）：只可记录 `chat_id` / `message_id` / 错误码等非内容元数据，**禁止**记录消息正文、用户名、文件路径中含有的用户标识等。
