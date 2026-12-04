package components

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/idealisan/white-sail/internal/view"
)

// TestChatInfoPanelRenders 会话信息面板应渲染大头像首字、标题、类型、未读、免打扰与说明文案。
func TestChatInfoPanelRenders(t *testing.T) {
	chat := &view.ChatRow{ID: 3, Title: "合成群组", Initial: "群", IsGroup: true, Muted: true, UnreadCount: 42}
	tester := renderComponent(func(c *ui.Context) {
		ChatInfoPanel(c, ChatInfoPanelProps{Chat: chat})
	}, false)
	for _, want := range []string{"群", "合成群组", "群组", "类型", "未读", "42", "免打扰", "是",
		"这里只展示本地缓存中的会话元数据，不读取消息内容。"} {
		if !tester.HasText(want) {
			t.Fatalf("面板缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// TestChatInfoPanelPrivate 私聊会话显示「私聊」、未读为 0 时显示「无」、未免打扰显示「否」。
func TestChatInfoPanelPrivate(t *testing.T) {
	chat := &view.ChatRow{ID: 4, Title: "私聊对象", Initial: "私"}
	tester := renderComponent(func(c *ui.Context) {
		ChatInfoPanel(c, ChatInfoPanelProps{Chat: chat})
	}, true)
	for _, want := range []string{"私聊", "无", "否"} {
		if !tester.HasText(want) {
			t.Fatalf("面板缺少文本 %q: %v", want, tester.Texts())
		}
	}
}

// TestChatInfoPanelNil 空会话不应渲染任何内容也不应 panic。
func TestChatInfoPanelNil(t *testing.T) {
	tester := renderComponent(func(c *ui.Context) {
		ChatInfoPanel(c, ChatInfoPanelProps{Chat: nil})
	}, false)
	if len(tester.Texts()) != 0 {
		t.Fatalf("nil 会话不应渲染文本: %v", tester.Texts())
	}
}
