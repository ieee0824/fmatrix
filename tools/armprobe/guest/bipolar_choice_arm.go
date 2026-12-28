//go:build arm.6 && armprobe && indexprobe && narrowprobe && bipolarprobe && !onecolprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func extraKernelCheck() bool { return indexpanel.CheckTritSignsARM() }
func inputMethods() int      { return len(method4.BipolarNames) }
func prepareBytePlans(id int, a []int8, m, k int, h []byte) (method4.Plan, error) {
	return method4.PrepareBipolar(id, a, m, k, h)
}
