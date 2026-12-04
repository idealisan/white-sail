package tui

import "testing"

// 纯函数单测：折行按显示宽度（中文两格）、未读数紧凑格式。

func TestWrapTextCellWidth(t *testing.T) {
	lines := wrapText("你好，周四之前给你初版。", 18)
	if len(lines) == 0 {
		t.Fatal("折行结果为空")
	}
	for _, l := range lines {
		if dispW(l) > 18 {
			t.Fatalf("折行超宽: %q (w=%d)", l, dispW(l))
		}
	}
	joined := ""
	for _, l := range lines {
		joined += l
	}
	if joined != "你好，周四之前给你初版。" {
		t.Fatalf("折行丢失字符: %q", joined)
	}
	// 英文优先在空格处断行
	lines = wrapText("hello world foo", 11)
	if len(lines) != 2 || lines[0] != "hello" || lines[1] != "world foo" {
		t.Fatalf("英文折行错误: %#v", lines)
	}
}

func TestFormatCountCompact(t *testing.T) {
	want := []struct {
		n    int
		want string
	}{{0, "0"}, {3, "3"}, {999, "999"}, {1200, "1.2K"}, {10000, "10K"}, {2400000, "2.4M"}, {3000000000, "3B"}}
	for _, c := range want {
		if got := formatCount(c.n); got != c.want {
			t.Fatalf("formatCount(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}
