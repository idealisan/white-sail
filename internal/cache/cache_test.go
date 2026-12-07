package cache

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/idealisan/white-sail/internal/domain"
)

// testDir 在项目内 TMP/ 下生成唯一的缓存目录，不使用系统临时目录。
// 全部测试数据均为合成字节，不读取任何真实用户消息；
// 本包不解码 TL，raw 列原样存取（编解码覆盖在 internal/telegram 的 convert_test）。
func testDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "TMP", "cache-tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建测试目录失败: %v", err)
	}
	name := strings.ReplaceAll(t.Name(), "/", "_")
	return filepath.Join(dir, fmt.Sprintf("%s-%d", name, time.Now().UnixNano()))
}

func openTestStore(t *testing.T) (Store, string) {
	t.Helper()
	dir := testDir(t)
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New(%q) 失败: %v", dir, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, dir
}

// syntheticRaw 构造一条合成消息的缓存形态：元数据 + 假 TL 字节。
func syntheticRaw(chatID int64, id, date int, senderID int64, outgoing bool, kind string, payload string) domain.RawMessage {
	return domain.RawMessage{
		ChatID: chatID, ID: id, Date: int64(date), SenderID: senderID,
		Outgoing: outgoing, Kind: kind, Raw: []byte(payload),
	}
}

func TestSaveLoadRawPassthrough(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	msg := syntheticRaw(2001, 10, 200, 700001, true, "text", "fake-tl-payload-0001")

	if err := s.SaveMessages(ctx, msg); err != nil {
		t.Fatalf("SaveMessages 失败: %v", err)
	}
	got, ok, err := s.LoadMessage(ctx, 2001, 10)
	if err != nil || !ok {
		t.Fatalf("LoadMessage 未命中: ok=%v err=%v", ok, err)
	}
	if got.ID != msg.ID || got.ChatID != msg.ChatID || got.Date != msg.Date ||
		got.SenderID != msg.SenderID || got.Outgoing != msg.Outgoing || got.Kind != msg.Kind {
		t.Fatalf("元数据往返不一致: got %+v want %+v", got, msg)
	}
	// raw 原样透传：即使是"损坏"字节，cache 也不解码、不删除，只负责搬运。
	if !bytes.Equal(got.Raw, msg.Raw) {
		t.Fatalf("raw 应原样往返: got %d bytes want %d bytes", len(got.Raw), len(msg.Raw))
	}

	// 覆写为垃圾字节后仍原样返回（解码责任在 telegram 适配器）。
	corrupt := []byte{0xde, 0xad, 0xbe, 0xef}
	if _, err := s.(*sqliteStore).db.ExecContext(ctx,
		`UPDATE message SET raw = ? WHERE chat_id = ? AND id = ?`, corrupt, 2001, 10); err != nil {
		t.Fatalf("注入测试字节失败: %v", err)
	}
	got, ok, err = s.LoadMessage(ctx, 2001, 10)
	if err != nil || !ok {
		t.Fatalf("损坏字节仍应命中（cache 不解码）: ok=%v err=%v", ok, err)
	}
	if !bytes.Equal(got.Raw, corrupt) {
		t.Fatalf("损坏字节应原样返回: %v", got.Raw)
	}
}

func TestSaveMessagesRejectsEmptyRaw(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	bad := domain.RawMessage{ChatID: 1, ID: 1, Date: 1, Kind: "text"} // Raw 为空
	if err := s.SaveMessages(ctx, bad); err == nil {
		t.Fatal("Raw 为空应报错（缓存只收全保真消息）")
	}
	// 空切片是 no-op。
	if err := s.SaveMessages(ctx); err != nil {
		t.Fatalf("空切片应为 no-op: %v", err)
	}
}

