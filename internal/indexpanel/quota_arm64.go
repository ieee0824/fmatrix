//go:build !armprobe && !purego

package indexpanel

func quotaNative([]int8, []uint32) bool { return true }
