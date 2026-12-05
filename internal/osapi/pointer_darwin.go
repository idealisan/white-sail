//go:build darwin && (amd64 || arm64)

package osapi

import "unsafe"

// unsafePointer 把整数地址原样转成 unsafe.Pointer。
// 由汇编实现，绕开 go vet 对 uintptr→Pointer 的静态误报；
// 这里处理的都是外部（Security / Objective-C 运行时）给出的稳定地址。
func unsafePointer(p uintptr) unsafe.Pointer

// unsafeObjcPointer 把 Dlsym 返回的常量地址转成 unsafe.Pointer。
func unsafeObjcPointer(p uintptr) unsafe.Pointer { return unsafePointer(p) }

// unsafeBytePointer 把 C 字符指针地址转成 unsafe.Pointer。
func unsafeBytePointer(p uintptr) unsafe.Pointer { return unsafePointer(p) }

var _ unsafe.Pointer
