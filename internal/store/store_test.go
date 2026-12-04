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
	for _, name := range []string{"users", "chats", "messages", "state", "idx_chats_sort_key", "idx_messages_chat_date"} {
		if !found[name] {
			t.Errorf("缺少表或索引 %q", name)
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

	seed := []domain.Chat{
		{ID: 1, Type: domain.ChatPrivate, Title: "Alice", UnreadCount: 2, SortKey: 100},
		{ID: 2, Type: domain.ChatGroup, Title: "Group", Pinned: true, SortKey: 300},
		{ID: 3, Type: domain.ChatChannel, Title: "News", Muted: true, SortKey: 200},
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
	if chats[0].Type != domain.ChatGroup || !chats[0].Pinned {
		t.Errorf("会话字段往返丢失: %+v", chats[0])
	}
	if !chats[1].Muted {
		t.Errorf("Muted 字段往返丢失: %+v", chats[1])
	}

	// upsert：同一 id 更新字段，不应新增行。
	updated := domain.Chat{ID: 1, Type: domain.ChatPrivate, Title: "Alice Renamed",
		LastMessageID: 42, UnreadCount: 0, Pinned: true, SortKey: 400}
	if err := s.SaveChats([]domain.Chat{updated}); err != nil {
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

func TestMessagesPaginationAndUpsert(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()

	seed := []domain.Message{
		{ID: 1, ChatID: 10, SenderID: 2, Text: "oldest", Date: 100, Status: domain.MessageRead},
		{ID: 2, ChatID: 10, SenderID: 2, Text: "middle", Date: 200, Status: domain.MessageSent},
		{ID: 3, ChatID: 10, SenderID: 1, Text: "newest", Date: 300, Outgoing: true, Status: domain.MessageSent},
		{ID: 4, ChatID: 20, SenderID: 2, Text: "other chat", Date: 400, Status: domain.MessageSending},
	}
	if err := s.SaveMessages(seed); err != nil {
		t.Fatalf("保存消息失败: %v", err)
	}

	// before=0 取最新一页，按时间升序返回。
	page, err := s.Messages(10, 0, 2)
	if err != nil {
		t.Fatalf("读取最新消息失败: %v", err)
	}
	if len(page) != 2 || page[0].ID != 2 || page[1].ID != 3 {
		t.Fatalf("最新一页不符: %+v", page)
	}
	if !page[1].Outgoing || page[1].Status != domain.MessageSent || page[1].SenderID != 1 {
		t.Errorf("消息字段往返丢失: %+v", page[1])
	}

	// before=300 只取更早的消息。
	older, err := s.Messages(10, 300, 10)
	if err != nil {
		t.Fatalf("按游标读取消息失败: %v", err)
	}
	if len(older) != 2 || older[0].ID != 1 || older[1].ID != 2 {
		t.Fatalf("游标分页结果不符: %+v", older)
	}

	// 会话隔离。
	other, err := s.Messages(20, 0, 10)
	if err != nil {
		t.Fatalf("读取其他会话消息失败: %v", err)
	}
	if len(other) != 1 || other[0].Text != "other chat" {
		t.Fatalf("会话隔离失败: %+v", other)
	}

	// limit <= 0 使用默认页大小。
	all, err := s.Messages(10, 0, 0)
	if err != nil {
		t.Fatalf("默认页大小读取失败: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("默认页大小应返回全部 3 条，实际 %d", len(all))
	}

	// upsert：相同 (chat_id, id) 更新内容，不新增行。
	replacement := domain.Message{ID: 2, ChatID: 10, SenderID: 9, Text: "edited", Date: 250,
		Outgoing: true, Status: domain.MessageFailed}
	if err := s.SaveMessages([]domain.Message{replacement}); err != nil {
		t.Fatalf("更新消息失败: %v", err)
	}
	all, err = s.Messages(10, 0, 0)
	if err != nil {
		t.Fatalf("更新后读取消息失败: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("upsert 后消息数应为 3，实际 %d", len(all))
	}
	if all[1] != replacement {
		t.Fatalf("upsert 结果不符: got %+v, want %+v", all[1], replacement)
	}
}

// TestMessagesIDPaginationAndMediaRoundTrip 覆盖按 ID 双向分页（REQ-01）
// 与 Kind / Media 持久化（REQ-03）。
func TestMessagesIDPaginationAndMediaRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()

	seed := []domain.Message{
		{ID: 1, ChatID: 10, Date: 100, Text: "m1", Kind: domain.MessageKindText},
		{ID: 2, ChatID: 10, Date: 200, Text: "", Kind: domain.MessageKindPhoto,
			Media: &domain.MessageMedia{Width: 320, Height: 240, ThumbHint: "320×240"}},
		{ID: 3, ChatID: 10, Date: 300, Text: "", Kind: domain.MessageKindVoice,
			Media: &domain.MessageMedia{DurationSec: 7, MimeType: "audio/ogg"}},
		{ID: 4, ChatID: 10, Date: 400, Text: "m4", Kind: domain.MessageKindText},
		{ID: 5, ChatID: 10, Date: 500, Text: "m5", Kind: domain.MessageKindText},
	}
	if err := s.SaveMessages(seed); err != nil {
		t.Fatalf("保存消息失败: %v", err)
	}

	before, err := s.MessagesBefore(10, 4, 2)
	if err != nil {
		t.Fatalf("MessagesBefore 失败: %v", err)
	}
	if len(before) != 2 || before[0].ID != 2 || before[1].ID != 3 {
		t.Fatalf("向前分页结果不符: %+v", before)
	}
	if before[0].Kind != domain.MessageKindPhoto || before[0].Media == nil ||
		before[0].Media.Width != 320 || before[0].Media.ThumbHint != "320×240" {
		t.Fatalf("媒体元数据往返丢失: %+v media=%+v", before[0], before[0].Media)
	}

	after, err := s.MessagesAfter(10, 3, 2)
	if err != nil {
		t.Fatalf("MessagesAfter 失败: %v", err)
	}
	if len(after) != 2 || after[0].ID != 4 || after[1].ID != 5 {
		t.Fatalf("向后分页结果不符: %+v", after)
	}

	all, err := s.Messages(10, 0, 10)
	if err != nil {
		t.Fatalf("读取全部消息失败: %v", err)
	}
	if len(all) != 5 || all[2].Kind != domain.MessageKindVoice ||
		all[2].Media == nil || all[2].Media.DurationSec != 7 {
		t.Fatalf("Voice 元数据往返丢失: %+v media=%+v", all[2], all[2].Media)
	}
}

// TestOpenMigratesLegacyMessageColumns 旧库没有 kind / media_json 列，
// Open 应自动补列且不破坏已有消息（REQ-03 兼容性）。
func TestOpenMigratesLegacyMessageColumns(t *testing.T) {
	path := testDBPath(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开旧库失败: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE messages (
		id INTEGER NOT NULL,
		chat_id INTEGER NOT NULL,
		sender_id INTEGER NOT NULL DEFAULT 0,
		text TEXT NOT NULL DEFAULT '',
		date INTEGER NOT NULL DEFAULT 0,
		outgoing INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (chat_id, id)
	)`); err != nil {
		t.Fatalf("创建旧表失败: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO messages(id, chat_id, sender_id, text, date, outgoing, status)
		VALUES(1, 7, 1, 'legacy', 100, 0, 'read')`); err != nil {
		t.Fatalf("写入旧消息失败: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭旧库失败: %v", err)
	}

	s, err := Open(path)
	if err != nil {
		t.Fatalf("迁移旧库失败: %v", err)
	}
	defer s.Close()

	msgs, err := s.Messages(7, 0, 10)
	if err != nil {
		t.Fatalf("迁移后读取消息失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Text != "legacy" || msgs[0].Kind != "" || msgs[0].Media != nil {
		t.Fatalf("旧消息迁移结果不符: %+v", msgs)
	}
}
