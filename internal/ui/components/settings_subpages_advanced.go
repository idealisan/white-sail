package components

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// AdvancedSubPage 高级子页面（⑤-a 本地存储、⑤-b 实验性功能）。
// 返回按钮与标题由设置子页面骨架处理，本组件只渲染页面正文。
func AdvancedSubPage(c *ui.Context, id string, p SettingGroupProps) {
	switch id {
	case subAdvancedStorage:
		advancedStoragePage(c, p)
	case subAdvancedExperimental:
		advancedExperimentalPage(c, p)
	default:
		settingsCard(c, func() { HintSetting(c, "高级子页 "+id+"（实现中）") })
	}
}

// advancedStorageSlider 渲染缓存限制滑块条目：整数以十进制字符串存储。
func advancedStorageSlider(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug, unit string, def, lo, hi int) {
	n, err := strconv.Atoi(p.Get(key, strconv.Itoa(def)))
	if err != nil {
		n = def
	}
	value := float64(n)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle + "（当前 " + strconv.Itoa(n) + " " + unit + "）",
		Label: "advanced-storage-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.Slider(c, &value, float64(lo), float64(hi)).Label("advanced-storage-slider-" + slug).Changed() {
				p.Set(key, strconv.Itoa(int(value)))
			}
		},
	})
}

// advancedStorageClearCategory 是分类缓存中可勾选清理的一类。
type advancedStorageClearCategory struct {
	title string
	slug  string
	key   string
}

// advancedStorageClearCategories 覆盖文档列出的六类缓存。
var advancedStorageClearCategories = []advancedStorageClearCategory{
	{title: "图片", slug: "photos", key: "advanced_storage_clear_photos"},
	{title: "贴纸", slug: "stickers", key: "advanced_storage_clear_stickers"},
	{title: "语音", slug: "voices", key: "advanced_storage_clear_voices"},
	{title: "视频留言", slug: "video-notes", key: "advanced_storage_clear_video_notes"},
	{title: "动画", slug: "animations", key: "advanced_storage_clear_animations"},
	{title: "文件", slug: "files", key: "advanced_storage_clear_files"},
}

// advancedStoragePage 渲染⑤-a 管理本地存储页：用量展示、缓存限制、
// 分类清理勾选与清理按钮。用量数据为本地合成示意值，不读取任何用户消息。
func advancedStoragePage(c *ui.Context, p SettingGroupProps) {
	// 存储用量：文本摘要 + 设备用量条。
	settingsSectionHeader(c, "存储用量")
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "本机缓存", Subtitle: "应用数据 842 MB，媒体缓存 358 MB",
			Label: "advanced-storage-item-usage", Trailing: "15%",
		})
		settingsCardDivider(c, 142)
		t := c.Theme()
		// 左右缩进用 Padding（在元素内部），不要用 Margin——Fill 后再叠水平 Margin
		// 会让用量条右端超出卡片边框（审计报告问题 1）。
		ui.Row(c).Fill().Padding(0, 16, 0, 16).Children(func() {
			ui.Row(c).Fill().Height(10).Margin(0, 8, 0, 8).Radius(5).
				Label("advanced-storage-usage-bar").Children(func() {
				ui.Box(c).Grow(15).Height(10).Radius(5).Background(t.Accent)
				ui.Box(c).Grow(85).Height(10).Radius(5).Background(t.Border)
			})
		})
		HintSetting(c, "已用 1.2 GB，可用 6.8 GB（统计为本机示意值）。")
	})

	// 缓存管理：三个滑块，分别限制总大小、媒体大小与保存时间。
	settingsSectionHeader(c, "缓存管理")
	settingsCard(c, func() {
		advancedStorageSlider(c, p, "advanced_storage_cache_total_mb",
			"总大小限制", "本地缓存总量上限", "cache-total", "MB", 1024, 64, 4096)
		settingsCardDivider(c, 142)
		advancedStorageSlider(c, p, "advanced_storage_cache_media_mb",
			"媒体大小限制", "照片与视频缓存上限", "cache-media", "MB", 512, 64, 2048)
		settingsCardDivider(c, 142)
		advancedStorageSlider(c, p, "advanced_storage_cache_days",
			"时间限制", "缓存保留天数", "cache-days", "天", 30, 1, 365)
	})

	// 分类缓存：勾选需要在清理时删除的类别。
	settingsSectionHeader(c, "分类缓存")
	settingsCard(c, func() {
		for i, cat := range advancedStorageClearCategories {
			checked := groupBool(p, cat.key, false)
			SettingItem(c, SettingItemProps{
				Title: cat.title, Subtitle: "清理时删除此类缓存",
				Label: "advanced-storage-item-clear-" + cat.slug,
				Control: func(c *ui.Context) {
					if ui.Checkbox(c, &checked, "").Label("advanced-storage-check-" + cat.slug).Changed() {
						p.Set(cat.key, strconv.FormatBool(checked))
					}
				},
			})
			if i < len(advancedStorageClearCategories)-1 {
				settingsCardDivider(c, 142)
			}
		}
	})

	// 清理缓存：危险操作，点击记录一次清理动作（实际清理由上层接线）。
	settingsSectionHeader(c, "清理缓存")
	settingsCard(c, func() {
		SettingItem(c, SettingItemProps{
			Title: "清理已选缓存", Subtitle: "删除勾选的缓存类别，操作不可撤销",
			Label: "advanced-storage-item-clear-button",
			Control: func(c *ui.Context) {
				if ui.Button(c, "清理缓存").Label("advanced-storage-clear-button").Clicked() {
					p.Set("advanced_storage_clear_action", "cleared")
				}
			},
		})
		HintSetting(c, "清理后再次查看媒体需要重新从网络获取。")
	})
}