func TestHistoryAscending(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	// 故意乱序写入，验证按 (Date, ID) 升序返回。
	msgs := []domain.RawMessage{
		syntheticRaw(3001, 30, 300, 1, false, "text", "third"),
		syntheticRaw(3001, 10, 100, 1, false, "text", "first"),
		syntheticRaw(3001, 20, 200, 1, true, "photo", "second"),
	}
	if err := s.SaveMessages(ctx, msgs...); err != nil {
		t.Fatalf("SaveMessages 失败: %v", err)
	}
	got, err := s.History(ctx, 3001, 10)
	if err != nil {
		t.Fatalf("History 失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("History 条数错误: got %d want 3", len(got))
	}
	for i, want := range []int{10, 20, 30} {
		if got[i].ID != want {
			t.Errorf("History 第 %d 条 id=%d want=%d", i, got[i].ID, want)
		}
	}
	before, err := s.LoadBefore(ctx, 3001, 30, 10)
	if err != nil {
		t.Fatalf("LoadBefore 失败: %v", err)
	}
	if len(before) != 2 || before[0].ID != 10 || before[1].ID != 20 {
		t.Errorf("LoadBefore 结果错误: len=%d", len(before))
	}
	after, err := s.LoadAfter(ctx, 3001, 10, 10)
	if err != nil {
		t.Fatalf("LoadAfter 失败: %v", err)
	}
	if len(after) != 2 || after[0].ID != 20 || after[1].ID != 30 {
		t.Errorf("LoadAfter 结果错误: len=%d", len(after))
	}
	last, err := s.LastMessage(ctx, 3001, 30)
	if err != nil || last == nil || last.ID != 30 {
		t.Errorf("LastMessage 未命中: last=%v err=%v", last, err)
	}
	if last != nil && string(last.Raw) != "third" {
		t.Errorf("LastMessage raw 错误: %q", last.Raw)
	}
	if lastNil, err := s.LastMessage(ctx, 3001, 0); err != nil || lastNil != nil {
		t.Errorf("id=0 应返回 nil,nil: %v %v", lastNil, err)
	}
}

func TestFileThresholdSplit(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	small := bytes.Repeat([]byte{0x41}, 15*1024) // 15 KB < 16 KB -> db
	large := bytes.Repeat([]byte{0x42}, 17*1024) // 17 KB >= 16 KB -> fs
	unknown := bytes.Repeat([]byte{0x43}, 1024)  // size=0 未知 -> fs

	cases := []struct {
		entry FileEntry
		data  []byte
	}{
		{FileEntry{ID: "photo:100:m", PeerID: 4001, Source: "photo", TelegramID: 100, SizeKind: "m", SizeBytes: int64(len(small))}, small},
		{FileEntry{ID: "photo:101:y", PeerID: 4001, Source: "photo", TelegramID: 101, SizeKind: "y", SizeBytes: int64(len(large))}, large},
		{FileEntry{ID: "document:102:s", PeerID: 4001, Source: "document", TelegramID: 102, SizeKind: "s", SizeBytes: 0}, unknown},
	}
	for _, tc := range cases {
		if err := s.SaveFile(ctx, tc.entry, tc.data); err != nil {
			t.Fatalf("SaveFile(%s) 失败: %v", tc.entry.ID, err)
		}
		got, ok, err := s.LoadFile(ctx, tc.entry.ID)
		if err != nil || !ok {
			t.Fatalf("LoadFile(%s) 未命中: ok=%v err=%v", tc.entry.ID, ok, err)
		}
		if !bytes.Equal(got, tc.data) {
			t.Errorf("LoadFile(%s) 内容不一致: got %d bytes want %d", tc.entry.ID, len(got), len(tc.data))
		}
	}
	var smallStorage, largeStorage, unknownStorage string
	db := s.(*sqliteStore).db
	if err := db.QueryRowContext(ctx, `SELECT storage FROM file WHERE id = ?`, "photo:100:m").Scan(&smallStorage); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT storage FROM file WHERE id = ?`, "photo:101:y").Scan(&largeStorage); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT storage FROM file WHERE id = ?`, "document:102:s").Scan(&unknownStorage); err != nil {
		t.Fatal(err)
	}
	if smallStorage != "db" || largeStorage != "fs" || unknownStorage != "fs" {
		t.Errorf("分流错误: 15KB=%s 17KB=%s unknown=%s", smallStorage, largeStorage, unknownStorage)
	}
	if _, err := os.Stat(filepath.Join(dir, "files", "photo", "101-y")); err != nil {
		t.Errorf("大文件应落盘: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "files", "document", "102-s")); err != nil {
		t.Errorf("未知大小文件应落盘: %v", err)
	}
}

func TestEvict(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	// 写入若干文件缓存，手工拉开 last_access 便于断言淘汰顺序。
	for i := 0; i < 4; i++ {
		entry := FileEntry{
			ID:         fmt.Sprintf("photo:%d:m", 5000+i),
			PeerID:     6001,
			Source:     "photo",
			TelegramID: int64(5000 + i),
			SizeKind:   "m",
			SizeBytes:  17 * 1024,
		}
		if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{byte(i)}, 17*1024)); err != nil {
			t.Fatalf("SaveFile 失败: %v", err)
		}
		if _, err := s.(*sqliteStore).db.ExecContext(ctx,
			`UPDATE file SET last_access = ? WHERE id = ?`, int64(1000+i), entry.ID); err != nil {
			t.Fatalf("调整 last_access 失败: %v", err)
		}
	}
	before, err := s.Size(ctx)
	if err != nil {
		t.Fatalf("Size 失败: %v", err)
	}
	// 上限设为当前体积的 50%，触发淘汰至 45%。
	limit := before / 2
	after, err := s.Evict(ctx, limit)
	if err != nil {
		t.Fatalf("Evict 失败: %v", err)
	}
	if after >= before {
		t.Errorf("Evict 后体积未下降: before=%d after=%d", before, after)
	}
	if after > int64(float64(limit)*0.9)+8192 {
		t.Errorf("Evict 后体积超过目标: after=%d limit=%d", after, limit)
	}
	var oldestExists int
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT count(*) FROM file WHERE id = ?`, "photo:5000:m").Scan(&oldestExists); err != nil {
		t.Fatal(err)
	}
	if oldestExists != 0 {
		t.Error("最久未访问的文件应被优先淘汰")
	}
	if _, err := os.Stat(filepath.Join(dir, "files", "photo", "5000-m")); !os.IsNotExist(err) {
		t.Errorf("淘汰 fs 文件时应同步删除磁盘文件: err=%v", err)
	}
}

func TestEntitiesRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	u := domain.RawUser{ID: 700001, Username: "synthetic_user", Raw: []byte("fake-user-tl")}
	if err := s.SaveUsers(ctx, u); err != nil {
		t.Fatalf("SaveUsers 失败: %v", err)
	}
	got, ok, err := s.FindUser(ctx, 700001)
	if err != nil || !ok {
		t.Fatalf("FindUser 未命中: ok=%v err=%v", ok, err)
	}
	if got.ID != u.ID || got.Username != u.Username || !bytes.Equal(got.Raw, u.Raw) {
		t.Errorf("用户往返不一致: got %+v", got)
	}
	if _, ok, err := s.FindUser(ctx, 999999); err != nil || ok {
		t.Errorf("未知用户应未命中: ok=%v err=%v", ok, err)
	}
	if err := s.SaveUsers(ctx, domain.RawUser{ID: 1, Username: "x"}); err == nil {
		t.Error("Raw 为空的用户应报错")
	}

	c := domain.RawChat{ID: 800001, Title: "Synthetic Chat", Raw: []byte("fake-chat-tl")}
	if err := s.SaveChats(ctx, c); err != nil {
		t.Fatalf("SaveChats 失败: %v", err)
	}
	gotChat, ok, err := s.FindChat(ctx, 800001)
	if err != nil || !ok {
		t.Fatalf("FindChat 未命中: ok=%v err=%v", ok, err)
	}
	if gotChat.ID != c.ID || gotChat.Title != c.Title || !bytes.Equal(gotChat.Raw, c.Raw) {
		t.Errorf("会话往返不一致: got %+v", gotChat)
	}
	if err := s.SaveChats(ctx, domain.RawChat{ID: 2}); err == nil {
		t.Error("Raw 为空的会话应报错")
	}
}
