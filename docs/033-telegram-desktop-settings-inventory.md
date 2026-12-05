# 033 - Telegram Desktop 设置项全景梳理

> 本文梳理 Telegram 官方 C++ 客户端（Telegram Desktop）所支持的设置项，作为本项目
> 后续设置功能实现的依据与来源。基于**纯源码静态分析**，未读取任何用户数据。

## 0. 来源与方法

| 项 | 内容 |
|---|---|
| 官方仓库 | `telegramdesktop/tdesktop`（https://github.com/telegramdesktop/tdesktop） |
| 分析版本 | **v5.13.1** |
| 本地源码 | 官方仓库的本地克隆（fork），版本 tag `v5.13.1`（本地路径因涉及用户隐私不在此记录） |
| 核心入口 | `Telegram/SourceFiles/settings/sections/settings_main.cpp`（主设置页 + 主菜单） |
| 分析文件 | `settings_builder.cpp`、`settings_common.*`、`settings/sections/settings_*.cpp`、`settings/cloud_password/*` 等全部设置相关源码 |

**关键发现**：`settings_builder.cpp`（494 行）本身只是通用构建框架（`SectionBuilder` / `BuildHelper` / `SearchRegistry`），不含具体条目。一级分组定义分散在 `settings/sections/settings_*.cpp` 末尾的 `const auto kMeta = BuildHelper({...})` 块中（`parentId = MainId()` 表示一级分组）。子页面通过 `parentId` 挂到对应一级分组下。

**标注图例**（每个条目末尾）：

| 标记 | 含义 |
|---|---|
| L | **应用级**：本地设置，所有账号共享，存本地 SQLite / 配置，无需登录 |
| A | **账号级**：跟随当前账号（`session->settings()`），不跨账号 |
| N | **需联网**：通过 API 拉取 / 提交服务端数据 |
| S | **安全敏感**：涉及密码 / 隐私 / 权限，实现需额外校验或二次确认 |

> 说明：v5.13.1 中不少条目（礼物隐私、收藏音乐隐私、Passkeys、Credits/TON、商业功能）是近几个版本新增的。

---

## 1. 完整树状结构

### 设置主页（Settings / `MainId`）

入口：主菜单「设置」→ `showSettings()` → `MainId()`。页面顶部为个人资料封面（头像 / 姓名 / 电话 / 用户名 / Premium 徽章 / 二维码）。

```text
设置 (Settings) [主页]
├─ 我的资料 (My Profile)                      → 资料页（非 settings section）        [A,N]
├─ 通知 (Notifications)                        → ① 一级分组
├─ 隐私与安全 (Privacy and Security)           → ② 一级分组
├─ 聊天设置 (Chat Settings)                    → ③ 一级分组
├─ 文件夹 (Folders) [条件显示]                 → ④ 一级分组
├─ 高级 (Advanced)                             → ⑤ 一级分组
├─ 设备/通话 (Devices / Calls)                 → ⑥ 一级分组
├─ 省电模式 (Power Saving)                     → 弹窗开关动画/贴纸/特效              [L]
├─ 语言 (Language)                             → 当前语言母语名，点击切换            [L/A]
├─ ── 分隔：界面缩放 ──
├─ 界面缩放 (Interface Scale)                  → 滑块 + 自动开关 + 实时预览，需重启  [L]
├─ ── 分隔：Premium 区（条件显示）──
├─ Telegram Premium                            → 订阅页                              [A,N]
├─ 积分 (Credits)                              → 星星余额/历史                       [A,N]
├─ TON 钱包/货币 (Currency) [条件：有余额]     → 货币页                              [A,N]
├─ Telegram 商业版 (Business)                  → 商业页                              [A,N]
├─ 赠送高级会员 (Gift Premium) [条件]          → 选择接收者送礼                      [N]
├─ ── 分隔：帮助区 ──
├─ 常见问题 (FAQ)                              → 帮助中心网页                        [N]
├─ 功能介绍 (Features)                         → 功能介绍网页                        [N]
├─ 提问 (Ask a Question)                       → 联系 @support                       [N]
├─ ── 顶栏菜单 ──
├─ 添加账号 (Add Account)                      → 登录新账号（未达上限时显示）        [A]
├─ 编辑资料信息 (Information)                  → 信息编辑页                          [A,N]
└─ 退出登录 (Log Out)                          → 登出确认（红色危险项）              [A]
   ※ 动态建议区（服务端下发时显示）：
      ├─ 验证手机号建议 (Validate Phone Number)                                  [N]
      └─ 设置云密码建议 (Validate Password)                                      [N,S]
```

