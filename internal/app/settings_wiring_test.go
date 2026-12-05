package app

// 设置页凭据就地保存的数据连通测试：OnSaveCredential 应写 SQLite（用 fakeStore
// 验证），非法值不写，并更新 state 回显。
import (
	"testing"
)

func TestOnSaveCredentialPersists(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})

	a.OnSaveCredential("api_id", "87654321")
	got, _ := st.Settings()
	if got.APIID != 87654321 {
		t.Fatalf("api_id 未写入: got %d", got.APIID)
	}
	if s := a.State(); s.APIID != "87654321" {
		t.Fatalf("state.APIID 未回显: %q", s.APIID)
	}

	a.OnSaveCredential("api_hash", "newhash0123456789")
	got, _ = st.Settings()
	if got.APIHash != "newhash0123456789" {
		t.Fatalf("api_hash 未写入: %q", got.APIHash)
	}
	// api_hash 不敏感，保存后状态应完整回显，供编辑弹层使用。
	if s := a.State(); s.APIHash != "newhash0123456789" {
		t.Fatalf("state.APIHash 应完整回显: %q", s.APIHash)
	}
}

func TestOnSaveCredentialRejectsInvalid(t *testing.T) {
	st := newFakeStore()
	before, _ := st.Settings()
	a := newTestApp(t, st, &fakeClient{})

	a.OnSaveCredential("api_id", "not-a-number")
	after, _ := st.Settings()
	if after.APIID != before.APIID {
		t.Fatalf("非法 api_id 不应写入: %d", after.APIID)
	}
	a.OnSaveCredential("api_hash", "")
	after, _ = st.Settings()
	if after.APIHash != before.APIHash {
		t.Fatalf("空 api_hash 不应写入")
	}
}
