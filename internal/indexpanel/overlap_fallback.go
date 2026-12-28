//go:build !armprobe || (overlapprobe && (purego || !arm.6))

package indexpanel

func (*SignedWindow) nativeWindow([]int32, []int8, []uint32, []byte, []byte) bool { return false }