---

### ① 通知 (Notifications / `NotificationsId`)

源码 `settings_notifications.cpp`，`parentId = MainId()`。

```text
通知 (Notifications)
├─ 【多账号】显示来自 (Show From) [条件：≥2 账号]
│  └─ 显示所有账号的通知 — 开关，关闭时清理其他账号通知                            [L]
├─ 【全局通知】Global Notifications
│  ├─ 桌面通知 (Desktop notifications) — 弹窗提醒                                  [L]
│  ├─ 闪烁/任务栏跳动 (Flash/bounce) — 文案随平台变化                              [L]
│  ├─ 允许声音 (Sound) — 开关                                                      [L]
│  └─ 通知铃声音量 (Notifications volume) — 滑块，可试听                          [L]
├─ 【通知内容】Notify View
│  ├─ 显示发送者姓名 (Show name) — 复选框                                          [L]
│  └─ 显示消息内容 (Show text/preview) — 复选框，依赖姓名开启                      [L]
├─ 【按类型】按对话类型通知 [见子页 ①-a / ①-b]
│  ├─ 私聊 (Private chats)                                                         [A,N]
│  ├─ 群组 (Groups)                                                                [A,N]
│  ├─ 频道 (Channels)                                                              [A,N]
│  └─ 反应 (Reactions)                                                             [A,N]
├─ 【事件】Events
│  ├─ 联系人加入通知 (Joined notifications)                                        [N]
│  └─ 置顶消息通知 (Pinned messages)                                               [L]
├─ 【通话】Calls
│  └─ 在本设备接听通话 (Accept calls)                                              [N]
├─ 【角标】Badge Counter
│  ├─ 包含已静音聊天 (Include muted chats)                                         [L]
│  ├─ 包含已静音文件夹 (Include muted folders) [条件]                              [L]
│  └─ 统计未读消息 (Count unread messages)                                         [L]
└─ 【系统/高级】Native & Advanced
   ├─ 使用系统原生通知 (Use native notifications) [条件]                           [L]
   ├─ 窗口聚焦时跳过弹窗 (Skip toasts in focus) [仅 Windows]                       [L]
   ├─ 通知显示位置/屏幕 (Display) — 多屏时单选                                     [L]
   ├─ 通知位置 (Position) — 预览控件                                               [L]
   └─ 同时显示通知数量 (Count) — 滑块                                              [L]
```

#### ①-a 私聊/群组/频道通知类型页（`NotificationsTypeId`）

同一个类按 `Notify::User / Group / Broadcast` 区分，三种入口标题不同、结构相同。

```text
{私聊 | 群组 | 频道} 通知设置
├─ {私聊/群组/频道} — 分组标题
│  ├─ 启用通知 (Enable notifications) — 开关，右键静音菜单（含时长）              [A,N]
│  ├─ 声音 (Sound) — 开关，依赖「启用」                                            [A,N]
│  ├─ 提示音 (Tone) — 选择铃声 + 音量滑块                                          [A,N]
│  └─ 每个对话音量 (Per-chat volume)                                              [N]
└─ 例外 (Exceptions)
   ├─ 添加例外 (Add exception) — 打开聊天选择框                                   [N]
   └─ 清除所有例外 (Clear exceptions) — 危险操作 [条件：>1 例外]                   [N]
```

#### ①-b 反应通知页（`parentId = NotificationsId`）

```text
反应通知 (Reactions notifications)
├─ 通知我 (Notify about)
│  ├─ 消息反应 (Message reactions) — 所有人/联系人/无人                            [N]
│  └─ 投票表决 (Poll votes) — 所有人/联系人/无人                                   [N]
└─ 设置 (Settings)
   └─ 显示发送者 (Show sender) — 开关                                              [N]
```

---

