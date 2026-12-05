# 034 - 设置分组并行开发契约

> 本文是设置项功能并行开发的团队契约。基于 `docs/033` 的设置项梳理，
> 排除本项目暂不支持的项（界面缩放、Premium/积分/货币/商业/送礼、FAQ/功能介绍/提问）后，
> 由多个团队并行实现各分组的 UI 与本地 SQLite 链路。

## 1. 已完成的主干骨架

主分支（settings-layout）已完成以下共享基础设施，团队**不需要也不应该修改**这些文件：

| 文件 | 内容 |
|---|---|
| `internal/domain/settings.go` | `Settings.Extras map[string]string` 扩展设置项存储 + `Extra()` 读取 |
| `internal/store/store.go` | 通用键值读写：未知 key 收进 `Extras`，`SaveSettings` 写回 |
| `internal/view/view.go` | 新 `SettingsSection` 枚举、`State.SettingValues`、`OnSettingChanged` 事件 |
| `internal/app/settings.go` | `OnSettingChanged(key, value)` 写 SQLite 并刷新 state |
| `internal/app/app.go` | `initialState` 投影 `SettingValues` |
| `internal/ui/components/settings.go` | 菜单条目、`SettingsContentProps` 设置总线、switch 分支调用各组组件 |
| `internal/ui/components/settings_group_contract.go` | `SettingGroupProps` 契约 + `groupBool` 辅助 |
| `internal/ui/components/settings_group_*.go` | 各团队负责的组件文件（占位版本，团队替换） |

数据链路：

```
用户操作 UI 组件
  -> props.Set(key, value)
  -> app.OnSettingChanged -> store.SaveSettings (SQLite state 表)
  -> state.SettingValues[key] = value
  -> 下一帧 props.Get(key) 读到新值
```

## 2. 团队分工与文件归属

每个团队**只修改自己名下的一到两个文件**，绝不碰其它团队文件或主干文件。

| 团队 | 负责文件 | 分组（docs/033 一级） |
|---|---|---|
| A 通知与隐私 | `settings_group_notifications.go`、`settings_group_privacy.go` | 通知、隐私与安全（含子页面） |
| B 聊天与文件夹 | `settings_group_chat.go`、`settings_group_folders.go` | 聊天设置、文件夹 |
| C 高级与设备 | `settings_group_advanced.go`、`settings_group_devices.go` | 高级、设备与通话、省电模式 |
| D 账号与关于 | `settings_group_account.go`（新建）、`settings_about.go`（如需要） | 账号资料编辑增强、关于 |

团队 A 的 `NotificationsGroupSection` / `PrivacyGroupSection` 占位函数已在对应文件里；
团队 D 的账号分组目前由 `AccountSection`（`settings.go`）承载，团队 D 应新建
`settings_group_account.go` 并在其中实现增强版账号组件，由主代理接线。

## 3. 组件契约

每个分组组件的签名固定：

```go
func XxxGroupSection(c *ui.Context, p SettingGroupProps)
```

`SettingGroupProps` 提供：

```go
Get(key, defaultValue string) string  // 读设置值
Set(key, value string) func()         // 写设置值（忽略返回的 func）
Values map[string]string              // 当前全部扩展设置快照
```

辅助函数 `groupBool(p, key, defaultVal bool) bool` 读取布尔设置。

## 4. key 命名规范

| 类型 | 存储格式 | 读取方式 |
|---|---|---|
| 布尔 | 字符串 `"true"` / `"false"` | `groupBool(p, key, false)` |
| 枚举 | 约定字符串（如 `all` / `contacts` / `none`） | `p.Get(key, "all")` |
| 整数 | 十进制字符串 | `strconv.Atoi(p.Get(key, "0"))` |

命名规则：小写下划线，**前缀分组名**，例如：

```
notify_desktop_sound      通知 - 桌面声音开关
notify_show_sender        通知 - 显示发送者
privacy_phone             隐私 - 电话号码可见性（枚举）
privacy_last_seen         隐私 - 上次在线（枚举）
chat_theme_mode           聊天 - 主题模式（枚举）
chat_send_with_enter      聊天 - 发送键行为
folders_view_mode         文件夹 - 视图模式
advanced_hw_accel         高级 - 硬件加速开关
devices_output            设备 - 输出设备
```

**禁止**把任何用户隐私值（密码、令牌、真实手机号等）写入设置。

## 5. 组件风格约定

沿用本项目已建立的 iOS 风格组件（见 `docs/031`、`docs/032`）：

- 统一用 `settingsCard` 分组卡片 + `SettingItem` 系列条目骨架
- 可用便捷条目：`SwitchSetting` / `ChoiceSetting` / `MultiChoiceSetting` /
  `InputSetting` / `HintSetting` / `DetailSetting`
- 每个组件和控件都要有无障碍 Label（不显示），命名带分组前缀，
  例如 `notify-switch-desktop`、`privacy-choice-phone`
- 不要使用 emoji；不要用绝对路径或用户名

## 6. 团队交付要求

每个团队完成后：

1. 在自己文件里实现完整的分组 UI（覆盖 docs/033 该分组的条目，功能回调可留空接口）
2. 每个设置项通过 `p.Set` 写本地 SQLite，通过 `p.Get` 读回
3. 补组件测试：用 `tester.Find(label)` 验证条目存在、点击开关/选项后 `p.Set` 被调用
4. 跑 `go test ./internal/ui/components` 通过
5. 不提交主干文件；只提交自己的组件文件与自己的测试文件

## 7. 集成

主代理负责：各团队分支合并回 settings-layout，解决 props 接线冲突，
跑全量测试，渲染整窗口模拟截图确认效果，最后提 PR。
