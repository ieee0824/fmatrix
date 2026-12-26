//go:build (!arm64 && !(arm && arm.6 && armprobe)) || purego

package indexpanel

func mulBlocks([]int32, []int8, []byte, []panel, int, bool) int { return 0 }
func directRows([]int32, []int8, []byte, int, int) bool         { return false }
