// Package config 负责解析 White Sail 的本地数据目录。
//
// 按设计（AC-12），数据目录优先为程序文件同目录下的 ./white-sail-data；
// 若该目录不可写，则回退到用户目录下的 ~/.white-sail-data。
// 所有用户设置都存 SQLite 的 state 表，本包不生成任何配置文件。
package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	dataDirName     = "white-sail-data"
	fallbackDirName = ".white-sail-data"
	dbFileName      = "white-sail.db"
)

// Paths 是解析后的本地数据路径。
type Paths struct {
	DataDir string
	DBPath  string
}

var (
	resolveOnce sync.Once
	resolved    Paths
	resolveErr  error
)

// Resolve 只做一次解析，返回数据目录与 SQLite 数据库文件路径。
func Resolve() (Paths, error) {
	resolveOnce.Do(func() {
		resolved, resolveErr = resolve()
	})
	return resolved, resolveErr
}

// DataDir 返回解析后的数据目录。
func DataDir() (string, error) {
	p, err := Resolve()
	return p.DataDir, err
}

// DBPath 返回 SQLite 数据库文件路径，调用方可把它传给 store.Open。
func DBPath() (string, error) {
	p, err := Resolve()
	return p.DBPath, err
}

func resolve() (Paths, error) {
	exeDir, homeDir := "", ""
	if exe, err := os.Executable(); err != nil {
		slog.Warn("获取程序文件路径失败，跳过程序同目录候选", "ac", "AC-12", "err", err)
	} else {
		exeDir = filepath.Dir(exe)
	}
	if home, err := os.UserHomeDir(); err != nil {
		slog.Warn("获取用户目录失败，跳过用户目录候选", "ac", "AC-12", "err", err)
	} else {
		homeDir = home
	}
	return resolveCandidates(exeDir, homeDir)
}

// resolveCandidates 按候选顺序解析数据目录（AC-12）：先程序同目录、再用户目录。
// exeDir / homeDir 传空串表示跳过对应候选（便于测试）。
func resolveCandidates(exeDir, homeDir string) (Paths, error) {
	start := time.Now()
	var attempts []string

	// 第一候选：程序文件同目录，便于绿色部署。
	if exeDir != "" {
		candidate := filepath.Join(exeDir, dataDirName)
		attempts = append(attempts, candidate)
		if err := ensureWritableDir(candidate); err != nil {
			slog.Warn("程序同目录数据目录不可用，准备回退", "ac", "AC-12", "path", candidate, "err", err)
		} else {
			slog.Info("程序同目录数据目录可用", "ac", "AC-12", "path", candidate, "source", "executable_dir")
			return newPaths(candidate, start), nil
		}
	}

	// 第二候选：用户目录，保证程序目录只读时仍可用。
	if homeDir != "" {
		candidate := filepath.Join(homeDir, fallbackDirName)
		attempts = append(attempts, candidate)
		if err := ensureWritableDir(candidate); err != nil {
			slog.Warn("用户目录数据目录不可用", "ac", "AC-12", "path", candidate, "err", err)
		} else {
			slog.Info("回退到用户目录数据目录", "ac", "AC-12", "path", candidate, "source", "user_home")
			return newPaths(candidate, start), nil
		}
	}

	finalErr := fmt.Errorf("没有可用的数据目录（已尝试 %d 个候选）", len(attempts))
	slog.Error("数据目录解析失败", "ac", "AC-12", "attempts", attempts, "err", finalErr)
	return Paths{}, finalErr
}

func newPaths(dataDir string, start time.Time) Paths {
	p := Paths{
		DataDir: dataDir,
		DBPath:  filepath.Join(dataDir, dbFileName),
	}
	slog.Info("数据目录解析完成", "ac", "AC-12", "data_dir", p.DataDir, "db_path", p.DBPath,
		"cost_ms", time.Since(start).Milliseconds())
	return p
}

// ensureWritableDir 创建目录（若不存在）并用探测文件确认真的可写。
func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	f, err := os.CreateTemp(dir, ".write-probe-*")
	if err != nil {
		return fmt.Errorf("目录不可写: %w", err)
	}
	name := f.Name()
	_, writeErr := f.Write([]byte{0})
	closeErr := f.Close()
	removeErr := os.Remove(name)
	if writeErr != nil {
		return fmt.Errorf("写入探测文件失败: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("关闭探测文件失败: %w", closeErr)
	}
	if removeErr != nil {
		return fmt.Errorf("清理探测文件失败: %w", removeErr)
	}
	slog.Debug("目录可写性探测通过", "path", dir)
	return nil
}
