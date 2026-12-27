//go:build !armprobe && (!arm64 || purego)

package indexpanel

func liveNativeBuild([]uint32, []int8, []byte) bool      { return false }
func liveNativeScan([]int32, []uint32, []byte, int) bool { return false }
