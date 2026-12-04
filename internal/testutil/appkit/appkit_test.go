package appkit

import (
	"testing"

	"github.com/idealisan/white-sail/internal/domain"
	"github.com/idealisan/white-sail/internal/testutil"
)

func TestAppKitSmoke(t *testing.T) {
	st := &testutil.Store{SettingsValue: domain.Settings{APIID: 1, APIHash: "0123456789abcdef"}}
	ca := testutil.NewCache()
	cli := &testutil.Client{}
	a, spy := New(t, st, ca, cli)
	if a == nil || spy == nil {
		t.Fatal("appkit.New 返回空")
	}
	if _, ok := spy.Last(); !ok {
		t.Fatal("renderer 未收到状态")
	}
}
