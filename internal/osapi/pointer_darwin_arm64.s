//go:build darwin && arm64

#include "textflag.h"

// func unsafePointer(p uintptr) unsafe.Pointer
TEXT ·unsafePointer(SB), NOSPLIT, $0-16
	MOVD p+0(FP), R0
	MOVD R0, ret+8(FP)
	RET
