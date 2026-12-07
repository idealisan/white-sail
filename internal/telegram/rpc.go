package telegram

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// Invoker 是本包对 gotd/td RPC 的最小抽象，即 tg.Invoker 的别名：
// 生产实现是 *tg.Client（td.Client.API()）；测试用 tdmock.Invoker 注入合成响应，
// 从而可以离线覆盖 Dialogs / History / SendText / 登录 / 头像等全部 RPC 路径。
type Invoker = tg.Invoker

// NewWithInvoker 用给定的 RPC invoker 构造客户端，不建立任何真实网络连接（仅测试用）。
// selfID 模拟已登录账号 ID（0 表示未登录）；此模式下 Start / Close 为空操作。
func NewWithInvoker(inv Invoker, opts Options, selfID int64) Client {
	if inv == nil {
		inv = invokerFunc(func(context.Context, bin.Encoder, bin.Decoder) error {
			return errors.New("telegram: NewWithInvoker 需要非 nil 的 invoker")
		})
	}
	api := tg.NewClient(inv)
	updates := newUpdateHandler()
	c := &client{
		api:     api,
		auth:    &authFlow{api: auth.NewClient(api, rand.Reader, opts.AppID, opts.AppHash)},
		updates: updates,
		selfID:  selfID,
		peers:   make(map[int64]tg.InputPeerClass),
		photos:  make(map[int64]int64),
	}
	updates.bind(c)
	return c
}

// invokerFunc 把函数适配成 Invoker。
type invokerFunc func(ctx context.Context, input bin.Encoder, output bin.Decoder) error

func (f invokerFunc) Invoke(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
	return f(ctx, input, output)
}

// selfInfo 返回当前登录账号 ID。优先取缓存的 selfID（NewWithInvoker 注入、
// 或 Self 调用成功后写入）；生产环境回退到 td.Client 的内部状态。
func (c *client) selfInfo() (int64, bool) {
	c.mu.RLock()
	id := c.selfID
	c.mu.RUnlock()
	if id != 0 {
		return id, true
	}
	if c.raw != nil {
		if sid, _, ok := c.raw.SelfID(); ok {
			c.mu.Lock()
			c.selfID = sid
			c.mu.Unlock()
			return sid, true
		}
	}
	return 0, false
}

// selfViaAPI 用 users.getUsers(inputUserSelf) 读取当前账号资料（测试客户端没有
// td.Client 内部存储时走这条路径）。
func (c *client) selfViaAPI(ctx context.Context) (*tg.User, error) {
	res, err := c.api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
	if err != nil {
		return nil, err
	}
	for _, uc := range res {
		if u, ok := uc.(*tg.User); ok && u.ID != 0 {
			return u, nil
		}
	}
	return nil, fmt.Errorf("telegram: users.getUsers 未返回当前账号")
}
