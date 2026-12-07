package cache

import (
	"errors"
	"strings"
	"testing"
)

func TestOpenEmptyDir(t *testing.T) {
	if _, err := open(""); err == nil {
		t.Fatal("空目录应报错")
	}
}

func TestLogErrorWrapsPrefix(t *testing.T) {
	err := logError("test.action", "测试失败", errors.New("boom"), "k", "v")
	if err == nil || !strings.Contains(err.Error(), "cache") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("logError 应带 cache 前缀并包装原错误: %v", err)
	}
}

func TestMetaIntRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	defer s.Close()
	sqlite := s.(*sqliteStore)

	if _, ok := sqlite.metaInt("missing"); ok {
		t.Fatal("缺失 key 应 ok=false")
	}
	if err := sqlite.setMeta("schema_version", 3); err != nil {
		t.Fatalf("setMeta: %v", err)
	}
	v, ok := sqlite.metaInt("schema_version")
	if !ok || v != 3 {
		t.Fatalf("metaInt 应读回 3,true，实得 %d,%v", v, ok)
	}
}

func TestLogRollback(t *testing.T) {
	// 不应 panic；只记录日志。
	logRollback(errors.New("boom"), "test.rollback")
	logRollback(nil, "test.rollback")
}
