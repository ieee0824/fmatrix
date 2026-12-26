//go:build (!armprobe && (!arm64 || purego)) || (suffixprobe && (!arm.6 || purego) && armprobe)

package indexpanel

func suffixNative([]int32, []uint32, []byte, []byte, SuffixMode) bool { return false }
