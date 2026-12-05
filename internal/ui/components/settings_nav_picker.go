// 设置页的对话（群组 / 频道 / 联系人）选择页：数据来自会话列表，可能非常多，
// 所以按 iOS 的做法单独成一页——顶部搜索框 + 多选列表 + 右上角「完成」。
// 选中结果写回调用方指定的设置键（逗号分隔的 chat_id），不弹任何对话框。
package components

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// settingsPickerQuery 是选择页搜索框的跨帧状态。
type settingsPickerQuery struct {
	Query string
}

// settingsPickerItem 是选择页里的一行对话（全部是非消息元数据）。
type settingsPickerItem struct {
	ID       int64
	Label    string // 显示名称
	Subtitle string // 类型 / 未读数等补充信息
}

// settingsNavPickerPage 渲染对话选择页。
// value 是打开页面时记录的设置键，选中结果写回该键。
func settingsNavPickerPage(c *ui.Context, p SettingGroupProps, value string) *SettingsNavState {
	root := ui.Column(c).FillWidth().Label("nav-picker-page")
	st := settingsNavLocal(root, "nav-picker", p)
	query := ui.Local(root, "nav-picker-query", func() settingsPickerQuery { return settingsPickerQuery{} })
	if st == nil || query == nil {
		return nil
	}
	items := settingsPickerItems(p)
	selected := settingsPickerSelection(p.Get(value, ""))
	chosen := make(map[int64]bool, len(selected))
	for _, id := range selected {
		chosen[id] = true
	}
	page := st.navTop()

	root.Children(func() {
		settingsNavPageFrame(c, page.Title, "完成",
			func() { st.navPop() },
			func() { st.navPop() },
			func() {
				settingsSearchRow(c, "nav-picker-search", "在对话中搜索", &query.Query)
				visible := filterSettingsPickerItems(items, query.Query)
				settingsSectionHeader(c, "对话")
				if len(items) == 0 {
					settingsCard(c, func() {
						HintSetting(c, "会话列表还在加载，稍后自动出现。")
					})
					settingsUnderHeaderHint(c)
					return
				}
				if len(visible) == 0 {
					settingsCard(c, func() {
						HintSetting(c, "没有匹配的对话。")
					})
					return
				}
				settingsCard(c, func() {
					for i, it := range visible {
						if i > 0 {
							settingsCardDivider(c, settingItemLabelWidth)
						}
						it := it
						on := chosen[it.ID]
						settingsNavCheckRow(c, fmt.Sprintf("nav-picker-item-%d", it.ID),
							it.Label, it.Subtitle, "", on, func() {
								if chosen[it.ID] {
									delete(chosen, it.ID)
								} else {
									chosen[it.ID] = true
								}
								p.Set(value, settingsPickerEncode(chosen))
							})
					}
				})
				settingsUnderHeaderHint(c)
			})
	})
	return st
}

// settingsUnderHeaderHint 在列表卡片后留一点底部间距，避免紧贴窗口边缘。
func settingsUnderHeaderHint(c *ui.Context) {
	ui.Box(c).Fill().Height(12)
}

// settingsSearchRow 渲染列表页顶部搜索框（iOS 风格圆角输入条）。
func settingsSearchRow(c *ui.Context, label, placeholder string, target *string) {
	ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
		box := ui.Row(c).Fill().Height(36).Padding(0, 12).Radius(10).
			Background(c.Theme().Surface).AlignItems(ui.Center)
		box.Children(func() {
			ui.TextInput(c, target).Placeholder(placeholder).FillWidth().
				MinHeight(30).Label(label)
		})
	})
}

// settingsPickerItems 把账号会话列表转成选择页条目（本机会话除外）。
func settingsPickerItems(p SettingGroupProps) []settingsPickerItem {
	out := make([]settingsPickerItem, 0, len(p.Account.Sessions))
	for _, s := range p.Account.Sessions {
		if s.Current {
			continue
		}
		label := sessionTitle(s)
		if strings.TrimSpace(label) == "" {
			label = fmt.Sprintf("对话 %d", s.Hash)
		}
		sub := sessionSubtitle(s)
		out = append(out, settingsPickerItem{
			ID:       s.Hash,
			Label:    label,
			Subtitle: sub,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// filterSettingsPickerItems 按名称 / 副标题过滤（不区分大小写）。
func filterSettingsPickerItems(items []settingsPickerItem, query string) []settingsPickerItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	out := make([]settingsPickerItem, 0, len(items))
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Label), q) ||
			strings.Contains(strings.ToLower(it.Subtitle), q) {
			out = append(out, it)
		}
	}
	return out
}

// settingsPickerSelection 解析逗号分隔的 id 列表。
func settingsPickerSelection(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]int64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, id)
	}
	return out
}

// settingsPickerEncode 把选中集合编码成排序后的逗号分隔字符串。
func settingsPickerEncode(chosen map[int64]bool) string {
	ids := make([]int64, 0, len(chosen))
	for id, on := range chosen {
		if on {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ",")
}
