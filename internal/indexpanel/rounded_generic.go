//go:build !armprobe && (purego || !arm64)

package indexpanel

func roundBlockNative([]uint32, uint64, *uint64, int, bool) bool { return false }
func (*Rounded) scanNative([]int32, []uint32) int                { return 0 }
func RoundedRDMAvailable() bool                                  { return false }
