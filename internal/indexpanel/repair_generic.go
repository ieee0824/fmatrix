//go:build !armprobe && (purego || !arm64)

package indexpanel

func (*Repaired) correctNative([]int32, []int8) bool { return false }

func addResidualNative([]int32, []uint32, []uint32) bool { return false }
