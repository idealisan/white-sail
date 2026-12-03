# White Sail

基于 Go 的 Telegram 桌面客户端，提供 mygo 原生 GUI 与 Bubble Tea 终端（TUI）两个入口。

White Sail 的目标是做一个轻量、单二进制、跨平台的 Telegram 客户端。GUI 使用 mygo 的**原生 UI**（由 mygo 自己在 GPU 上绘制，不依赖 WebView / HTML / JavaScript），Telegram 协议使用 [gotd/td](https://github.com/gotd/td) 的纯 Go MTProto 实现。GUI 与 TUI 共用同一份领域模型、仓储、协议封装与应用层，只替换视图渲染。

> 当前实现中：GUI 与 TUI 两个入口均可运行，AC-01 ~ AC-22 大部分已落地；系统通知与托盘等尚未实现，详见「当前状态与已知缺口」。

## 特性

- **纯 Go，无 cgo**：项目自身不使用 cgo，也不包含 `import "C"`；purego 仅作为依赖的间接引入，产物可交叉编译、单二进制部署。
- **双入口**：`whitesail` 是 mygo 原生 GUI（三栏布局、虚拟列表）；`whitesail-tui` 是 Bubble Tea 终端界面，适合无桌面环境及快速测试。
- **纯 Go 的 Telegram 协议**：gotd/td 实现 MTProto，支持登录认证、实时 Updates 推送、消息收发。
- **本地优先**：使用 `modernc.org/sqlite`（纯 Go SQLite）缓存会话与消息，离线也能浏览历史。
- **凭据自备**：不内置任何 Telegram API 凭据；用户在首次启动时填写自己的 `api_id` / `api_hash`，与其他设置一起保存在本地 SQLite。
- **网络代理**：支持 SOCKS5（含认证）、HTTP CONNECT 与环境变量代理（AC-19 ~ AC-22）；应用内设置优先于环境变量，代理切换后需重启生效。
- **低内存优先**：启动时将 GC 百分比设为 25（`debug.SetGCPercent(25)`，等价于 `GOGC=25`）。

## 技术栈

| 层次 | 选型 |
| --- | --- |
| 语言 | Go 1.27.4+ |
| GUI | [mygo](https://github.com/idealisan/mygo) 原生 UI（`ui` 包，代码 import `github.com/egoist/mygo`，由 `go.mod` 的 `replace` 指向本项目使用的版本） |
| TUI | Bubble Tea / bubbles / lipgloss |
| Telegram 协议 | [gotd/td](https://github.com/gotd/td) |
| 本地存储 | `modernc.org/sqlite`（纯 Go） |
| 网络代理 | `golang.org/x/net`（SOCKS5 / HTTP CONNECT / 环境变量） |
| 外部库 / 系统调用 | purego（间接依赖；禁止引入 cgo） |
| 日志 / 配置 | 标准库 `log/slog`；配置与设置统一存 SQLite（无配置文件） |

## 设计约束

1. **禁止引入 cgo**：任何依赖 C 库或系统调用的实现都必须走 purego，或选择已有的纯 Go 替代方案。
2. **保持单二进制、低依赖**：优先标准库与纯 Go 第三方库。
3. **UI 与业务逻辑解耦**：app 层不依赖 mygo / Bubble Tea，只依赖中立的 `internal/view` 契约；视图状态是应用状态的快照。
4. **不引入配置文件**：主题、通知开关、`api_id` / `api_hash`、代理设置等一律存 SQLite 的 `state` 表。
5. **数据目录**：优先使用程序文件同目录的 `./white-sail-data`；若无写权限则回退到 `~/.white-sail-data`。SQLite 库、会话密钥、日志与缓存均在其中。
6. **低内存优先**：启动时固定 `GOGC=25`，不依赖用户设置的环境变量。
7. **验收标准**：行为以 `docs/001`（AC-01 ~ AC-13）、`docs/006`（AC-14 ~ AC-18）、`docs/007`（AC-19 ~ AC-22）为准；改动需在提交信息中标注相关 AC 编号。

## 当前状态与已知缺口

已实现：

- 自备凭据引导、手机号 / 验证码 / 2FA 登录（AC-01、AC-11）
- 会话列表拉取、排序、搜索与过滤（AC-02、AC-03）
- 离线缓存与历史本地分页（AC-04、AC-10）
- 文本发送与乐观更新（sending / sent / failed）、实时接收新消息（AC-05、AC-06）
- 浅色 / 深色主题、退出登录、通知开关设置（AC-09）
- 数据目录回退与 GOGC 参数（AC-12、AC-13）
- GUI / TUI 共用 app 层与 view 契约，无界面环境下可跑 app 层测试（AC-14 ~ AC-18）
- SOCKS5 / HTTP / 环境变量代理，密码不写日志与 State（AC-19 ~ AC-22）

尚未实现或仅部分实现：

- 系统通知（AC-07）与托盘显示 / 隐藏、退出（AC-08）尚未实现，设置页目前只有通知开关。
- 启动后尚未自动恢复登录会话；重启后需重新登录。
- 消息的「已读」状态、未读数递增尚未处理；历史分页目前只在本地缓存内翻页。
- 代理切换需要重启应用生效。
- `docs/001` 仍为草案、006 / 007 仍标记「待评审」，文档状态滞后于代码。

## 快速开始

前置条件：Go 1.27.4 或以上；自备 Telegram `api_id` / `api_hash`（在 my.telegram.org 申请）。不需要 C 编译器。

```bash
go mod download

# 终端版：无需显示环境，适合快速验证
go run ./cmd/whitesail-tui

# GUI 版：需要显示环境与 GPU 支持
go run ./cmd/whitesail
```

首次启动按提示填写 `api_id` / `api_hash`，再完成手机号登录。数据目录规则见「设计约束」第 5 条；日志级别可通过环境变量 `WHITE_SAIL_LOG_LEVEL` 调整（默认 `info`），日志文件位于数据目录下的 `white-sail.log`。

## 网络代理配置

代理以界面配置为主，环境变量只是兜底：

- **GUI**：进入「设置」→「网络代理」，选择「不使用 / SOCKS5 / HTTP」，填写地址（`host:port`）、可选的用户名与密码，点击「保存代理设置」。
- **TUI**：进入「设置」，用 Tab / ↑↓ 选中代理项，←→ 切换类型，填入地址、用户名与密码，按 Enter 应用。

配置写入 SQLite 的 `state` 表，优先级为 **UI 配置 > 环境变量 > 直连**：只有当类型选择「不使用」时才会读取 `ALL_PROXY` / `HTTPS_PROXY` / `SOCKS5_PROXY` / `NO_PROXY`；选择 SOCKS5 或 HTTP 时使用界面填写的值。切换代理需重启应用生效。代理密码只存在于内存与 SQLite，不写入视图状态或日志。

## 构建与验证

```bash
gofmt -l .          # 应无输出
go vet ./...
go test ./...
go build ./...

# 单独构建两个入口
go build -o whitesail ./cmd/whitesail
go build -o whitesail-tui ./cmd/whitesail-tui
```

CI 配置见 `.github/workflows/ci.yml`：在 `main` 分支的 push / PR 上执行格式检查、vet、测试，并交叉编译 Windows / macOS / Linux 的 amd64、arm64 与 Linux armv7 产物，上传构建二进制与 SHA256 校验和。

## 第一阶段范围

首次启动引导填写自备的 `api_id` / `api_hash`；手机号 + 验证码（含 2FA）登录；会话列表排序、搜索与未读 / 群组过滤；消息历史、实时接收与文本发送；主题切换、设置持久化与离线浏览；终端版同等功能。

明确不做的部分（媒体收发、群管理、机器人、多账号、通话等）及验收标准见 [001 - 产品设计](docs/001-product-design.html#s2)。

## 文档

- [001 - White Sail 产品设计](docs/001-product-design.html)
- [002 - 线框图绘制规范](docs/002-wireframe-guidelines.html)
- [003 - SVG 线框图对照 Demo](docs/003-svg-wireframe-demo.html)
- [004 - 全角渲染线框图对照 Demo](docs/004-fullwidth-wireframe-demo.html)
- [005 - 日志规范](docs/005-logging-guidelines.html)
- [006 - TUI 版本支持需求](docs/006-tui-support.html)
- [007 - 网络代理支持需求](docs/007-network-proxy.html)
- [008 - 代理配置 UI 设计](docs/008-proxy-ui-design.html)
- [009 - 登录验证码下发渠道与文案需求](docs/009-login-code-delivery.html)
- [010 - 免打扰会话列表展示需求](docs/010-muted-chat-indicator.html)
