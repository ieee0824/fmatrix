//go:build !armprobe && (purego || !arm64)

package indexpanel

func maskStreamRun([]int32, []byte, []uint32, int, int, int) int { return 0 }