### ② 隐私与安全 (Privacy and Security / `PrivacySecurityId`)

源码 `settings_privacy_security.cpp`，`parentId = MainId()`。**绝大部分需联网且账号级**。

```text
隐私与安全 (Privacy and Security)
├─ 【安全】Security
│  ├─ 两步验证密码 (Cloud Password / 2FA) — → 云密码子页 ②-f                       [N,S]
│  ├─ 自动删除/默认历史 TTL — → 全局 TTL 子页 ②-d                                  [N]
│  ├─ 本地密码锁 (Local Passcode) — → 本地密码子页 ②-g                             [L,S]
│  ├─ Passkeys/生物识别 [条件] — → ②-e                                             [N,S]
│  ├─ 登录邮箱 (Login email) [条件]                                                [N,S]
│  ├─ 屏蔽的用户 (Blocked Users) — 右侧显示数量 → ②-a                              [N]
│  ├─ 已登录的网站/机器人 [条件>0] → ②-b                                           [N]
│  └─ 活跃会话 (Active Sessions) — 右侧显示数量 → ②-c                              [N]
│     ※ 底部说明：会话每 24 小时自动刷新
├─ 【隐私】Privacy — 每项规则=所有人/联系人/无人 + 例外
│  ├─ 电话号码 (Phone number)                                                      [N]
│  ├─ 上次在线时间 (Last seen) — 含「近一个月」特殊规则                            [N]
│  ├─ 个人头像 (Profile photo) — 含「公开照片」                                    [N]
│  ├─ 转发消息 (Forwards)                                                          [N]
│  ├─ 通话 (Calls)                                                                 [N]
│  ├─ 语音消息 (Voices) [Premium]                                                  [N]
│  ├─ 新用户消息 (Messages / New chats) — 付费/Premium/所有人                      [N]
│  ├─ 生日 (Birthday)                                                              [N]
│  ├─ 收到的礼物自动保存 (Gifts auto-save)                                         [N]
│  ├─ 简介/关于 (Bio / About)                                                      [N]
│  ├─ 收藏的音乐 (Saved music)                                                     [N]
│  └─ 群组邀请 (Groups & invites)                                                  [N]
├─ 【陌生人】New Unknown [Premium/条件]
│  ├─ 自动归档并静音陌生人的消息 — 开关                                            [N]
│  └─ 说明文字
├─ 【机器人】Bots and Websites
│  └─ 清除付款信息 (Clear payment info)                                            [N]
├─ 【文件确认】File confirmations [条件]
│  └─ 编辑例外扩展名 — 文本框                                                      [L]
├─ 【常用联系人】Top Peers
│  ├─ 推荐最常联系人 (Suggest top peers) — 开关                                    [N]
│  └─ 说明文字
└─ 【自毁】若长期未登录则销毁账号 (Self-destruction)
   └─ 时间选择 — 1/3/6/12 个月                                                     [N,S]
```

#### ②-a 屏蔽的用户（Blocked / `BlockedPeersId`）

```text
屏蔽的用户 (Blocked Users)
├─ 添加屏蔽用户 — 置顶按钮，打开选择框                                             [N]
├─ 说明文字
└─ 屏蔽列表 — 可搜索、逐个解除屏蔽                                                 [N]
```

#### ②-b 已登录的网站（Websites / `WebsitesId`）

```text
已登录的网站/机器人 (Connected Websites)
├─ 断开所有连接 — 危险操作                                                        [N]
└─ 已登录列表 — 每项可查看信息(IP/位置/时间)、断开                                [N]
```

#### ②-c 活跃会话（Sessions / `SessionsId`）

```text
活跃会话 (Active Sessions / Devices)
├─ 当前会话 — 本机设备信息                                                        [N]
├─ 终止其他所有会话 — 危险操作                                                    [N]
├─ 未完成的登录 (Incomplete sessions)                                             [N]
├─ 其他会话 — 设备列表，查看/重命名/终止                                          [N]
└─ 若不活跃则自动终止 — 时间选择                                                  [N]
```

#### ②-d 全局 TTL 子页（GlobalTTLId）

