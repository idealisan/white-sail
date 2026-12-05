package store

import (
	"bytes"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
)

// testDBPath 在项目内 TMP/ 下生成唯一的测试库路径，不使用系统临时目录。
// 文件名带纳秒时间戳，每次测试运行都是全新库，因此无需删除旧文件。
func testDBPath(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "TMP", "store-tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建测试目录失败: %v", err)
	}
	name := strings.ReplaceAll(t.Name(), "/", "_")
	return filepath.Join(dir, fmt.Sprintf("%s-%d.db", name, time.Now().UnixNano()))
}

func openTestStore(t *testing.T) (Store, string) {
	t.Helper()
	path := testDBPath(t)
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q) 失败: %v", path, err)
	}
	return s, path
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	if _, err := Open("  "); err == nil {
		t.Fatal("Open 传入空路径应返回错误")
	}
	if !strings.Contains(buf.String(), "err=") {
		t.Fatalf("错误路径应记录带 err 字段的日志，实际日志: %s", buf.String())
	}
}

func TestLogsDoNotLeakCredentials(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s, _ := openTestStore(t)
	defer s.Close()
	secretID := int64(987654321012345)
	secretHash := "SECRET_HASH_SHOULD_NOT_APPEAR_IN_LOG"
	secretProxyUser := "SECRET_PROXY_USER_SHOULD_NOT_APPEAR_IN_LOG"
	secretProxyPass := "SECRET_PROXY_PASS_SHOULD_NOT_APPEAR_IN_LOG"
	if err := s.SaveSettings(domain.Settings{
		APIID: secretID, APIHash: secretHash,
		ProxyEnabled: true,
		ProxyList: []domain.ProxyEntry{{
			ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808",
			User: secretProxyUser, Pass: secretProxyPass, Selected: true,
		}},
	}); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	if _, err := s.Settings(); err != nil {
		t.Fatalf("读取设置失败: %v", err)
	}
	output := buf.String()
	for _, secret := range []string{secretHash, fmt.Sprint(secretID), secretProxyUser, secretProxyPass} {
		if strings.Contains(output, secret) {
			t.Fatalf("日志中泄露了凭据 %q: %s", secret, output)
		}
	}
	if !strings.Contains(output, "duration_ms=") {
		t.Fatalf("日志缺少耗时字段: %s", output)
	}
	if !strings.Contains(output, "action=store.SaveSettings") {
		t.Fatalf("日志缺少 action 字段: %s", output)
	}
}

