//go:build !armprobe || (braidprobe && (purego || !arm.6))

package indexpanel

func (*Braid) nativeBraid([]int32, []int8, []uint32) (uint32, bool) { return 0, false }
