//go:build darwin

package osapi

// 系统通知：通过 purego 调用 UserNotifications 框架（UNUserNotificationCenter）。
//
// 首次调用 requestAuthorizationWithOptions 会弹出系统授权请求；用户同意后
// pending / delivered 通知即生效。整个流程不需要 cgo，block 回调由 purego 的
// objc.NewBlock 提供。通知内容只有调用方传入的标题与正文，不含任何用户私密数据。

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego/objc"
)

// userNotificationsFramework 是 UserNotifications 的绝对路径。
const userNotificationsFramework = "/System/Library/Frameworks/UserNotifications.framework/UserNotifications"

// 缓存 UNUserNotificationCenter 类与 selector。
var (
	unOnce          sync.Once
	unCenterOne     sync.Once
	unCenter        objc.ID
	unErr           error
	unClass         objc.Class
	selDefCenter    objc.SEL
	selReqAuth      objc.SEL
	selAddReq       objc.SEL
	selContentAlloc objc.SEL
	selSetTitle     objc.SEL
	selSetBody      objc.SEL
	selSetSound     objc.SEL
	selSetNoSound   objc.SEL
	selRequestAlloc objc.SEL
	selSetID        objc.SEL
	selSetContent   objc.SEL
	selSetTrigger   objc.SEL
)

// notifyCenter 返回共享的 UNUserNotificationCenter 单例。
func (s *darwinService) notifyCenter() objc.ID {
	unCenterOne.Do(func() {
		unOnce.Do(func() {
			unClass = objc.GetClass("UNUserNotificationCenter")
			selDefCenter = objc.RegisterName("currentNotificationCenter")
			selReqAuth = objc.RegisterName("requestAuthorizationWithOptions:completionHandler:")
			selAddReq = objc.RegisterName("addNotificationRequest:withCompletionHandler:")
			selContentAlloc = objc.RegisterName("alloc")
			selSetTitle = objc.RegisterName("setTitle:")
			selSetBody = objc.RegisterName("setBody:")
			selSetSound = objc.RegisterName("setSound:")
			selRequestAlloc = objc.RegisterName("alloc")
			selSetID = objc.RegisterName("setIdentifier:")
			selSetContent = objc.RegisterName("setContent:")
			selSetTrigger = objc.RegisterName("setTrigger:")
		})
		if unClass == 0 {
			unErr = ErrUnsupported
			return
		}
		unCenter = objc.ID(unClass).Send(selDefCenter)
		if unCenter == 0 {
			unErr = fmt.Errorf("osapi: 无法获取通知中心")
		}
	})
	return unCenter
}

// unUserNotification 请求授权（仅首次）并发布通知。
//
// 结构：
//
//	center.requestAuthorizationWithOptions(UNAuthorizationOptionAlert|Sound, ^(BOOL granted, NSError *err){})
//	content := [[UNMutableNotificationContent alloc] init]; content.title=…; content.body=…;
//	request := [[UNNotificationRequest alloc] initWithIdentifier:… content:… trigger:nil];
//	center.addNotificationRequest(request, ^(NSError *err){})
func unUserNotification(center objc.ID, title, body string, silent bool) (objc.ID, error) {
	if center == 0 {
		return 0, fmt.Errorf("osapi: 通知中心不可用")
	}
	if nsStringClass == 0 {
		return 0, ErrUnsupported
	}

	// 1) 请求授权。options 位：Alert(1<<1=2)，Sound(1<<2=4)。block 只在被调用时回写状态。
	authDone := make(chan struct{}, 1)
	authBlock := objc.NewBlock(func(_ objc.Block, granted bool, err objc.ID) {
		select {
		case authDone <- struct{}{}:
		default:
		}
	})
	defer authBlock.Release()
	options := uint64(2) // Alert
	if !silent {
		options |= 4 // Sound
	}
	center.Send(selReqAuth, options, authBlock)
	<-authDone

	// 2) 构造通知内容。
	str := func(s string) objc.ID { return objc.ID(nsStringClass).Send(selStringUTF8, s+"\x00") }
	contentClass := objc.GetClass("UNMutableNotificationContent")
	content := objc.ID(contentClass).Send(selContentAlloc).Send(objc.RegisterName("init"))
	if content == 0 {
		return 0, fmt.Errorf("osapi: 构造通知内容失败")
	}
	content.Send(selSetTitle, str(title))
	content.Send(selSetBody, str(body))
	if !silent {
		content.Send(selSetSound, objc.ID(objc.GetClass("UNNotificationSound")).Send(objc.RegisterName("defaultSound")))
	} else {
		content.Send(selSetNoSound, 0)
	}

	// 3) 构造通知请求（trigger 为 nil，立即投递）。
	reqClass := objc.GetClass("UNNotificationRequest")
	req := objc.ID(reqClass).Send(selRequestAlloc).
		Send(objc.RegisterName("initWithIdentifier:content:trigger:"), str("white-sail"), content, 0)
	if req == 0 {
		return 0, fmt.Errorf("osapi: 构造通知请求失败")
	}

	// 4) 投递，等待完成回调。
	done := make(chan error, 1)
	addBlock := objc.NewBlock(func(_ objc.Block, err objc.ID) {
		if err != 0 {
			done <- fmt.Errorf("osapi: 投递通知失败")
			return
		}
		done <- nil
	})
	defer addBlock.Release()
	center.Send(selAddReq, req, addBlock)
	if err := <-done; err != nil {
		return 0, err
	}
	return req, nil
}
