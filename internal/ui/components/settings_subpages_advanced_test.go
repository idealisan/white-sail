package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// newSubPageProps 构造带 OpenSubPage 记录的 SettingGroupProps，供子页面测试复用。
func newSubPageProps() (SettingGroupProps, *map[string]string, *[]settingKV) {
	return newGroupProps()
}

// 渲染高级叶子子页面，窗口高度足够容纳所有条目。
func renderAdvancedSubPage(t *testing.T, id string, p SettingGroupProps) *ui.Tester {
	t.Helper()
	tester := newTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { AdvancedSubPage(c, id, p) })
	}, 700, 4000)
	tester.Frame()
	return tester
}

// ⑤-a 管理本地存储：用量、三个滑块、六类缓存勾选与清理按钮全部渲染。
func TestAdvancedStorageSubPageRenders(t *testing.T) {
	p, _, _ := newSubPageProps()
	tester := renderAdvancedSubPage(t, subAdvancedStorage, p)
	want := []string{
		"advanced-storage-item-usage", "advanced-storage-usage-bar",
		"advanced-storage-item-cache-total", "advanced-storage-slider-cache-total",
		"advanced-storage-item-cache-media", "advanced-storage-slider-cache-media",
		"advanced-storage-item-cache-days", "advanced-storage-slider-cache-days",
		// 分类缓存改为多选页入口 + 安全清理按钮。
		"advanced-storage-item-clear", "advanced-storage-item-clear-button",
	}
	for _, label := range want {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("本地存储子页面缺少无障碍 Label %q", label)
		}
	}
}

// ⑤-a 勾选与清理按钮点击后通过 p.Set 持久化。
func TestAdvancedStorageSubPageWrites(t *testing.T) {
	p, values, records := newSubPageProps()
	// 用导航宿主驱动真实链路：点开「清理时删除的类别」进入多选页 → 勾选图片 →
	// 点「完成」返回 → 点「清理缓存」直接执行（安全操作，不弹危险确认）。
	h := newNavHost(t, p, func(c *ui.Context, gp SettingGroupProps) { AdvancedSubPage(c, subAdvancedStorage, gp) })

	// 勾选「图片」（默认 false → true）。
	if err := h.Click("advanced-storage-item-clear"); err != nil {
		t.Fatalf("点开清理类别多选页失败: %v", err)
	}
	h.Frame()
	if err := h.Click("nav-multi-item-photos"); err != nil {
		t.Fatalf("多选页里勾选图片缓存失败: %v", err)
	}
	h.Frame()
	if err := h.Click("nav-action"); err != nil {
		t.Fatalf("点击多选页「完成」失败: %v", err)
	}
	h.Frame()
	if h.nav.Depth != 0 {
		t.Fatalf("点「完成」后应返回存储页，实际深度 %d", h.nav.Depth)
	}
	// 点击清理按钮，应直接执行（不弹确认框）。
	if err := h.Click("advanced-storage-clear"); err != nil {
		t.Fatalf("点击清理缓存按钮失败: %v", err)
	}
	h.Frame()
	if _, ok := h.Find("confirm-ok"); ok {
		t.Fatalf("清理缓存是安全操作，不应弹出确认框")
	}

	foundPhotos := false
	for _, r := range *records {
		if r.key == settingsMultiKey("advanced_storage_clear", "photos") && r.value == "true" {
			foundPhotos = true
		}
	}
	if !foundPhotos {
		t.Fatalf("本地存储子页面照片勾选未回写: records=%+v", *records)
	}
	// 回写后从 Get 能读到新值。
	if (*values)[settingsMultiKey("advanced_storage_clear", "photos")] != "true" {
		t.Fatalf("图片缓存勾选应写回 true，实际 %q", (*values)[settingsMultiKey("advanced_storage_clear", "photos")])
	}
	// 清理动作应递增修订号。
	if (*values)["advanced_storage_last_clear_rev"] == "" || (*values)["advanced_storage_last_clear_rev"] == "0" {
		t.Fatalf("清理缓存应写入修订号，实际 %q", (*values)["advanced_storage_last_clear_rev"])
	}
}

// ⑤-b 实验性功能：每组代表性 flag、搜索框、恢复默认值均渲染。
func TestAdvancedExperimentalSubPageRenders(t *testing.T) {
	p, _, _ := newSubPageProps()
	tester := renderAdvancedSubPage(t, subAdvancedExperimental, p)
	want := []string{
		"advanced-experimental-item-reset", "advanced-experimental-reset",
		"advanced-experimental-search-row", "advanced-experimental-search",
	}
	for _, f := range advancedExperimentFlags {
		want = append(want,
			"advanced-experimental-item-"+f.slug,
			"advanced-experimental-item-"+f.slug)
	}
	for _, label := range want {
		if _, ok := tester.Find(label); !ok {
			t.Errorf("实验性功能子页面缺少无障碍 Label %q", label)
		}
	}
}

// ⑤-b 开关与恢复默认值通过 p.Set 持久化：开一个开关，再恢复默认值应写回 false。
func TestAdvancedExperimentalSubPageWrites(t *testing.T) {
	p, _, records := newSubPageProps()
	tester := renderAdvancedSubPage(t, subAdvancedExperimental, p)

	// 开启「优先 IPv6」（默认 false → true）。
	if err := tester.Click("advanced-experimental-item-ipv6-first-switch"); err != nil {
		t.Fatalf("点击实验开关失败: %v", err)
	}
	tester.Frame()
	// 恢复默认值：把所有已开启开关写回 false。
	if err := tester.Click("advanced-experimental-reset"); err != nil {
		t.Fatalf("点击恢复默认值失败: %v", err)
	}

	on, off := false, false
	for _, r := range *records {
		if r.key != advancedExperimentKey("ipv6-first") {
			continue
		}
		if r.value == "true" {
			on = true
		}
		if r.value == "false" {
			off = true
		}
	}
	if !on || !off {
		t.Fatalf("恢复默认值应先写 true 再写 false，实际记录: %+v", *records)
	}
}

// 两个入口点击后触发 p.OpenSubPage，并带上正确的子页面 id。
func TestAdvancedGroupEntriesOpenSubPage(t *testing.T) {
	p, _, records := newSubPageProps()
	var opened []string
	p.OpenSubPage = func(id string) { opened = append(opened, id) }

	tester := renderGroup(t, func(c *ui.Context, p SettingGroupProps) {
		AdvancedGroupSection(c, p)
	}, p)

	if err := tester.Click("advanced-entry-storage"); err != nil {
		t.Fatalf("点击管理本地存储入口失败: %v", err)
	}
	if err := tester.Click("advanced-entry-experimental"); err != nil {
		t.Fatalf("点击实验性功能入口失败: %v", err)
	}

	want := []string{subAdvancedStorage, subAdvancedExperimental}
	if len(opened) != len(want) {
		t.Fatalf("OpenSubPage 调用次数 = %d, 期望 %d, 实际: %v", len(opened), len(want), opened)
	}
	for i := range want {
		if opened[i] != want[i] {
			t.Errorf("第 %d 次 OpenSubPage = %q, 期望 %q", i, opened[i], want[i])
		}
	}
	// 入口已改为路由，不应再写 opened 标记值。
	if len(*records) != 0 {
		t.Fatalf("点击入口不应再写标记值，实际: %+v", *records)
	}
}
