//go:build (!arm64 && (!arm || !arm.6)) || purego

package blockdot

func streamDense([]int32, []uint32, []int8, int) bool { return false }
