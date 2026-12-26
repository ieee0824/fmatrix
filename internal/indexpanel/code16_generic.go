//go:build (!arm64 || purego) && (!armprobe || code16probe)

package indexpanel

func codeDirectNative([]int32, []int8, []uint32, []byte, CodeMode) bool { return false }
func codeBuildNative([]uint32, []int8, bool) bool                       { return false }
func codeScanNative([]int32, []uint32, []byte, CodeMode) int            { return 0 }
