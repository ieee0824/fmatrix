//go:build (!arm64 || purego) && !armprobe

package indexpanel

func jointBuildNative([]uint32, []int8, []byte, int) bool     { return false }
func jointScanNative([]int32, []uint32, []byte, int, int) int { return 0 }
