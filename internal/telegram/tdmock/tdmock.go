// Package tdmock 提供 gotd/td RPC 层（tg.Invoker）的内存假实现，
// 用于离线测试 internal/telegram 的真实客户端逻辑（会话拉取、历史分页、
// 消息发送、登录流程、成员分页、头像下载、updates 分发等）。
//
// 单独成包（而不是放在 testutil）是为了避免 import 环：
// testutil 主包 import telegram（它的 Client mock 实现 telegram.Client 接口），
// 而 telegram 包内部测试需要注入假 invoker，二者不能互相 import。
//
// 约定：所有响应均为合成数据，不接触真实 Telegram 会话与消息内容。
package tdmock

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	"github.com/gotd/td/bin"
)

// Handler 处理一次 RPC 调用：req 是请求对象（如 *tg.MessagesGetHistoryRequest），
// 返回要写回客户端的响应对象（如 *tg.MessagesMessages），或返回 error 模拟服务端错误
// （可用 tgerr.New(code, "MESSAGE") 构造 Telegram RPC 错误）。
type Handler func(ctx context.Context, req bin.Encoder) (bin.Encoder, error)

// Call 记录一次收到的 RPC 调用。
type Call struct {
	Request bin.Encoder
}

// Invoker 实现 tg.Invoker，按请求的 Go 类型路由到注册的 Handler。
type Invoker struct {
	mu       sync.Mutex
	handlers map[reflect.Type]Handler
	fallback Handler
	calls    []Call
}

// 编译期断言：Invoker 可作为 tg.Invoker 注入 tg.NewClient / telegram.NewWithInvoker。
// （tg.Invoker 的签名与此一致。）
var _ interface {
	Invoke(ctx context.Context, input bin.Encoder, output bin.Decoder) error
} = (*Invoker)(nil)

// New 返回一个空的 Invoker；未注册的请求类型会返回错误（避免测试默默通过）。
func New() *Invoker {
	return &Invoker{handlers: make(map[reflect.Type]Handler)}
}

// On 注册某个请求类型的处理器，reqType 只用于取类型，传 (*tg.XxxRequest)(nil) 即可。
func (v *Invoker) On(reqType interface{}, h Handler) *Invoker {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.handlers[reflect.TypeOf(reqType)] = h
	return v
}

// OnAny 设置兜底处理器：未被 On 注册的请求类型走这里。
func (v *Invoker) OnAny(h Handler) *Invoker {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.fallback = h
	return v
}

// Respond 返回一个固定响应 resp 的 Handler。
func Respond(resp bin.Encoder) Handler {
	return func(context.Context, bin.Encoder) (bin.Encoder, error) { return resp, nil }
}

// Fail 返回一个固定返回 err 的 Handler。
func Fail(err error) Handler {
	return func(context.Context, bin.Encoder) (bin.Encoder, error) { return nil, err }
}

// Invoke 实现 tg.Invoker：记录调用、路由到处理器、把响应编码后写入 output。
// 写回方式与真实链路一致——gotd 生成的客户端用 Box 类型 Decode，
// Box 会先读构造器 ID 再解字段，因此把具体响应 Encode 进 buffer 再 Decode 即可复现。
func (v *Invoker) Invoke(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
	v.mu.Lock()
	v.calls = append(v.calls, Call{Request: input})
	h, ok := v.handlers[reflect.TypeOf(input)]
	if !ok {
		h = v.fallback
	}
	v.mu.Unlock()
	if h == nil {
		return fmt.Errorf("tdmock: 未注册的请求类型 %T", input)
	}
	resp, err := h(ctx, input)
	if err != nil {
		return err
	}
	if resp == nil {
		return nil
	}
	var buf bin.Buffer
	if err := resp.Encode(&buf); err != nil {
		return fmt.Errorf("tdmock: 编码响应 %T 失败: %w", resp, err)
	}
	if err := output.Decode(&buf); err != nil {
		return fmt.Errorf("tdmock: 解码响应 %T 失败: %w", resp, err)
	}
	return nil
}

// Calls 返回全部记录的调用（副本）。
func (v *Invoker) Calls() []Call {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]Call(nil), v.calls...)
}

// CallCount 返回已收到的 RPC 调用次数。
func (v *Invoker) CallCount() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.calls)
}

// LastRequest 返回最后一次调用的请求对象；没有调用时返回 nil。
func (v *Invoker) LastRequest() bin.Encoder {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.calls) == 0 {
		return nil
	}
	return v.calls[len(v.calls)-1].Request
}

// RequestsOf 返回所有类型匹配 reqType 的请求（如 (*tg.MessagesGetHistoryRequest)(nil)）。
func (v *Invoker) RequestsOf(reqType interface{}) []bin.Encoder {
	t := reflect.TypeOf(reqType)
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []bin.Encoder
	for _, c := range v.calls {
		if reflect.TypeOf(c.Request) == t {
			out = append(out, c.Request)
		}
	}
	return out
}
