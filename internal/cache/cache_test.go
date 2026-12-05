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

	"github.com/gotd/td/tg"
)

// testDir 在项目内 TMP/ 下生成唯一的缓存目录，不使用系统临时目录。
// 全部测试数据均为合成数据，不读取任何真实用户消息。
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

// syntheticText 构造一条纯文本合成消息（全部字段为假数据）。
func syntheticText(chatID int64, id, date int, text string) *tg.Message {
	m := &tg.Message{ID: id, Date: date, Message: text, PeerID: &tg.PeerChat{ChatID: chatID}}
	m.SetFromID(&tg.PeerUser{UserID: 700001})
	return m
}

// syntheticPhoto 构造一条带图片媒体（含尺寸列表）的合成消息。
func syntheticPhoto(chatID int64, id, date int) *tg.Message {
	photo := &tg.Photo{
		ID:            900001,
		AccessHash:    123456,
		FileReference: []byte{1, 2, 3},
		Date:          date,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 8000},
			&tg.PhotoSize{Type: "y", W: 1280, H: 960, Size: 40000},
		},
		DCID: 2,
	}
	media := &tg.MessageMediaPhoto{}
	media.SetPhoto(photo)
	m := &tg.Message{ID: id, Date: date, Message: "synthetic photo", PeerID: &tg.PeerChat{ChatID: chatID}}
	m.SetMedia(media)
	return m
}

// syntheticVoice 构造一条带语音消息的合成消息。
func syntheticVoice(chatID int64, id, date int) *tg.Message {
	doc := &tg.Document{
		ID:            800001,
		AccessHash:    654321,
		FileReference: []byte{4, 5},
		Date:          date,
		MimeType:      "audio/ogg",
		Size:          12000,
		DCID:          2,
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeAudio{Voice: true, Duration: 7},
		},
	}
	media := &tg.MessageMediaDocument{Voice: true}
	media.SetDocument(doc)
	m := &tg.Message{ID: id, Date: date, Message: "", PeerID: &tg.PeerChat{ChatID: chatID}}
	m.SetMedia(media)
	m.SetOut(true)
	return m
}

func TestTLRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		msg  *tg.Message
	}{
		{"text", syntheticText(1001, 1, 100, "synthetic text message")},
		{"photo", syntheticPhoto(1001, 2, 101)},
		{"voice", syntheticVoice(1001, 3, 102)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := EncodeMessage(tc.msg)
			if err != nil {
				t.Fatalf("EncodeMessage 失败: %v", err)
			}
			got, err := DecodeMessage(raw)
			if err != nil {
				t.Fatalf("DecodeMessage 失败: %v", err)
			}
			if got.ID != tc.msg.ID || got.Date != tc.msg.Date || got.Message != tc.msg.Message {
				t.Fatalf("TL 往返字段不一致: got id=%d date=%d text=%q; want id=%d date=%d text=%q",
					got.ID, got.Date, got.Message, tc.msg.ID, tc.msg.Date, tc.msg.Message)
			}
			if got.Out != tc.msg.Out {
				t.Errorf("Out 不一致: got %v want %v", got.Out, tc.msg.Out)
			}
			// 再编码一次，断言二进制完全一致（无损）。
			raw2, err := EncodeMessage(got)
			if err != nil {
				t.Fatalf("二次编码失败: %v", err)
			}
			if !bytes.Equal(raw, raw2) {
				t.Errorf("TL 往返后有损: raw=%d bytes, raw2=%d bytes", len(raw), len(raw2))
			}
		})
	}
}

