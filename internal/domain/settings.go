// Package domain 提供基于 gotd/td/tg 原始类型的纯函数。
//
// 约定（docs/027）：
//   - 不复制 gotd 的字段，不新建数据 struct；
//   - 每个 tg 模型对应一个文件，该模型的所有行为函数都放这个文件；
//   - 函数名不带类型前缀（Summary 而非 MessageSummary）；
//   - 本包可依赖 gotd/td/tg；view / ui / tui 不得依赖本包。
package domain

// Settings 用户设置，全部持久化到 SQLite 的 state 表，不生成配置文件。
// 这是本地配置，不是 Telegram 数据模型，保留为本包 struct。
type Settings struct {
	Theme                string
	NotificationsEnabled bool
	APIID                int64
	APIHash              string
	ProxyEnabled         bool
	ProxyList            []ProxyEntry
	// CacheLimitBytes 是缓存容量上限（cache.db + cache/files/ 合计）。
	// 0 表示沿用默认值 CacheDefaultLimitBytes（docs/026 §7.1）。
	CacheLimitBytes int64
}

// 缓存上限的取值范围与默认值（docs/026 §7.1 / §8.2）：100 MB ~ 5 GB，默认 500 MB。
const (
	CacheDefaultLimitBytes = 500 << 20
	CacheMinLimitBytes     = 100 << 20
	CacheMaxLimitBytes     = 5 << 30
)

// CacheLimit 返回实际生效的缓存上限：未设置或越界时收敛到合法范围。
func (s Settings) CacheLimit() int64 {
	limit := s.CacheLimitBytes
	if limit <= 0 {
		return CacheDefaultLimitBytes
	}
	if limit < CacheMinLimitBytes {
		return CacheMinLimitBytes
	}
	if limit > CacheMaxLimitBytes {
		return CacheMaxLimitBytes
	}
	return limit
}

// ProxyEntry 是一个用户自备的代理条目。Pass 属于敏感信息，禁止写入日志与视图状态。
type ProxyEntry struct {
	ID       string
	Type     string // socks5 | http
	Addr     string
	Port     string
	User     string
	Pass     string
	Selected bool
}

// SelectedProxy 返回启用状态下被选中的代理条目。
func SelectedProxy(s Settings) (ProxyEntry, bool) {
	if !s.ProxyEnabled {
		return ProxyEntry{}, false
	}
	for _, entry := range s.ProxyList {
		if entry.Selected {
			return entry, true
		}
	}
	return ProxyEntry{}, false
}
