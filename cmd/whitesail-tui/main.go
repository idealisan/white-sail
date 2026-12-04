// Command whitesail-tui 是 White Sail 的终端视图入口。
// 与 GUI 共用 app / store / telegram / view，仅替换渲染层（AC-15、AC-16）。
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/config"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/tui"
)

const logLevelEnv = "WHITE_SAIL_LOG_LEVEL"

var (
	currentLevel slog.Level
	logFile      *os.File
)

func main() {
	if err := run(); err != nil {
		slog.Error("TUI 程序启动失败", "err", err)
		os.Exit(1)
	}
}

func run() error {
	start := time.Now()
	initLogger()
	defer func() {
		if logFile != nil {
			if err := logFile.Close(); err != nil {
				slog.Error("关闭日志文件失败", "action", "app.log", "err", err)
			}
		}
	}()
	slog.Info("TUI 程序启动", "go_version", runtime.Version())
	defer func() {
		slog.Info("TUI 程序退出", "uptime_ms", time.Since(start).Milliseconds())
	}()

	// AC-13：启动时固定 GC 百分比为 25，不依赖用户设置环境变量。
	const gogcPercent = 25
	previous := debug.SetGCPercent(gogcPercent)
	slog.Info("GC 百分比已设置", "ac", "AC-13", "previous", previous, "current", gogcPercent)

	// AC-12 / AC-17：与 GUI 共用同一套数据目录解析，读写同一个 SQLite 文件。
	paths, err := config.Resolve()
	if err != nil {
		return fmt.Errorf("解析数据目录: %w", err)
	}
	initFileLogger(paths.DataDir)

	storeStart := time.Now()
	st, err := store.Open(paths.DBPath)
	if err != nil {
		return fmt.Errorf("打开数据库: %w", err)
	}
	slog.Info("数据库已就绪", "ac", "AC-12", "db_path", paths.DBPath,
		"cost_ms", time.Since(storeStart).Milliseconds())

	cacheDir := filepath.Join(paths.DataDir, "cache")
	ca, err := cache.New(cacheDir)
	if err != nil {
		if closeErr := st.Close(); closeErr != nil {
			slog.Error("关闭数据库失败", "action", "app.Close", "err", closeErr)
		}
		return fmt.Errorf("打开缓存: %w", err)
	}
	controller, err := app.New(app.Deps{Store: st, Cache: ca, DataDir: paths.DataDir})
	if err != nil {
		if closeErr := ca.Close(); closeErr != nil {
			slog.Error("关闭缓存失败", "action", "app.Close", "err", closeErr)
		}
		if closeErr := st.Close(); closeErr != nil {
			slog.Error("关闭数据库失败", "action", "app.Close", "err", closeErr)
		}
		return fmt.Errorf("初始化应用: %w", err)
	}
	defer controller.Close()

	// 先建 app 与 renderer，再创建 tea.Program 并注入，最后绑定 renderer。
	// BindRenderer 会推送一次当前状态，所有后续 SetState 都走事件循环。
	model := tui.New(controller.State(), controller)
	program := tea.NewProgram(model)
	model.BindProgram(program)
	controller.BindRenderer(model)
	controller.RestoreSession()

	slog.Info("Bubble Tea 程序启动", "action", "tui.run", "screen", controller.State().Screen)
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("TUI 运行失败: %w", err)
	}
	return nil
}

// initLogger 初始化全局 slog，日志级别由环境变量调整，默认 Info。
func initLogger() {
	currentLevel = slog.LevelInfo
	if raw := strings.TrimSpace(os.Getenv(logLevelEnv)); raw != "" {
		var parsed slog.Level
		if err := parsed.UnmarshalText([]byte(raw)); err != nil {
			slog.Warn("日志级别环境变量无效，使用默认级别", "env", logLevelEnv, "value", raw,
				"fallback", currentLevel.String(), "err", err)
		} else {
			currentLevel = parsed
		}
	}
	setDefaultLogger(os.Stderr)
	slog.Debug("日志已初始化", "env", logLevelEnv, "level", currentLevel.String())
}

// initFileLogger 在数据目录内追加日志文件（005 §4），同时保留标准错误输出。
func initFileLogger(dataDir string) {
	path := filepath.Join(dataDir, "white-sail.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		slog.Warn("打开日志文件失败，仅输出到标准错误", "action", "app.log", "path", path, "err", err)
		return
	}
	logFile = f
	setDefaultLogger(io.MultiWriter(os.Stderr, f))
	slog.Info("日志文件已启用", "action", "app.log", "path", path)
}

func setDefaultLogger(w io.Writer) {
	opts := &slog.HandlerOptions{Level: currentLevel, AddSource: currentLevel <= slog.LevelDebug}
	slog.SetDefault(slog.New(slog.NewTextHandler(w, opts)))
}