func TestSaveLoadAndCorruptMessage(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	msg := syntheticText(2001, 10, 200, "corruption test synthetic only")

	if err := s.SaveMessages(ctx, msg); err != nil {
		t.Fatalf("SaveMessages 失败: %v", err)
	}
	got, ok, err := s.LoadMessage(ctx, 2001, 10)
	if err != nil || !ok {
		t.Fatalf("LoadMessage 未命中: ok=%v err=%v", ok, err)
	}
	if got.Message != msg.Message || got.ID != msg.ID {
		t.Fatalf("LoadMessage 内容不一致: id=%d", got.ID)
	}

	// 注入坏字节：解码失败应删除该行并视为未命中。
	raw, err := EncodeMessage(msg)
	if err != nil {
		t.Fatalf("EncodeMessage 失败: %v", err)
	}
	// 覆写 TL 构造器 ID 为一个不存在的 ID，确保 tg.Message.Decode 必定报错。
	corrupt := append([]byte(nil), raw...)
	if len(corrupt) < 4 {
		t.Fatalf("编码结果过短: %d", len(corrupt))
	}
	corrupt[0] = 0xde
	corrupt[1] = 0xad
	corrupt[2] = 0xbe
	corrupt[3] = 0xef
	if _, err := s.(*sqliteStore).db.ExecContext(ctx,
		`UPDATE message SET raw = ? WHERE chat_id = ? AND id = ?`, corrupt, 2001, 10); err != nil {
		t.Fatalf("注入损坏字节失败: %v", err)
	}
	got, ok, err = s.LoadMessage(ctx, 2001, 10)
	if err != nil {
		t.Fatalf("损坏数据应视为未命中而非报错: %v", err)
	}
	if ok || got != nil {
		t.Fatalf("损坏数据应视为未命中, got=%v ok=%v", got, ok)
	}
	var count int
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT count(*) FROM message WHERE chat_id = ? AND id = ?`, 2001, 10).Scan(&count); err != nil {
		t.Fatalf("查询损坏行失败: %v", err)
	}
	if count != 0 {
		t.Errorf("损坏行应被自动删除, count=%d", count)
	}
}

func TestHistoryAscending(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	// 故意乱序写入，验证按 (Date, ID) 升序返回。
	msgs := []*tg.Message{
		syntheticText(3001, 30, 300, "third"),
		syntheticText(3001, 10, 100, "first"),
		syntheticText(3001, 20, 200, "second"),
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
	u := &tg.User{ID: 700001, FirstName: "Synthetic", Username: "synthetic_user"}
	if err := s.SaveUsers(ctx, u); err != nil {
		t.Fatalf("SaveUsers 失败: %v", err)
	}
	got, ok, err := s.FindUser(ctx, 700001)
	if err != nil || !ok {
		t.Fatalf("FindUser 未命中: ok=%v err=%v", ok, err)
	}
	if got.ID != u.ID || got.Username != u.Username {
		t.Errorf("用户往返不一致: got id=%d username=%q", got.ID, got.Username)
	}

	c := &tg.Chat{ID: 800001, Title: "Synthetic Chat"}
	if err := s.SaveChats(ctx, c); err != nil {
		t.Fatalf("SaveChats 失败: %v", err)
	}
	gotChat, ok, err := s.FindChat(ctx, 800001)
	if err != nil || !ok {
		t.Fatalf("FindChat 未命中: ok=%v err=%v", ok, err)
	}
	decoded, ok := gotChat.(*tg.Chat)
	if !ok || decoded.ID != c.ID || decoded.Title != c.Title {
		t.Errorf("会话往返不一致: got=%T", gotChat)
	}
}

// TestSaveFileRechecksActualSize 声明的大小与实际不符时，以实际大小复核分流：
// 声明 8 KB、实际 17 KB 必须落盘而不是写进库（AC-C6 的「元数据说谎」防护）。
func TestSaveFileRechecksActualSize(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	data := bytes.Repeat([]byte{0x5A}, 17*1024)
	entry := FileEntry{ID: "photo:200:m", Source: "photo", TelegramID: 200, SizeKind: "m", SizeBytes: 8 * 1024}
	if err := s.SaveFile(ctx, entry, data); err != nil {
		t.Fatalf("SaveFile 失败: %v", err)
	}
	var storage string
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT storage FROM file WHERE id = ?`, entry.ID).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if storage != "fs" {
		t.Errorf("实际 17 KB 应落盘，实际存储=%s", storage)
	}
	if _, err := os.Stat(filepath.Join(dir, "files", "photo", "200-m")); err != nil {
		t.Errorf("应落盘到 files/photo/200-m: %v", err)
	}
	// 声明 20 KB、实际 1 KB 时仍按声明落盘，避免下次读时被当成小文件。
	small := bytes.Repeat([]byte{0x11}, 1024)
	entry2 := FileEntry{ID: "photo:201:m", Source: "photo", TelegramID: 201, SizeKind: "m", SizeBytes: 20 * 1024}
	if err := s.SaveFile(ctx, entry2, small); err != nil {
		t.Fatalf("SaveFile 失败: %v", err)
	}
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT storage FROM file WHERE id = ?`, entry2.ID).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if storage != "fs" {
		t.Errorf("声明 20 KB 应落盘，实际存储=%s", storage)
	}
}

// TestFileAtomicWriteNoTempLeft 原子写后目标路径可用，且目录里不残留临时文件。
func TestFileAtomicWriteNoTempLeft(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	entry := FileEntry{ID: "photo:202:y", Source: "photo", TelegramID: 202, SizeKind: "y", SizeBytes: 20 * 1024}
	if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{1}, 20*1024)); err != nil {
		t.Fatalf("SaveFile 失败: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "files", "photo"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".cache-") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

// TestLoadFileDropsMissing fs 文件被外部删除时，索引应一并清理并回退未命中。
func TestLoadFileDropsMissing(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	entry := FileEntry{ID: "photo:203:m", Source: "photo", TelegramID: 203, SizeKind: "m", SizeBytes: 20 * 1024}
	if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{2}, 20*1024)); err != nil {
		t.Fatalf("SaveFile 失败: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "files", "photo", "203-m")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadFile(ctx, entry.ID); err != nil || ok {
		t.Fatalf("文件缺失时应视为未命中: ok=%v err=%v", ok, err)
	}
	var count int
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT count(*) FROM file WHERE id = ?`, entry.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("失效文件索引应被删除")
	}
}

