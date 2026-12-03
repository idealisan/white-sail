# White Sail

基于 Go 与 [mygo](https://github.com/idealisan/mygo) 的 Telegram 桌面客户端。

White Sail 的目标是做一个轻量、单二进制、跨平台的 Telegram 桌面客户端。图形界面使用 mygo 的**原生 UI**（由 mygo 自己在 GPU 上绘制，不依赖 WebView / HTML / JavaScript），Telegram 协议使用 [gotd/td](https://github.com/gotd/td) 的纯 Go MTProto 实现。

> 当前处于 MVP 设计阶段，代码骨架尚未落地。完整设计见 [001 - MVP 设计初稿](docs/001-mvp-design.html)。

## 特性

- **纯 Go，无 cgo**：全项目不使用 cgo。任何需要调用外部库或发起系统调用的地方，统一通过 [purego](https://github.com/ebitengine/purego) 以纯 Go 方式完成，不引入 C 工具链依赖。因此可以从任意平台交叉编译，产物是单个二进制，部署简单。
- **原生 GUI**：mygo 的 `ui` 包直接在 GPU 上绘制控件，无需 WebView 与 JS，启动快、内存占用低；借助 flexbox / grid 布局、虚拟列表等能力承载会话列表和消息流。
- **纯 Go 的 Telegram 协议**：gotd/td 实现 MTProto，支持登录认证、实时 Updates 推送、消息收发。
- **本地优先**：使用 `modernc.org/sqlite`（纯 Go SQLite）缓存会话与消息，离线也能浏览历史。
- **凭据自备**：不内置任何 Telegram API 凭据；用户在首次启动时填写自己的 `api_id` / `api_hash`，与其他设置一起保存在本地 SQLite。
- **跨平台**：mygo 原生 UI 支持 Windows / macOS / Linux。

## 技术栈

| 层次 | 选型 |
| --- | --- |
| 语言 | Go 1.27.3+ |
| GUI | [mygo](https://github.com/idealisan/mygo) 原生 UI（`ui` 包） |
| Telegram 协议 | [gotd/td](https://github.com/gotd/td) |
| 本地存储 | `modernc.org/sqlite`（纯 Go） |
| 外部库 / 系统调用 | [purego](https://github.com/ebitengine/purego)（替代 cgo） |
| 日志 / 配置 | 标准库 `log/slog`；配置与设置统一存 SQLite（无配置文件） |

## 设计约束

1. **禁止引入 cgo**：任何依赖 C 库或系统调用的实现都必须走 purego，或者选择已有的纯 Go 替代方案。
2. **保持单二进制、低依赖**：优先标准库与纯 Go 第三方库。
3. **UI 与业务逻辑解耦**：mygo 视图是应用状态的纯函数，不直接访问 Telegram 客户端或数据库。
4. **不引入配置文件**：主题、通知开关、`api_id` / `api_hash` 等所有设置统一存 SQLite 的 `state` 表。
5. **数据目录**：优先使用程序文件同目录的 `./white-sail-data`；若无写权限则回退到用户目录（如 `~/.white-sail-data`）。SQLite 库、会话密钥与缓存均在其中。
6. **低内存优先**：启动时将 GC 百分比设为 25（`debug.SetGCPercent(25)`，等价于 `GOGC=25`），宁愿多占用一些 CPU，也要避免浪费用户机器内存。
7. **验收标准**：MVP 行为以 [001 号文档](docs/001-mvp-design.html) 中的 AC-01 ~ AC-13 为准，改动需在提交信息中标注相关 AC 编号。

## 开发前置

- Go 1.27.3 或以上。
- Telegram 的 `api_id` / `api_hash`（在 my.telegram.org 申请，由用户自备，首次启动时在应用内填写）。
- 不需要 C 编译器。若发现某处必须用 cgo，按上面的约束改用 purego，或在实现前提出讨论。

## MVP 范围

- 首次启动引导填写自备的 `api_id` / `api_hash`；手机号 + 验证码（含 2FA）登录，会话本地持久化。
- 会话列表：排序、搜索、未读 / 群组过滤。
- 消息：历史分页、实时接收、文本发送、发送状态与已读。
- 系统：通知、托盘、浅色 / 深色主题、离线浏览。

明确不做的部分（媒体收发、群管理、机器人、多账号、通话等）见 [001 号文档](docs/001-mvp-design.html#s2)。

## 文档

- [001 - White Sail MVP 设计初稿](docs/001-mvp-design.html)
