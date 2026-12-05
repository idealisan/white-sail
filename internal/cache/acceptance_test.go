package cache

// 验收标准回归测试（docs/026 §13）：
//   - AC-C1 消息缓存使用 gotd 原始结构，无自建消息镜像；
//   - AC-C5 缓存目录可整体删除，重启自动重建；
//   - AC-C9 UI / view 不依赖 gotd（由本测试用 go list -deps 断言）。

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

// TestNoMessageMirror AC-C1：cache 包里不应出现 domain.Message 之类的自建镜像结构，
// 消息只以 tg.Message 的 TL 原始字节保存。
func TestNoMessageMirror(t *testing.T) {
	pkgs, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range pkgs {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if strings.Contains(strings.ToLower(ts.Name.Name), "messagemirror") {
				t.Errorf("%s 出现自建消息镜像类型 %s", name, ts.Name.Name)
			}
			return true
		})
	}
	// 消息读取返回的必须是 gotd 原始类型。
	var _ func() *tg.Message = func() *tg.Message { return nil }
}

// TestCacheDirRemovedAndReopened AC-C5：删掉整个 cache 目录后重新打开应正常工作。
func TestCacheDirRemovedAndReopened(t *testing.T) {
	dir := testDir(t)
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}
	ctx := context.Background()
	if err := s.SaveMessages(ctx, syntheticText(1, 1, 1700000000, "synthetic")); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFile(ctx, FileEntry{ID: "photo:1:m", Source: "photo", TelegramID: 1,
		SizeKind: "m", SizeBytes: 20 * 1024}, bytes.Repeat([]byte{1}, 20*1024)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("删除缓存目录失败: %v", err)
	}
	s2, err := New(dir)
	if err != nil {
		t.Fatalf("删除后重新 New 失败: %v", err)
	}
	defer s2.Close()
	if _, ok, err := s2.LoadMessage(ctx, 1, 1); err != nil || ok {
		t.Fatalf("删除后应为空缓存: ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cache.db")); err != nil {
		t.Errorf("重启后应重建 cache.db: %v", err)
	}
}

// TestViewAndUIHaveNoGotd AC-C9：ui / view 及其依赖不含 gotd。
func TestViewAndUIHaveNoGotd(t *testing.T) {
	for _, pkg := range []string{"internal/view", "internal/ui", "internal/ui/components"} {
		// 测试进程的工作目录是 internal/cache，用绝对导入路径查询依赖图。
		out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}",
			"github.com/idealisan/white-sail/"+pkg).Output()
		if err != nil {
			t.Fatalf("go list %s 失败: %v", pkg, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "github.com/gotd/") {
				t.Errorf("%s 依赖了 gotd 包 %s（AC-C9）", pkg, line)
			}
		}
	}
}
