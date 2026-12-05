package app

import (
	"testing"

	"github.com/idealisan/white-sail/internal/domain"
)

// TestCacheLimitPersists 验证设置页修改缓存上限后写入主库并更新视图（AC-C8）。
func TestCacheLimitPersists(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})
	a.OnCacheLimitChanged(1024 << 20)

	got, err := st.Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if got.CacheLimit() != 1024<<20 {
		t.Fatalf("缓存上限未落库: %d", got.CacheLimit())
	}
	if s := a.State(); s.CacheLimitBytes != 1024<<20 {
		t.Fatalf("视图缓存上限 = %d, 期望 %d", s.CacheLimitBytes, int64(1024<<20))
	}
}

// TestClearCacheResetsViews 验证「清理缓存」清空 mock 缓存并把占用刷新为 0。
func TestClearCacheResetsViews(t *testing.T) {
	st := newFakeStore()
	fc := newFakeCache()
	a := newTestAppWithCache(t, st, &fakeClient{}, fc)
	a.OnClearCache()
	if s := a.State(); s.CacheBytes != 0 {
		t.Fatalf("清理后占用应为 0，实际 %d", s.CacheBytes)
	}
	// UI 据此作废解码缓存（缩略图与头像的渲染文件会被重写）。
	if s := a.State(); s.CacheEpoch != 1 {
		t.Fatalf("清理后 CacheEpoch 应为 1，实际 %d", s.CacheEpoch)
	}
}

// TestInitialCacheLimitDefault 验证未设置时视图使用默认 500 MB 上限。
func TestInitialCacheLimitDefault(t *testing.T) {
	st := newFakeStore()
	st.settings = domain.Settings{APIID: 1, APIHash: "h"}
	a := newTestApp(t, st, &fakeClient{})
	if s := a.State(); s.CacheLimitBytes != domain.CacheDefaultLimitBytes {
		t.Fatalf("默认上限 = %d, 期望 %d", s.CacheLimitBytes, domain.CacheDefaultLimitBytes)
	}
}
