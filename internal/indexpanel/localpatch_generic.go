//go:build (!armprobe && (!arm64 || purego)) || (localpatchprobe && (!arm.6 || purego) && armprobe)

package indexpanel

func localScanNative([]int32, []uint32, []byte, []byte) bool        { return false }
func localAddNative([]int32, []int8, []uint32, []byte, []byte) bool { return false }