// advancedExperimentFlag 是实验性功能列表中的一个开关。
type advancedExperimentFlag struct {
	section  string
	title    string
	subtitle string
	slug     string
}

// advancedExperimentSections 是分组展示顺序。
var advancedExperimentSections = []string{"聊天", "消息", "资料", "贴纸和表情", "媒体", "通知", "界面", "系统"}

// advancedExperimentFlags 是每组代表性 flag；label 统一带 advanced- 前缀。
var advancedExperimentFlags = []advancedExperimentFlag{
	{"聊天", "隐藏聊天列表", "不在侧栏显示聊天条目", "hide-chat-list"},
	{"聊天", "未读置顶", "未读聊天始终排在前面", "unread-first"},
	{"聊天", "静音图标", "在聊天列表显示静音标记", "mute-icon"},
	{"消息", "小气泡圆角", "使用更小的气泡圆角", "small-bubbles"},
	{"消息", "无限宽度", "消息气泡不限制宽度", "infinite-width"},
	{"消息", "Cmd 回复", "使用 Cmd 键快速回复", "cmd-reply"},
	{"资料", "显示 Peer ID", "在资料页展示对话标识", "peer-id"},
	{"资料", "加入日期", "显示加入群组的日期", "join-date"},
	{"贴纸和表情", "点击打开标签面板", "点击表情即打开标签面板", "tab-panel"},
	{"贴纸和表情", "无限最近贴纸", "不限制最近使用的贴纸数量", "unlimited-recent"},
	{"媒体", "禁用自动连播", "停止媒体自动播放下一个", "no-autoplay"},
	{"媒体", "FFmpeg 多线程", "解码时使用多线程", "ffmpeg-threads"},
	{"通知", "隐藏回复按钮", "通知中不显示回复操作", "hide-reply"},
	{"通知", "自定义通知", "启用自定义通知样式", "custom-notify"},
	{"界面", "小数缩放", "允许非整数倍界面缩放", "fractional-scale"},
	{"界面", "高 DPI", "启用高 DPI 渲染", "high-dpi"},
	{"系统", "优先 IPv6", "网络连接优先使用 IPv6", "ipv6-first"},
	{"系统", "死锁检测", "开启线程死锁检测", "deadlock-check"},
}

// advancedExperimentKey 返回某个实验开关的存储 key。
func advancedExperimentKey(slug string) string {
	return "advanced_experimental_" + strings.ReplaceAll(slug, "-", "_")
}

// advancedFlagRow 渲染单个实验开关；默认关闭，改动经 p.Set 持久化。
func advancedFlagRow(c *ui.Context, p SettingGroupProps, f advancedExperimentFlag) {
	key := advancedExperimentKey(f.slug)
	value := groupBool(p, key, false)
	SettingItem(c, SettingItemProps{
		Title: f.title, Subtitle: f.subtitle,
		Label: "advanced-experimental-item-" + f.slug,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("advanced-experimental-switch-" + f.slug).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// advancedExperimentalPage 渲染⑤-b 实验性功能页：说明、恢复默认值、
// 可搜索的分组 flag 列表。
func advancedExperimentalPage(c *ui.Context, p SettingGroupProps) {
	settingsSectionHeader(c, "实验性功能")
	settingsCard(c, func() {
		HintSetting(c, "以下功能尚在测试，开启后需重启应用，可能不稳定。")
		SettingItem(c, SettingItemProps{
			Title: "恢复默认值", Subtitle: "将所有实验开关恢复为关闭",
			Label: "advanced-experimental-item-reset",
			Control: func(c *ui.Context) {
				if ui.Button(c, "恢复默认值").Label("advanced-experimental-reset").Clicked() {
					for _, f := range advancedExperimentFlags {
						key := advancedExperimentKey(f.slug)
						if groupBool(p, key, false) {
							p.Set(key, "false")
						}
					}
				}
			},
		})
	})

	// 搜索框：局部状态绑定到搜索行元素，过滤仅作用于展示，不改动存储。
	// 搜索行与列表在同一个 build 闭包内，共享 query 指针以完成本帧过滤。
	settingsSectionHeader(c, "功能开关")
	{
		searchRow := ui.Box(c).Fill().Padding(10, 16).Background(c.Theme().Surface).
			Radius(10).Label("advanced-experimental-search-row")
		query := ui.Local(searchRow, "advanced-experimental-search", func() string { return "" })
		searchRow.Children(func() {
			ui.TextInput(c, query).Placeholder("搜索实验性功能").Width(220).
				Label("advanced-experimental-search")
		})

		q := strings.TrimSpace(*query)
		for _, section := range advancedExperimentSections {
			var matched []advancedExperimentFlag
			for _, f := range advancedExperimentFlags {
				if f.section != section {
					continue
				}
				if q != "" && !strings.Contains(f.title, q) && !strings.Contains(f.subtitle, q) {
					continue
				}
				matched = append(matched, f)
			}
			if len(matched) == 0 {
				continue
			}
			settingsSectionHeader(c, section)
			settingsCard(c, func() {
				for i, f := range matched {
					advancedFlagRow(c, p, f)
					if i < len(matched)-1 {
						settingsCardDivider(c, 142)
					}
				}
			})
		}
	}
}
