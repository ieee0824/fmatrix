//go:build (!arm64 || purego) && (!armprobe || matchprobe)

package indexpanel

func (*Matched) columnBlocks([]int32, []int8) int { return 0 }
