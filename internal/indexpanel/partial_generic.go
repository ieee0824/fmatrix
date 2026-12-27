//go:build !armprobe && (purego || !arm64)

package indexpanel

func partialBlock([]uint32, uint64, *uint64, int) bool                  { return false }
func partialNative([]int32, []byte, []uint32, uint64, PartialMode) bool { return false }
