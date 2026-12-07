// Package domain 是纯领域层：充血实体、值类型与本地设置。
//
// 约定（docs/035 v2 D1）：
//   - 不依赖 gotd/td；tg 原始类型只在 internal/telegram 适配器边界转换一次；
//   - 领域对象自带展示行为与不变量，app/ui 只消费领域类型与 view 投影；
//   - 缓存端口只传 RawMessage / RawUser / RawChat，TL 字节由适配器编解码。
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
