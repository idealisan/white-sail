package ui

// 从 telegram mock 出发的 UI 测试共用脚手架：全部数据合成，不接触真实用户数据。
// 链路：testutil.Store / Cache / Client → domain app 投影 → view.State → mygo Tester 渲染。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	domapp "github.com/idealisan/white-sail/internal/app"
	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/telegram"
	"github.com/idealisan/white-sail/internal/testutil"
)

const mockAPIHash = "0123456789abcdef0123456789abcdef"

// mockSessionDir 建立一个独立的数据目录，并放入空的 telegram.session 文件；
// app.New 看到 session 后首帧就是主界面（恢复登录态），便于直接投影会话与消息。
func mockSessionDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "TMP", "ui-mock", t.Name(), time.Now().Format("20060102-150405.000000000"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "telegram.session"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// mockSettings 是测试用的合成凭据（仅 API ID / hash，不含任何真实账号信息）。
func mockSettings() domain.Settings {
	return domain.Settings{APIID: 1, APIHash: mockAPIHash}
}

// newMockApp 用合成依赖创建领域 app，注入 telegram mock 并立即绑定 UI 渲染器。
// 返回的 uiApp 随着 domApp 的状态推送自动更新；tester 直接渲染 uiApp.view。
func newMockApp(t *testing.T, st *testutil.Store, ca *testutil.Cache, cli *testutil.Client) (*domapp.App, *App) {
	t.Helper()
	d, err := domapp.New(domapp.Deps{
		Store:   st,
		Cache:   ca,
		DataDir: mockSessionDir(t),
		NewClient: func(telegram.Options) (telegram.Client, error) {
			return cli, nil
		},
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	uiApp := New(d.State(), d) // domApp 实现 view.EventHandler
	d.BindRenderer(uiApp)
	return d, uiApp
}

// waitForMock 等待异步投影完成（客户端 Start / History / SendText 等走后台）。
func waitForMock(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

// hasMockMessage 判断某个合成消息 ID 是否以指定状态出现在 State 中。
func hasMockMessage(rows []MessageRow, id int64, status MessageStatus) bool {
	for _, row := range rows {
		if row.ID == id && row.Status == status {
			return true
		}
	}
	return false
}

// syntheticMockPNG 生成一张纯色合成 PNG，作为 mock 头像返回，绝不读取真实媒体。
func syntheticMockPNG(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// mockPhoto 构造一条纯媒体（图片）合成消息，用于验证会话摘要 [图片]。
func mockPhoto(id int, chatID int64, unix int64) *tg.Message {
	m := testutil.Msg(id, chatID, "", unix)
	m.Media = &tg.MessageMediaPhoto{Photo: &tg.Photo{
		Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{W: 320, H: 240}},
	}}
	return m
}