// TestOverLimitAndClear 验证超过上限判定与「清理缓存」（AC-C7 / §10）。
func TestOverLimitAndClear(t *testing.T) {
	s, dir := openTestStore(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		entry := FileEntry{
			ID: fmt.Sprintf("photo:%d:m", 3000+i), PeerID: 9001, Source: "photo",
			TelegramID: int64(3000 + i), SizeKind: "m", SizeBytes: 20 * 1024,
		}
		if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{byte(i)}, 20*1024)); err != nil {
			t.Fatalf("SaveFile 失败: %v", err)
		}
	}
	if err := s.SaveMessages(ctx, syntheticText(9001, 1, 1700000000, "synthetic")); err != nil {
		t.Fatalf("SaveMessages 失败: %v", err)
	}
	size, err := s.Size(ctx)
	if err != nil {
		t.Fatalf("Size 失败: %v", err)
	}
	over, err := s.OverLimit(ctx, size/2)
	if err != nil || !over {
		t.Fatalf("应判定超限: over=%v err=%v", over, err)
	}
	if over, _ := s.OverLimit(ctx, size*2); over {
		t.Error("未超限时不应判定超限")
	}
	if err := s.Clear(ctx); err != nil {
		t.Fatalf("Clear 失败: %v", err)
	}
	for _, id := range []string{"photo:3000:m", "photo:3001:m", "photo:3002:m"} {
		if _, ok, _ := s.LoadFile(ctx, id); ok {
			t.Errorf("Clear 后 %s 仍可读取", id)
		}
	}
	if _, ok, _ := s.LoadMessage(ctx, 9001, 1); ok {
		t.Error("Clear 后消息仍可读取")
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "files")); err != nil || len(entries) != 0 {
		t.Errorf("Clear 后 files/ 应为空: count=%d err=%v", len(entries), err)
	}
	after, err := s.Size(ctx)
	if err != nil {
		t.Fatalf("Clear 后 Size 失败: %v", err)
	}
	if after >= size {
		t.Errorf("Clear 后体积应下降: before=%d after=%d", size, after)
	}
}

// TestChannelAndFullEntities 验证 channel / user_full / chat_full / channel_full
// 往返（docs/026 §4.2 AC-C2）。
func TestChannelAndFullEntities(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	ch := &tg.Channel{ID: 600001, Title: "Synthetic Channel", Photo: &tg.ChatPhotoEmpty{}}
	if err := s.SaveChannels(ctx, ch); err != nil {
		t.Fatalf("SaveChannels: %v", err)
	}
	got, ok, err := s.FindChannel(ctx, 600001)
	if err != nil || !ok || got.Title != ch.Title {
		t.Fatalf("FindChannel: ok=%v err=%v", ok, err)
	}
	// 普通群不是频道：FindChannel 未命中，FindChat 命中。
	chat := &tg.Chat{ID: 600002, Title: "Synthetic Group", Photo: &tg.ChatPhotoEmpty{}}
	if err := s.SaveChats(ctx, chat); err != nil {
		t.Fatalf("SaveChats: %v", err)
	}
	if _, ok, _ := s.FindChannel(ctx, 600002); ok {
		t.Error("普通群不应被 FindChannel 命中")
	}

	uf := &tg.UserFull{About: "synthetic about", Settings: tg.PeerSettings{}}
	if err := s.SaveUserFull(ctx, 700001, uf); err != nil {
		t.Fatalf("SaveUserFull: %v", err)
	}
	gotUF, ok, err := s.FindUserFull(ctx, 700001)
	if err != nil || !ok || gotUF.About != uf.About {
		t.Fatalf("FindUserFull: ok=%v err=%v about=%q", ok, err, gotUF.About)
	}
	cf := &tg.ChannelFull{ID: 600001, About: "channel about", ChatPhoto: &tg.PhotoEmpty{}}
	if err := s.SaveChannelFull(ctx, 600001, cf); err != nil {
		t.Fatalf("SaveChannelFull: %v", err)
	}
	gotCF, ok, err := s.FindChannelFull(ctx, 600001)
	if err != nil || !ok || gotCF.About != cf.About {
		t.Fatalf("FindChannelFull: ok=%v err=%v", ok, err)
	}
	if _, ok, _ := s.FindUserFull(ctx, 123456789); ok {
		t.Error("不存在的用户不应命中")
	}
}

