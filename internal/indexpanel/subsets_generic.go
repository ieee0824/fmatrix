//go:build !armprobe && (purego || !arm64)

package indexpanel

func subsetFillNative([]uint32, []uint32, []uint32, []uint16) bool     { return false }
func subsetRowsNative([]int32, []byte, []uint32, [3]int, int, int) int { return 0 }

func runFillNative([]uint32, []uint32, []uint32, []uint32, []byte, []uint32) bool { return false }
func orbitNative(byte, []uint32, []int8, []byte, byte, int) bool                  { return false }
