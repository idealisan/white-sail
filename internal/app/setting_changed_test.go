package app

// 通用设置链路测试（docs/034）：OnSettingChanged 应把扩展设置写入 SQLite，
// 并同步到 state.SettingValues，供设置分组组件下一帧读回。
import "testing"

func TestOnSettingChangedPersistsAndReflects(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})

	a.OnSettingChanged("notify_desktop_sound", "false")

	got, _ := st.Settings()
	if got.Extra("notify_desktop_sound", "") != "false" {
		t.Fatalf("设置未写入 store: %+v", got.Extras)
	}
	if v := a.State().SettingValues["notify_desktop_sound"]; v != "false" {
		t.Fatalf("设置未同步到 state: %q", v)
	}
}

func TestOnSettingChangedIgnoresEmptyAndNoop(t *testing.T) {
	st := newFakeStore()
	a := newTestApp(t, st, &fakeClient{})

	a.OnSettingChanged("", "value") // 空 key 应忽略
	if v := a.State().SettingValues[""]; v != "" {
		t.Fatalf("空 key 不应写入: %q", v)
	}

	a.OnSettingChanged("chat_theme", "dark")
	st1, _ := st.Settings()
	a.OnSettingChanged("chat_theme", "dark") // 相同值不应重复写
	st2, _ := st.Settings()
	if len(st1.Extras) != 1 || len(st2.Extras) != 1 {
		t.Fatalf("相同值重复写导致条目数变化: %d -> %d", len(st1.Extras), len(st2.Extras))
	}
}