// TestCorruptFullEntityDropped 损坏的 *_full 数据应被删除并回退未命中。
func TestCorruptFullEntityDropped(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	if err := s.SaveUserFull(ctx, 700002, &tg.UserFull{About: "x", Settings: tg.PeerSettings{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.(*sqliteStore).db.ExecContext(ctx,
		`UPDATE user_full SET raw = x'0102030405' WHERE id = ?`, 700002); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.FindUserFull(ctx, 700002); err != nil || ok {
		t.Fatalf("损坏数据应视为未命中: ok=%v err=%v", ok, err)
	}
	var count int
	if err := s.(*sqliteStore).db.QueryRowContext(ctx,
		`SELECT count(*) FROM user_full WHERE id = ?`, 700002).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("损坏的全量实体应被删除")
	}
}

// TestStartupMaintenanceRepairsStaleTotal 记录体积偏小时，启动维护要用真实体积
// 复核并在超限时淘汰（2026-12-05：只信 meta 估算会把超限库当正常，之后每次
// 写入都淘汰一批，头像 / 缩略图像是每次都丢）。
func TestStartupMaintenanceRepairsStaleTotal(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		entry := FileEntry{ID: fmt.Sprintf("photo:%d:x", 8000+i), Source: "photo",
			TelegramID: int64(8000 + i), SizeKind: "x", SizeBytes: 200 * 1024}
		if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{2}, 200*1024)); err != nil {
			t.Fatal(err)
		}
	}
	// 伪造一个远小于真实体积的记录值。
	if err := s.(*sqliteStore).setMeta("total_bytes", 1); err != nil {
		t.Fatal(err)
	}
	before, err := s.Size(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartupMaintenance(ctx, before/3); err != nil {
		t.Fatalf("StartupMaintenance: %v", err)
	}
	// 维护后记录值应被真实体积刷新，而不是继续沿用脏值。
	recorded, ok := s.(*sqliteStore).metaInt("total_bytes")
	if !ok {
		t.Fatal("缺少 total_bytes")
	}
	actual, err := s.Size(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if recorded != actual {
		t.Fatalf("total_bytes 应刷新为真实体积: recorded=%d actual=%d", recorded, actual)
	}
	if actual >= before {
		t.Fatalf("超限时应淘汰: before=%d actual=%d", before, actual)
	}
}

// TestReclaimShrinksDatabase DELETE 后页面不降，Reclaim（VACUUM）应让库体积回落，
// 否则淘汰后体积永远高于上限，每次写入都会再淘汰一批。
func TestReclaimShrinksDatabase(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	for i := 0; i < 8; i++ {
		entry := FileEntry{ID: fmt.Sprintf("photo:%d:z", 9000+i), Source: "photo",
			TelegramID: int64(9000 + i), SizeKind: "z", SizeBytes: 256 * 1024}
		if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{3}, 256*1024)); err != nil {
			t.Fatal(err)
		}
	}
	full, err := s.Size(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Reclaim(ctx); err != nil {
		t.Fatalf("Reclaim: %v", err)
	}
	after, err := s.Size(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after >= full/2 {
		t.Fatalf("回收后库体积应明显下降: full=%d after=%d", full, after)
	}
	if recorded, ok := s.(*sqliteStore).metaInt("total_bytes"); !ok || recorded != after {
		t.Fatalf("回收后 total_bytes 应更新: recorded=%d after=%d", recorded, after)
	}
}

// TestStartupMaintenance 超限时启动维护淘汰到上限以下（AC-C7）。
func TestStartupMaintenance(t *testing.T) {
	s, _ := openTestStore(t)
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		entry := FileEntry{ID: fmt.Sprintf("photo:%d:y", 7000+i), Source: "photo",
			TelegramID: int64(7000 + i), SizeKind: "y", SizeBytes: 200 * 1024}
		if err := s.SaveFile(ctx, entry, bytes.Repeat([]byte{1}, 200*1024)); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.Size(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 上限设得很小：启动维护必须把体积压到上限以下。
	after, err := s.StartupMaintenance(ctx, before/3)
	if err != nil {
		t.Fatalf("StartupMaintenance: %v", err)
	}
	if after >= before {
		t.Fatalf("启动维护后体积应下降: before=%d after=%d", before, after)
	}
	// 维护后 meta.total_bytes 应被记录，供下次启动直接判断。
	if _, ok := s.(*sqliteStore).metaInt("total_bytes"); !ok {
		t.Error("应记录 total_bytes")
	}
}
