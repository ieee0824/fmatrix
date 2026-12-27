//go:build !armprobe && (purego || !arm64)

package indexpanel

func skipNative([]int32, []byte, []uint32, int, int, uint64) bool { return false }