func TestSchemaCreatesTablesAndIndexes(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()

	rows, err := s.(*sqliteStore).db.Query(`SELECT name FROM sqlite_master WHERE type IN ('table','index')`)
	if err != nil {
		t.Fatalf("查询 sqlite_master 失败: %v", err)
	}
	defer rows.Close()
	found := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("扫描 schema 失败: %v", err)
		}
		found[name] = true
	}
	for _, name := range []string{"chats", "state", "drafts", "outbox",
		"idx_chats_sort_key", "idx_outbox_chat"} {
		if !found[name] {
			t.Errorf("缺少表或索引 %q", name)
		}
	}
	// docs/026 AC-C4：主库不含任何消息历史；用户 / 群实体也已迁往缓存库。
	for _, name := range []string{"messages", "idx_messages_chat_date", "users"} {
		if found[name] {
			t.Errorf("主库不应包含缓存表 %q", name)
		}
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s, path := openTestStore(t)

	got, err := s.Settings()
	if err != nil {
		t.Fatalf("读取默认设置失败: %v", err)
	}
	if got.Theme != "light" || !got.NotificationsEnabled || got.APIID != 0 || got.APIHash != "" {
		t.Fatalf("默认设置不符合预期: %+v", got)
	}

	want := domain.Settings{
		Theme:                "dark",
		NotificationsEnabled: false,
		APIID:                123456,
		APIHash:              "0123456789abcdef",
		ProxyList:            []domain.ProxyEntry{},
		CacheLimitBytes:      domain.CacheDefaultLimitBytes,
	}
	if err := s.SaveSettings(want); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	got, err = s.Settings()
	if err != nil {
		t.Fatalf("重新读取设置失败: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("设置往返不一致: got %+v, want %+v", got, want)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}

	// 重新打开验证设置持久化到 SQLite 文件，而不是内存或配置文件。
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	defer s2.Close()
	got, err = s2.Settings()
	if err != nil {
		t.Fatalf("重新打开后读取设置失败: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("重新打开后设置不一致: got %+v, want %+v", got, want)
	}
}

func TestProxySettingsRoundTrip(t *testing.T) {
	s, path := openTestStore(t)

	got, err := s.Settings()
	if err != nil {
		t.Fatalf("读取默认代理设置失败: %v", err)
	}
	if got.ProxyEnabled || len(got.ProxyList) != 0 {
		t.Fatalf("默认代理设置不符合预期: %+v", got)
	}

	want := domain.Settings{
		Theme:                "dark",
		NotificationsEnabled: true,
		APIID:                42,
		APIHash:              "hash",
		ProxyEnabled:         true,
		ProxyList: []domain.ProxyEntry{
			{ID: "p1", Type: "socks5", Addr: "127.0.0.1", Port: "10808", User: "u1", Pass: "secret1", Selected: true},
			{ID: "p2", Type: "http", Addr: "proxy.example.com", Port: "8080", Selected: false},
		},
		CacheLimitBytes: domain.CacheMaxLimitBytes,
	}
	if err := s.SaveSettings(want); err != nil {
		t.Fatalf("保存代理设置失败: %v", err)
	}
	got, err = s.Settings()
	if err != nil {
		t.Fatalf("读取代理设置失败: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("代理设置往返不一致: got %+v, want %+v", got, want)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	defer s2.Close()
	got, err = s2.Settings()
	if err != nil {
		t.Fatalf("重新打开后读取代理设置失败: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("重新打开后代理设置不一致: got %+v, want %+v", got, want)
	}

	updated := want
	updated.ProxyEnabled = false
	updated.ProxyList = updated.ProxyList[:1]
	updated.ProxyList[0].Selected = false
	updated.ProxyList[0].Pass = ""
	if err := s2.SaveSettings(updated); err != nil {
		t.Fatalf("更新代理设置失败: %v", err)
	}
	got, err = s2.Settings()
	if err != nil {
		t.Fatalf("更新后读取代理设置失败: %v", err)
	}
	if !reflect.DeepEqual(got, updated) {
		t.Fatalf("代理设置更新不一致: got %+v, want %+v", got, updated)
	}
}

func TestChatsRoundTripAndOrdering(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()

	chats, err := s.Chats()
	if err != nil {
		t.Fatalf("读取空会话列表失败: %v", err)
	}
	if len(chats) != 0 {
		t.Fatalf("新库应无会话，实际 %d 条", len(chats))
	}

	seed := []ChatRecord{
		{ID: 1, Type: "private", Title: "Alice", UnreadCount: 2, SortKey: 100},
		{ID: 2, Type: "group", Title: "Group", Pinned: true, SortKey: 300},
		{ID: 3, Type: "channel", Title: "News", Muted: true, SortKey: 200},
	}
	if err := s.SaveChats(seed); err != nil {
		t.Fatalf("保存会话失败: %v", err)
	}
	chats, err = s.Chats()
	if err != nil {
		t.Fatalf("读取会话失败: %v", err)
	}
	if len(chats) != 3 {
		t.Fatalf("会话数量应为 3，实际 %d", len(chats))
	}
	// 按 sort_key 降序：Group(300), News(200), Alice(100)。
	for i, wantID := range []int64{2, 3, 1} {
		if chats[i].ID != wantID {
			t.Errorf("第 %d 个会话 ID = %d，期望 %d", i, chats[i].ID, wantID)
		}
	}
	if chats[0].Type != "group" || !chats[0].Pinned {
		t.Errorf("会话字段往返丢失: %+v", chats[0])
	}
	if !chats[1].Muted {
		t.Errorf("Muted 字段往返丢失: %+v", chats[1])
	}

	// upsert：同一 id 更新字段，不应新增行。
	updated := ChatRecord{ID: 1, Type: "private", Title: "Alice Renamed",
		LastMessageID: 42, UnreadCount: 0, Pinned: true, SortKey: 400}
	if err := s.SaveChats([]ChatRecord{updated}); err != nil {
		t.Fatalf("更新会话失败: %v", err)
	}
	chats, err = s.Chats()
	if err != nil {
		t.Fatalf("更新后读取会话失败: %v", err)
	}
	if len(chats) != 3 {
		t.Fatalf("upsert 后会话数量应为 3，实际 %d", len(chats))
	}
	if chats[0] != updated {
		t.Fatalf("upsert 结果不符: got %+v, want %+v", chats[0], updated)
	}
}

// TestCacheLimitPersist 验证缓存上限写入 state 表并在重启后读回（AC-C8）；
// 未设置时回落到默认 500 MB，越界值收敛到合法范围。
func TestCacheLimitPersist(t *testing.T) {
	s, path := openTestStore(t)
	got, err := s.Settings()
	if err != nil {
		t.Fatalf("读取默认设置失败: %v", err)
	}
	if got.CacheLimitBytes != 0 || got.CacheLimit() != domain.CacheDefaultLimitBytes {
		t.Fatalf("默认缓存上限应为 500 MB: raw=%d effective=%d", got.CacheLimitBytes, got.CacheLimit())
	}
	want := domain.Settings{Theme: "light", NotificationsEnabled: true,
		ProxyList: []domain.ProxyEntry{}, CacheLimitBytes: 1024 << 20}
	if err := s.SaveSettings(want); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	defer s2.Close()
	got, err = s2.Settings()
	if err != nil {
		t.Fatalf("重新读取设置失败: %v", err)
	}
	if got.CacheLimit() != 1024<<20 {
		t.Fatalf("缓存上限未持久化: got=%d", got.CacheLimit())
	}
	// 越界值收敛。
	if v := (domain.Settings{CacheLimitBytes: 1 << 20}).CacheLimit(); v != domain.CacheMinLimitBytes {
		t.Errorf("低于下限应收敛到 100 MB: %d", v)
	}
	if v := (domain.Settings{CacheLimitBytes: 99 << 30}).CacheLimit(); v != domain.CacheMaxLimitBytes {
		t.Errorf("高于上限应收敛到 5 GB: %d", v)
	}
}

// TestLegacyCacheTablesDropped 旧库升级：messages / users 表被删除，设置不丢（docs/026 §11）。
func TestLegacyCacheTablesDropped(t *testing.T) {
	_, path := openTestStore(t)
	// 用通道外的 sqlite 打开旧库结构模拟旧版本：建 messages / users 表并写值。
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开旧库失败: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS messages (id INTEGER PRIMARY KEY, text TEXT)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_chat_date ON messages(id)`,
		`CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, first_name TEXT)`,
		`INSERT INTO messages(id, text) VALUES(1, 'legacy')`,
		`INSERT INTO state(key, value) VALUES('theme', 'dark') ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("准备旧库结构失败: %v", err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("升级打开失败: %v", err)
	}
	defer s2.Close()
	found := make(map[string]bool)
	rows, err := s2.(*sqliteStore).db.Query(`SELECT name FROM sqlite_master WHERE type IN ('table','index')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		found[name] = true
	}
	rows.Close()
	for _, name := range []string{"messages", "idx_messages_chat_date", "users"} {
		if found[name] {
			t.Errorf("升级后旧缓存表 %q 应被删除", name)
		}
	}
	got, err := s2.Settings()
	if err != nil {
		t.Fatalf("升级后读取设置失败: %v", err)
	}
	if got.Theme != "dark" {
		t.Errorf("升级不应丢设置: theme=%q", got.Theme)
	}
}
