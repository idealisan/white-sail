package main

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/config"
)

const logLevelEnv = "WHITE_SAIL_LOG_LEVEL"

func main() {
	if err := run(); err != nil {
		slog.Error("程序启动失败", "err", err)
		os.Exit(1)
	}
}

func run() error {
	start := time.Now()
	initLogger()
	slog.Info("程序启动", "go_version", runtime.Version())
	defer func() {
		slog.Info("程序退出", "uptime_ms", time.Since(start).Milliseconds())
	}()

	// AC-13：启动时固定 GC 百分比为 25，不依赖用户设置环境变量。
	const gogcPercent = 25
	previous := debug.SetGCPercent(gogcPercent)
	slog.Info("GC 百分比已设置", "ac", "AC-13", "previous", previous, "current", gogcPercent)

	// AC-12：解析数据目录（程序同目录优先，只读时回退用户目录）。
	paths, err := config.Resolve()
	if err != nil {
		return fmt.Errorf("解析数据目录: %w", err)
	}
	slog.Info("SQLite 数据库路径已解析", "ac", "AC-12", "db_path", paths.DBPath)

	initStart := time.Now()
	mygo.App.WhenReady(func() {
		slog.Info("mygo 已就绪，创建占位窗口")
		windowStart := time.Now()
		mygo.NewWindow(mygo.WindowOptions{
			Title:  "White Sail",
			Width:  960,
			Height: 640,
			Content: ui.View(func(c *ui.Context) {
				ui.Column(c).Fill().Center().Children(func() {
					ui.Text(c, "White Sail").FontSize(28)
					ui.Text(c, "骨架占位：mygo 原生 UI 接入中").FontSize(14).TextColor(c.Theme().TextMuted)
				})
			}),
		})
		slog.Info("占位窗口已创建", "cost_ms", time.Since(windowStart).Milliseconds())
	})
	slog.Info("mygo App 初始化完成", "cost_ms", time.Since(initStart).Milliseconds())

	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("mygo App 运行失败: %w", err)
	}
	return nil
}

// initLogger 初始化全局 slog，日志级别由环境变量调整，默认 Info。
func initLogger() {
	level := slog.LevelInfo
	if raw := strings.TrimSpace(os.Getenv(logLevelEnv)); raw != "" {
		var parsed slog.Level
		if err := parsed.UnmarshalText([]byte(raw)); err != nil {
			slog.Warn("日志级别环境变量无效，使用默认级别", "env", logLevelEnv, "value", raw,
				"fallback", level.String(), "err", err)
		} else {
			level = parsed
		}
	}
	opts := &slog.HandlerOptions{Level: level, AddSource: level <= slog.LevelDebug}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, opts)))
	slog.Debug("日志已初始化", "env", logLevelEnv, "level", level.String())
}
