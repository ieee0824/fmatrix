//go:build (!armprobe || paintprobe) && (purego || !arm64)

package indexpanel

func (p *PlusPlan) nativePlus(dst []int32, b []int8, work []uint32) bool { return false }
