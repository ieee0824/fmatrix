//go:build (!arm64 || purego) && !armprobe

package indexpanel

func codeDirectNative([]int32, []int8, []uint32, []byte, CodeMode) bool { return false }
func codeBuildNative([]uint32, []int8, CodeMode) bool                   { return false }
func codeScanNative([]int32, []uint32, []byte, CodeMode) int            { return 0 }

func codeSlotsNative([]int32, []int8, []uint32, []byte, int) bool { return false }