```text
自动删除消息 (Auto-delete messages / TTL)
├─ Lottie 动画头图
├─ 消息自动删除时间 — 关闭 / 24 小时 / 7 天 / 1 个月 / 自定义                     [N]
├─ 自定义时间 — 输入任意时长                                                      [N]
└─ 应用到现有聊天 — 批量设置 TTL                                                  [N]
```

#### ②-e Passkeys 子页（PasskeysId）

```text
Passkeys（通行密钥）
├─ Passkey 列表 — 逐个删除                                                        [N,S]
├─ 创建 Passkey — WebAuthn 注册                                                   [N,S]
└─ 说明文字
```

#### ②-f 云密码子页组（`cloud_password/` 目录）

```text
云密码流程（2FA，全为 N,S）
├─ 设置云密码 (Cloud Password Start)
├─ 输入/修改云密码 (Cloud Password Input)
├─ 管理云密码 (Manage) — 改密码/提示/邮箱/关闭
├─ 密码提示 (Hint)
├─ 邮箱 (Email)
├─ 邮箱确认 (Email Confirm)
├─ 登录邮箱 (Login Email)
└─ 登录邮箱确认 (Login Email Confirm)
```

#### ②-g 本地密码子页组（LocalPasscode*Id）

```text
本地密码锁（L,S，本地，无服务端）
├─ 创建本地密码 (Create)
├─ 校验本地密码 (Check)
└─ 管理本地密码 (Manage) — 修改/关闭、锁定超时
```

---

### ③ 聊天设置 (Chat Settings / `ChatId`)

源码 `settings_chat.cpp`，`parentId = MainId()`。外观类多为应用级，贴纸/敏感内容为账号/联网。

```text
聊天设置 (Chat Settings)
├─ 【主题】Themes
│  ├─ 主题选择 — 浅色/深色/跟随系统                                               [L]
│  ├─ 强调色 (Accent color)                                                       [L]
│  ├─ 跟随系统强调色 [条件]                                                       [L]
│  └─ 创建主题 (Create Theme) — 顶栏菜单                                          [L]
├─ 【主题设置】Theme Settings
│  ├─ 聊天名称颜色 (Peer name colors)                                             [L,N]
│  ├─ 自动夜间模式 — 开关 + 时间                                                  [L]
│  └─ 字体 (Font family)                                                          [L]
├─ 【云主题】Cloud Themes — 浏览/应用在线主题                                     [N]
├─ 【背景】Chat Background
│  ├─ 从图库选择 / 从文件选择                                                     [L]
│  ├─ 平铺背景 (Tile wallpaper)                                                   [L]
│  └─ 宽屏自适应布局 (Adaptive for wide)                                          [L]
├─ 【聊天列表快捷操作】Quick Dialog Action [条件]
│  └─ 静音/置顶/已读/删除/归档/禁用                                               [L]
├─ 【贴纸与表情】Stickers & Emoji
│  ├─ 使用大表情 (Large emoji)                                                    [L]
│  ├─ 用表情替换笑脸                                                              [L]
│  ├─ 显示表情建议 (Suggest emoji)                                                [L]
│  ├─ 建议动态表情 [Premium]                                                      [L]
│  ├─ 按表情建议贴纸                                                              [L]
│  ├─ 循环播放动态贴纸                                                            [L]
│  ├─ 我的贴纸 (Stickers you have)                                                [N]
│  └─ 管理表情包 (Manage emoji sets)                                              [N]
├─ 【消息】Messages
│  ├─ 发送消息的方式 (Enter / Ctrl+Enter)                                         [L]
│  ├─ 快速反应 (Quick action reaction)                                            [L]
│  ├─ 角标回复 (Corner reply)                                                     [L]
│  ├─ 角标反应 (Corner reaction)                                                  [L]
│  └─ 上滑切换到下一个频道                                                        [L]
├─ 【敏感内容】Sensitive Content
│  └─ 禁用内容过滤 — 需年龄验证                                                   [N]
├─ 键盘快捷键 → ③-a                                                               [L]
├─ 归档设置 (Archive settings)                                                    [A,N]
└─ 【Support 模式专用，条件】Support settings
   ├─ 发送并切换行为                                                              [A]
   ├─ 启用模板自动补全                                                            [A]
   ├─ 所有消息静音发送                                                            [A]
   └─ 加载聊天时间范围                                                            [A]
```

