package store

import "testing"

// TestDraftsRoundTrip 草稿写入、读取与空文本删除（docs/026 §3）。
func TestDraftsRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()
	if err := s.SaveDraft(11, "第一稿", 1000); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	if err := s.SaveDraft(22, "另一个会话", 2000); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	// 同一会话覆盖，只保留一条。
	if err := s.SaveDraft(11, "第二稿", 3000); err != nil {
		t.Fatalf("SaveDraft: %v", err)
	}
	drafts, err := s.Drafts()
	if err != nil {
		t.Fatalf("Drafts: %v", err)
	}
	if len(drafts) != 2 {
		t.Fatalf("草稿条数 = %d，期望 2", len(drafts))
	}
	if drafts[0].ChatID != 22 || drafts[1].ChatID != 11 || drafts[1].Text != "第二稿" {
		t.Fatalf("草稿内容或顺序不对: %+v", drafts)
	}
	// 空文本等于删除。
	if err := s.SaveDraft(11, "   ", 4000); err != nil {
		t.Fatalf("SaveDraft 空文本: %v", err)
	}
	drafts, _ = s.Drafts()
	if len(drafts) != 1 || drafts[0].ChatID != 22 {
		t.Fatalf("空文本应删除草稿: %+v", drafts)
	}
	if err := s.DeleteDraft(22); err != nil {
		t.Fatalf("DeleteDraft: %v", err)
	}
	// 删除不存在的行不报错。
	if err := s.DeleteDraft(22); err != nil {
		t.Fatalf("重复 DeleteDraft 应成功: %v", err)
	}
	if drafts, _ = s.Drafts(); len(drafts) != 0 {
		t.Fatalf("删除后应无草稿: %+v", drafts)
	}
}

// TestOutboxRecoversPendingAsFailed 重启时 sending 视为 failed，避免重复发送。
func TestOutboxRecoversPendingAsFailed(t *testing.T) {
	s, path := openTestStore(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("重新 Open: %v", err)
	}
	id1, err := s2.SaveOutbox(OutboxMessage{ChatID: 5, Text: "甲", CreatedAt: 100})
	if err != nil {
		t.Fatalf("SaveOutbox: %v", err)
	}
	id2, err := s2.SaveOutbox(OutboxMessage{ChatID: 5, Text: "乙", Status: OutboxFailed, CreatedAt: 200})
	if err != nil {
		t.Fatalf("SaveOutbox: %v", err)
	}
	if id1 == 0 || id2 == 0 || id1 == id2 {
		t.Fatalf("LocalID 分配异常: %d %d", id1, id2)
	}
	if _, err := s2.SaveOutbox(OutboxMessage{LocalID: id1, ChatID: 5, Text: "甲改", Status: OutboxFailed}); err != nil {
		t.Fatalf("更新未发消息: %v", err)
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}

	s3, err := Open(path)
	if err != nil {
		t.Fatalf("再次 Open: %v", err)
	}
	defer s3.Close()
	msgs, err := s3.Outbox()
	if err != nil {
		t.Fatalf("Outbox: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("未发消息条数 = %d，期望 2", len(msgs))
	}
	if msgs[0].Text != "甲改" || msgs[0].Status != OutboxFailed {
		t.Fatalf("更新未生效: %+v", msgs[0])
	}
	for _, m := range msgs {
		if m.Status != OutboxFailed {
			t.Errorf("重启后状态应为 failed: %+v", m)
		}
	}
	if err := s3.DeleteOutbox(id2); err != nil {
		t.Fatalf("DeleteOutbox: %v", err)
	}
	if msgs, _ = s3.Outbox(); len(msgs) != 1 || msgs[0].LocalID != id1 {
		t.Fatalf("删除未发消息失败: %+v", msgs)
	}
}
