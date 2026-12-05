//go:build darwin && amd64

#include "textflag.h"

// func unsafePointer(p uintptr) unsafe.Pointer
TEXT ·unsafePointer(SB), NOSPLIT, $0-16
	MOVQ p+0(FP), AX
	MOVQ AX, ret+8(FP)
	RET
