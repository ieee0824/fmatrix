//go:build (purego || !arm64) && (!armprobe || streamprobe)

package indexpanel

func streamNativeBlocks([]uint32, []int8, []byte, uint64, bool) int       { return 0 }
func streamNativePlain([]uint32, []int8, []byte, uint64, bool) int        { return 0 }
func streamNativePatch([]int32, []int8, []byte, bool, StreamPatches) bool { return false }