#### ③-a 键盘快捷键（ShortcutsId）

```text
键盘快捷键 (Keyboard Shortcuts) [L]
├─ 搜索框 — 过滤快捷键
├─ 快捷键分组表（可逐项重录）：
│  ├─ 常规：关闭/锁定/最小化/退出/搜索
│  ├─ 聊天导航：上/下/第一个/最后一个/自己/全部聊天
│  ├─ 文件夹与归档：显示文件夹/上/下/归档/联系人
│  ├─ 消息操作：标记已读/归档/定时/只发送/静音发送
│  ├─ AI 与编辑器：AI 撰写/富文本/链接预览
│  ├─ 语音/视频：录制语音/视频消息
│  └─ 媒体播放器：全屏/播放/暂停/停止/上/下
└─ 重置为默认值 — 危险操作
```

---

### ④ 文件夹 (Folders / `FoldersId`)

`parentId = MainId()`，**条件显示**（需 `appConfig.dialog_filters_enabled`）。

```text
文件夹 (Folders)
├─ 顶部说明 + Lottie 动画
├─ 文件夹列表
│  ├─ 新建文件夹 / 推荐文件夹                                                     [N]
│  └─ 现有文件夹 — 增删改：名称/颜色/包含聊天/排除聊天                            [N]
├─ 【标签】启用标签 [Premium]                                                     [N]
└─ 【视图】View
   ├─ 标签栏方向：垂直 / 水平                                                     [L]
   └─ 标签显示模式：默认 / 仅文本 / 文本+图标 / 仅图标                            [L]
```

---

### ⑤ 高级 (Advanced / `AdvancedId`)

`parentId = MainId()`。**绝大多数为应用级本地设置**。

```text
高级 (Advanced)
├─ 【版本与更新】[条件：HasUpdate]
│  ├─ 自动检查更新 / 安装 Beta 版                                                 [L]
│  ├─ 立即检查 / 当前版本 / 下载进度 / 更新按钮                                   [N]
├─ 【数据存储】Data storage
│  ├─ 连接类型 — 显示代理/传输方式 → 代理设置框                                   [L]
│  ├─ 下载路径 — 选择目录                                                         [L]
│  ├─ 管理本地存储 → ⑤-a                                                          [L]
│  ├─ 下载内容 (Downloads)                                                        [L]
│  └─ 下载前询问路径 — 开关                                                       [L]
├─ 【媒体自动下载】Media auto-download
│  ├─ 私聊中的媒体 — 开关 + 详情框                                                [A]
│  ├─ 群组中的媒体                                                                [A]
│  └─ 频道中的媒体                                                                [A]
├─ 【窗口标题】Window title
│  ├─ 显示聊天名称 / 显示账号名称 [多账号] / 显示未读总数                         [L]
│  └─ 使用系统原生窗口边框 [条件]                                                 [L]
├─ 【关闭行为】[仅 Linux] 后台运行 / 关闭到任务栏 / 退出                          [L]
├─ 【系统集成】System integration
│  ├─ 启用托盘图标 / 在任务栏显示窗口 / 单色托盘图标                              [L]
│  ├─ 退出前警告 [仅 macOS] / 系统文本替换 [macOS] / 圆形图标 [macOS]             [L]
│  ├─ 关闭到任务栏 [仅 Windows] / 添加到「发送到」[Windows]                       [L]
│  ├─ 开机自启动 / 启动时最小化 / 启动时恢复窗口                                  [L]
├─ 【性能】Performance
│  ├─ 省电模式 → PowerSavingBox                                                   [L]
│  ├─ 视频硬件加速                                                                [L]
│  ├─ ANGLE 后端 [Win] / 启用 OpenGL [非 ANGLE/Mac]                               [L]
├─ 【拼写检查】[条件：编译启用]
│  ├─ 系统/自定义拼写检查 / 自动下载词典                                          [L]
│  └─ 管理词典                                                                    [A,N]
├─ 【屏幕阅读器】[条件] 禁用屏幕阅读器模式                                        [L]
├─ 导出数据 (Export data)                                                         [N]
└─ 实验性功能 → ⑤-b                                                               [L]
```

