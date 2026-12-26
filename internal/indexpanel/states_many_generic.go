//go:build !armprobe && (!arm64 || purego)

package indexpanel

func stateManyNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int { return 0 }
