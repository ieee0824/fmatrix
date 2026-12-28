//go:build arm.6 && armprobe && indexprobe && narrowprobe && !bipolarprobe && !purego

package main

import (
	"fmatrix/internal/method4"
)

func extraKernelCheck() bool { return true }
func inputMethods() int      { return len(method4.NarrowNames) }
func prepareBytePlans(id int, a []int8, m, k int, h []byte) (method4.Plan, error) {
	return method4.PrepareNarrow(id, a, m, k, h)
}
