//go:build !armprobe && (purego || !arm64)

package indexpanel

func holeTableNative([]uint32, []uint16, *[32]uint64, uint64) bool { return false }
func (p *Holes) holeNative([]int32, []uint32, int64) int           { return 0 }
