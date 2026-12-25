//go:build arm.6 && armprobe && !purego

package blockdot

import "unsafe"

func modalFastOK(b []int8) bool { return uintptr(unsafe.Pointer(&b[0]))&3 == 0 }
