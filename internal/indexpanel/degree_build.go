//go:build !armprobe

package indexpanel

func degreeBlocks(b []int8, w []uint32, q, stride int) bool { return quotaNative(b, w) }
