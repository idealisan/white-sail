package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 「高级」分组的扩展设置 key（docs/033 第⑤节、docs/034 命名规范）。
const (
	keyAdvancedAutoCheckUpdates    = "advanced_auto_check_updates"
	keyAdvancedBetaChannel         = "advanced_beta_channel"
	keyAdvancedCheckNow            = "advanced_check_now"
	keyAdvancedDownloadPath        = "advanced_download_path"
	keyAdvancedAskDownloadPath     = "advanced_ask_download_path"
	keyAdvancedManageStorage       = "advanced_manage_storage"
	keyAdvancedAutoDownloadPrivate = "advanced_auto_download_private"
	keyAdvancedAutoDownloadGroups  = "advanced_auto_download_groups"
	keyAdvancedAutoDownloadChan    = "advanced_auto_download_channels"
	keyAdvancedTitleChatName       = "advanced_title_show_chat_name"
	keyAdvancedTitleAccountName    = "advanced_title_show_account_name"
	keyAdvancedTitleUnreadCount    = "advanced_title_show_unread_count"
	keyAdvancedNativeFrame         = "advanced_native_window_frame"
	keyAdvancedTrayIcon            = "advanced_tray_icon"
	keyAdvancedTaskbarWindow       = "advanced_taskbar_window"
	keyAdvancedMonochromeTray      = "advanced_monochrome_tray"
	keyAdvancedStartOnBoot         = "advanced_start_on_boot"
	keyAdvancedStartMinimized      = "advanced_start_minimized"
	keyAdvancedRestoreOnStart      = "advanced_restore_on_start"
	keyAdvancedHWAccel             = "advanced_hw_accel"
	keyAdvancedOpenGL              = "advanced_enable_opengl"
	keyAdvancedSpellcheck          = "advanced_spellcheck"
	keyAdvancedSpellAutoDownload   = "advanced_spellcheck_auto_download"
	keyAdvancedScreenReaderOff     = "advanced_screen_reader_disabled"
	keyAdvancedExperimental        = "advanced_experimental"
	keyAdvancedExportData          = "advanced_export_data"
)

// advancedSwitchRow 渲染「高级」分组内的开关条目，Label 统一用 advanced- 前缀定位。
func advancedSwitchRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "advanced-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("advanced-switch-" + slug).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// advancedTextRow 渲染「高级」分组内的文本输入条目（如下载路径）。
func advancedTextRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug, def, placeholder string) {
	value := p.Get(key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "advanced-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.TextInput(c, &value).Placeholder(placeholder).Width(220).
				Label("advanced-input-" + slug).Changed() {
				p.Set(key, value)
			}
		},
	})
}

// advancedChoiceRow 渲染「高级」分组内的多选一枚举条目（值存约定字符串）。
func advancedChoiceRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug string, options, values []string, def string) {
	cur := 0
	stored := p.Get(key, def)
	for i, v := range values {
		if v == stored {
			cur = i
			break
		}
	}
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "advanced-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.Segmented(c, &cur, options...).Label("advanced-choice-" + slug).Changed() {
				p.Set(key, values[clampIndex(cur, len(values))])
			}
		},
	})
}

// advancedEntryRow 渲染「高级」分组内需平台/服务端能力的二级入口，点击进入独立说明页，
// 不再做成只写标记值的死入口（审计批次3）。
func advancedEntryRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug string) {
	settingsInfoRow(c, settingsNav(p), "advanced-"+slug, title, subtitle, "本客户端暂不支持该功能。")
}

// advancedSubPageEntry 渲染打开叶子子页面的入口，点击调用 p.OpenSubPage。
func advancedSubPageEntry(c *ui.Context, p SettingGroupProps, id, title, subtitle, slug string) {
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Trailing: "›",
		Label: "advanced-entry-" + slug,
		OnClick: func() {
			if p.OpenSubPage != nil {
				p.OpenSubPage(id)
			}
		},
	})
}

