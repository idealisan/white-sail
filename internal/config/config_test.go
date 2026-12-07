package config

import (
	"os"
	"path/filepath"
	"testing"
)

// tmpSub 在项目内 TMP/ 下建测试子目录（AGENTS.md：临时文件一律放项目内 TMP/）。
func tmpSub(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join("..", "..", "TMP", name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("创建测试目录: %v", err)
	}
	return dir
}

func TestResolveCandidatesExeDir(t *testing.T) {
	exeDir := tmpSub(t, "config-test-exe")
	p, err := resolveCandidates(exeDir, "")
	if err != nil {
		t.Fatalf("程序同目录可写时不应报错: %v", err)
	}
	want := filepath.Join(exeDir, dataDirName)
	if p.DataDir != want {
		t.Fatalf("DataDir 应为程序同目录候选 %q，实得 %q", want, p.DataDir)
	}
	if p.DBPath != filepath.Join(want, dbFileName) {
		t.Fatalf("DBPath 应为数据目录下的 %q，实得 %q", dbFileName, p.DBPath)
	}
}

func TestResolveCandidatesFallbackToHome(t *testing.T) {
	// 程序同目录候选不可用：在候选路径上放一个同名文件，使 MkdirAll 失败。
	blocked := tmpSub(t, "config-test-blocked")
	if err := os.WriteFile(filepath.Join(blocked, dataDirName), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	home := tmpSub(t, "config-test-home")
	p, err := resolveCandidates(blocked, home)
	if err != nil {
		t.Fatalf("应回退到用户目录候选: %v", err)
	}
	want := filepath.Join(home, fallbackDirName)
	if p.DataDir != want {
		t.Fatalf("应回退到 %q，实得 %q", want, p.DataDir)
	}
}

func TestResolveCandidatesNoneAvailable(t *testing.T) {
	if _, err := resolveCandidates("", ""); err == nil {
		t.Fatal("两个候选都跳过时应报错")
	}
	// 两个候选都不可用（路径上有同名文件）。
	b1 := tmpSub(t, "config-test-none1")
	b2 := tmpSub(t, "config-test-none2")
	if err := os.WriteFile(filepath.Join(b1, dataDirName), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b2, fallbackDirName), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveCandidates(b1, b2); err == nil {
		t.Fatal("两个候选都不可用时应报错")
	}
}

func TestResolveSmoke(t *testing.T) {
	// 真实解析（sync.Once，整个测试进程只解析一次）。
	p, err := Resolve()
	if err != nil {
		t.Fatalf("测试环境下解析不应失败: %v", err)
	}
	if p.DataDir == "" || p.DBPath == "" {
		t.Fatalf("解析结果不应为空: %+v", p)
	}
	d, err := DataDir()
	if err != nil || d != p.DataDir {
		t.Fatalf("DataDir 应与 Resolve 一致: %q %v", d, err)
	}
	db, err := DBPath()
	if err != nil || db != p.DBPath {
		t.Fatalf("DBPath 应与 Resolve 一致: %q %v", db, err)
	}
}

func TestEnsureWritableDir(t *testing.T) {
	dir := tmpSub(t, "config-test-writable")
	if err := ensureWritableDir(filepath.Join(dir, "sub")); err != nil {
		t.Fatalf("可写目录探测应通过: %v", err)
	}
	// 路径上有同名文件 → 不可写。
	blocked := tmpSub(t, "config-test-notdir")
	if err := os.WriteFile(filepath.Join(blocked, "afile"), []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureWritableDir(filepath.Join(blocked, "afile", "sub")); err == nil {
		t.Fatal("路径上有文件时应报错")
	}
}
