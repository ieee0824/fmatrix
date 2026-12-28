//go:build !armprobe || (arborprobe && (purego || !arm.6))

package indexpanel

func (*Arbor) nativeArbor([]int32, []int8, []uint32, []byte, []byte, []byte, []byte, ArborMode) bool {
	return false
}