// AdvancedGroupSection 渲染「高级」分组（docs/033 第⑤节）。
// 全部为应用级本地设置，通过 SettingGroupProps 读写 SQLite 扩展项。
// 二级内容（实验性功能、本地存储）通过 OpenSubPage 打开独立叶子子页面。
func AdvancedGroupSection(c *ui.Context, p SettingGroupProps) {
	// 版本与更新。
	settingsSectionHeader(c, "版本与更新")
	settingsCard(c, func() {
		advancedSwitchRow(c, p, keyAdvancedAutoCheckUpdates, "自动检查更新",
			"启动时检查新版本", "auto-update", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedBetaChannel, "Beta 通道",
			"接收测试版本更新", "beta", false)
		settingsCardDivider(c, 142)
		advancedEntryRow(c, p, keyAdvancedCheckNow, "立即检查",
			"当前版本："+p.Get("advanced_current_version", "未知版本"), "check-now")
	})

	// 数据存储。
	settingsSectionHeader(c, "数据存储")
	settingsCard(c, func() {
		advancedTextRow(c, p, keyAdvancedDownloadPath, "下载路径",
			"接收文件的保存目录", "download-path", "默认下载目录", "输入下载目录")
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title: "打开下载目录", Subtitle: "在文件管理器中显示下载文件夹",
			Label: "advanced-item-open-download", Trailing: "打开 ›",
			OnClick: func() {
				if p.OnOpenDownloadPath != nil {
					p.OnOpenDownloadPath(p.Get(keyAdvancedDownloadPath, ""))
				}
			},
		})
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedAskDownloadPath, "下载前询问路径",
			"每次保存文件前确认目录", "ask-path", false)
		settingsCardDivider(c, 142)
		advancedSubPageEntry(c, p, subAdvancedStorage, "管理本地存储",
			"查看用量并清理缓存", "storage")
	})

	// 媒体自动下载：私聊 / 群组 / 频道。
	settingsSectionHeader(c, "媒体自动下载")
	settingsCard(c, func() {
		advancedSwitchRow(c, p, keyAdvancedAutoDownloadPrivate, "私聊中的媒体",
			"自动下载私聊照片与文件", "auto-private", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedAutoDownloadGroups, "群组中的媒体",
			"自动下载群组照片与文件", "auto-groups", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedAutoDownloadChan, "频道中的媒体",
			"自动下载频道照片与文件", "auto-channels", false)
	})

	// 窗口标题。
	settingsSectionHeader(c, "窗口标题")
	settingsCard(c, func() {
		advancedSwitchRow(c, p, keyAdvancedTitleChatName, "显示聊天名称",
			"标题栏显示当前聊天", "title-chat", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedTitleAccountName, "显示账号名称",
			"多账号时显示当前账号", "title-account", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedTitleUnreadCount, "显示未读总数",
			"标题栏显示未读消息数", "title-unread", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedNativeFrame, "系统原生窗口边框",
			"使用系统提供的窗口边框", "native-frame", false)
	})

	// 系统集成：托盘、任务栏与开机行为。
	settingsSectionHeader(c, "系统集成")
	settingsCard(c, func() {
		advancedSwitchRow(c, p, keyAdvancedTrayIcon, "启用托盘图标",
			"在通知区域显示图标", "tray", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedTaskbarWindow, "在任务栏显示窗口",
			"显示应用窗口按钮", "taskbar", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedMonochromeTray, "单色托盘图标",
			"托盘图标使用单色样式", "mono-tray", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedStartOnBoot, "开机自启动",
			"登录系统后自动运行", "start-boot", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedStartMinimized, "启动时最小化",
			"以最小化状态启动", "start-min", false)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedRestoreOnStart, "启动时恢复窗口",
			"恢复上次的窗口位置", "restore-win", true)
	})

	// 性能：省电与硬件加速。
	settingsSectionHeader(c, "性能")
	settingsCard(c, func() {
		advancedSwitchRow(c, p, keyAdvancedHWAccel, "视频硬件加速",
			"使用显卡解码视频", "hw-accel", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedOpenGL, "启用 OpenGL",
			"使用 OpenGL 渲染界面", "opengl", false)
		settingsCardDivider(c, 142)
		settingsNavEntry(c, settingsNav(p), "advanced-power-saving", "省电模式", "减少动画与特效以节省电量",
			"", func() { p.OpenSubPage(subAdvancedPower) })
	})

	// 拼写检查与屏幕阅读器。
	settingsSectionHeader(c, "辅助功能")
	settingsCard(c, func() {
		advancedChoiceRow(c, p, keyAdvancedSpellcheck, "拼写检查",
			"选择词典来源", "spellcheck",
			[]string{"系统", "自定义", "关闭"}, []string{"system", "custom", "off"}, "system")
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedSpellAutoDownload, "自动下载词典",
			"按需获取拼写词典", "spell-download", true)
		settingsCardDivider(c, 142)
		advancedSwitchRow(c, p, keyAdvancedScreenReaderOff, "禁用屏幕阅读器模式",
			"关闭屏幕阅读器适配的优化", "screen-reader", false)
	})

	// 实验性功能与数据导出入口（二级内容由上层接线后以卡片展开）。
	settingsSectionHeader(c, "其他")
	settingsCard(c, func() {
		advancedSubPageEntry(c, p, subAdvancedExperimental, "实验性功能",
			"开启后需重启应用", "experimental")
		settingsCardDivider(c, 142)
		advancedEntryRow(c, p, keyAdvancedExportData, "导出数据",
			"导出本地聊天数据", "export-data")
	})

	HintSetting(c, "高级设置仅保存在本机，修改后无需登录即可生效。")
}