#### ⑤-a 本地存储（LocalStorageId）

```text
管理本地存储 (Manage Local Storage) [L]
├─ 存储用量图表 + 设备用量条
├─ 缓存管理：总大小限制 / 媒体大小限制 / 时间限制（滑块）
├─ 分类缓存（图片/贴纸/语音/视频留言/动画/文件）— 勾选清理
├─ 清理缓存按钮 — 危险操作
└─ 说明文字
```

#### ⑤-b 实验性功能（ExperimentalId）

带搜索框的 flag 列表，改动后重启生效，全部应用级：

```text
实验性功能 (Experimental) [L]
├─ 说明 + 「恢复默认值」
├─ 聊天 — 隐藏列表/未读置顶/静音图标/新视图/自动滚动
├─ 消息 — 小气泡圆角/无限宽度/Cmd 回复/隐藏 AI 按钮
├─ 资料 — 上下文菜单/显示 Peer ID/加入日期/媒体标签页
├─ 贴纸和表情 — 点击打开标签面板/无限最近贴纸
├─ 媒体 — 禁用自动连播/外部查看器/FFmpeg 多线程
├─ 通知 — 隐藏回复按钮/自定义通知/G 通知/Mac 现代通知
├─ 界面 — 小数缩放/高 DPI/Qt RHI/ANGLE/Vulkan/FreeType
└─ 系统 — 优先 IPv6/跳过 URL 注册/死锁检测/Webview 调试
```

---

### ⑥ 设备/通话 (Devices / Calls / `CallsId`)

源码 `settings_calls.cpp`。主菜单标题为「设备」，目标为 Calls 音频设备页。

```text
设备/通话 (Calls / Devices)
├─ 【输出】扬声器 (Speakers) — 选择播放设备，试听                                 [L]
├─ 【输入】麦克风 (Microphone) — 选择录音设备，音量测试                           [L]
├─ 【通话设备】
│  ├─ 通话使用相同设备 — 开关                                                     [L]
│  ├─ 通话扬声器 [条件]                                                           [L]
│  └─ 通话麦克风 [条件]                                                           [L]
├─ 【摄像头】[条件] 摄像头设备 — 选择                                             [L]
└─ 【其他】
   ├─ 在本设备接听通话 (Accept calls)                                             [N]
   └─ 打开系统音频设置                                                            [L]
```

---

### 其他一级页面（从主页 Premium 区进入）

```text
Telegram Premium [A,N]
├─ 订阅/升级卡片 — 1/6/12/24 个月、价格、gift
├─ Premium 功能列表（约 25 项：消息标签/隐藏在线/云壁纸/姓名颜色/故事/
│  双倍限额/更大上传/更快下载/语音转文字/无广告/无限反应/Premium 贴纸/翻译/
│  Business/特效/待办/隐藏转发/AI 撰写/富文本…）
└─ 当前状态/管理

积分 (Credits) [A,N]
├─ 余额 + 星星图标
├─ 历史记录（全部/收入/支出）
├─ 统计/赠送/赚取
└─ 充值入口

货币 (Currency) [A,N]
├─ TON 余额
└─ 提现设置

Telegram Business [A,N]
├─ 功能入口：位置/营业时间/快捷回复/问候消息/离开消息/聊天机器人/
│  聊天介绍/聊天链接（顺序由 appConfig 决定）
└─ 赞助消息设置
```

---

### 搜索体系（贯穿所有页面）

`settings_search.cpp` + `SearchRegistry`（`settings_builder.cpp`）：所有 section 通过 `BuildHelper` 注册，顶部搜索框可跨分组搜索所有条目。`SectionMeta.parentId` 决定搜索结果的面包屑路径（如 `Settings > Privacy and Security > Blocked Users`）。

---

## 2. 设置项级别汇总

