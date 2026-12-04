// Package appkit 提供创建 app.App 控制器的测试工厂。
//
// 单独成包（而不是放在 testutil 主包）是为了避免 import 环：
// app 包内部测试可以 import testutil 主包，而 testutil 主包不 import app；
// 需要创建真实 app 控制器时由本包负责（appkit import app）。
package appkit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/cache"
	"github.com/idealisan/white-sail/internal/store"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/testutil"
	"github.com/idealisan/white-sail/internal/view"
)

// DataDir 返回一个隔离的测试数据目录（项目内 TMP/ 下，由 t.TempDir 之外的方式管理）。
// 按 AGENTS.md，测试临时文件放在项目内 TMP/，不用系统 /tmp。
func DataDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "TMP", "appkit-"+t.Name())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("创建测试数据目录: %v", err)
	}
	return dir
}

// ClientFactory 把 testutil.Client 适配成 app.ClientFactory。
func ClientFactory(c *testutil.Client) app.ClientFactory {
	return func(telegram.Options) (telegram.Client, error) { return c, nil }
}

// New 用 mock 依赖创建一个真实 app 控制器。返回控制器与 spy renderer。
func New(t *testing.T, st store.Store, ca cache.Store, c *testutil.Client) (*app.App, *testutil.Renderer) {
	t.Helper()
	a, err := app.New(app.Deps{
		Store:     st,
		Cache:     ca,
		DataDir:   DataDir(t),
		NewClient: ClientFactory(c),
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	spy := &testutil.Renderer{}
	a.BindRenderer(spy)
	return a, spy
}

// WithSession 在 DataDir 里放一个空 session 文件，使首屏直接进入主界面
// （模拟已登录）。参照 app_test.go 的 TestRestoreSessionSkipsLoginWhenSessionFileExists。
func WithSession(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "telegram.session"), []byte{}, 0o600); err != nil {
		t.Fatalf("写 session 文件: %v", err)
	}
}

// 编译期确认 spy 满足 view.Renderer。
var _ view.Renderer = (*testutil.Renderer)(nil)
