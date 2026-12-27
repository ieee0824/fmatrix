//go:build (!armprobe || radixprobe) && (purego || (!arm64 && !(arm && arm.6)))

package indexpanel

func radixNativeLines(w []uint32, b []int8, data []byte, base uint64) int { return 0 }
func radixNativePatch(dst []int32, b []int8, data []byte) bool            { return false }