| 级别 | 典型分组 | 数据归属 |
|---|---|---|
| **纯应用级 L** | 高级（数据存储/窗口/系统集成/性能/拼写/实验性）、界面缩放、快捷键、通知全局开关、省电、聊天外观（主题/字体/背景/大表情） | 本地 SQLite / `Core::App().settings()`，所有账号共享，无需登录 |
| **账号级 A（本地）** | 自动下载、聊天快捷操作、文件夹视图、消息发送方式 | `session->settings()`，随账号切换 |
| **账号级+联网 AN** | 隐私与安全全部、资料编辑、会话/网站/屏蔽列表、Premium/Credits/Business、全局 TTL、敏感内容、文件夹列表与标签、反应通知、最常联系人 | `session->api()` RPC + 云端同步 |
| **安全敏感 S** | 云密码/2FA、本地密码、Passkeys、登录邮箱、自毁账号、文件确认 | 需额外校验 / 二次确认 |
| **服务端动态/条件显示** | 文件夹、Premium、TON 货币、Passkeys、未知用户归档、Support 设置、验证建议、语音/Premium 星标项 | 由 `appConfig` / `premiumPossible` / `promoSuggestions` 决定显隐 |

---

## 3. 实现优先级建议

### P0 — 基础必须有（第一版）

| # | 功能 | 说明 |
|---|---|---|
| 1 | 设置主页框架 | 分组导航 + 顶栏菜单（编辑资料/退出登录）+ 搜索框（可选） |
| 2 | 个人信息/资料编辑 | 姓名、用户名、电话、简介（Information + My Profile），账号级核心 |
| 3 | 通知基础 | 桌面通知、声音、显示姓名/内容、按类型（私聊/群/频道）开关，高频刚需 |
| 4 | 聊天基础外观 | 主题（深色/浅色/跟随系统）、字体大小、聊天背景，用户最常改 |
| 5 | 隐私与安全核心 | 电话号码可见性、上次在线、头像可见性、屏蔽用户列表，合规底线 |
| 6 | 账号与会话 | 活跃会话列表/终止、登出，账号安全必备 |

### P1 — 进阶（第二版）

| # | 功能 |
|---|---|
| 7 | 语言切换（应用级，成本中等） |
| 8 | 聊天消息行为（发送键、贴纸/表情开关、快捷反应） |
| 9 | 自动下载设置（私聊/群/频道分类） |
| 10 | 文件夹管理（列表+新建+视图，注意条件显示） |
| 11 | 数据存储/缓存管理（本地，纯前端可做） |
| 12 | 本地密码锁（L,S，本地实现相对简单） |
| 13 | 通话/音频设备选择 |
| 14 | 两步验证密码（2FA）入口（依赖服务端，可先做入口跳转） |

### P2 — 可暂缓（成本高 / 需服务端深度配合）

| # | 功能 |
|---|---|
| 15 | 全局 TTL / 自动删除（需多个 RPC） |
| 16 | Passkeys / WebAuthn 生物识别（平台适配复杂） |
| 17 | Credits / TON 钱包 / Premium 订阅 / Business（支付，合规复杂） |
| 18 | 实验性功能 flags（面向极客，用户面窄） |
| 19 | 拼写检查 / 词典管理（需平台能力） |
| 20 | 赞助消息、推荐文件夹、Support 专用设置（条件显示，受众极小） |
| 21 | 屏幕阅读器、ANGLE/OpenGL/Vulkan 后端（特定平台） |
| 22 | 数据导出（服务端长任务） |

---

## 4. 架构建议

1. **双层存储**：优先抽象「应用级设置（本地持久化）」与「账号级设置（跟随会话）」两层，对应 Telegram 源码的 `Core::App().settings()` 与 `session->settings()`。P0 中大量条目是应用级。
2. **统一隐私规则模型**：Privacy 相关全部走服务端，先定义统一「规则模型（所有人/联系人/无人 + 例外列表）」，可一次性支撑电话/上次在线/头像/转发/通话/生日/简介等多个条目，复用度高。
3. **预留搜索元数据**：Telegram 的 `SearchRegistry` 是体验亮点，可作为 P1/P2 增量；先在数据结构上为每个设置项预留 `id / title / keywords / section` 元数据，后续接入成本低。
4. **命名澄清**：v5.13.1 中「设备/通话」入口标题与目标分离（标题=Devices，目标=Calls 音频设备页），自研时建议直接命名为「通话与音频设备」避免混淆。

---

> 本文为静态源码分析产物，作为功能规划依据。实现具体条目时请回到对应源码文件核对细节与最新版本行为。
