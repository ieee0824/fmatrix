//go:build (!arm64 || purego) && (!armprobe || (statesprobe && (!arm.6 || purego)))

package indexpanel

func stateAppendNative(w []uint32, b []int8, cols, prog []byte) int {
	return stateAppendGo(w, b, cols, prog)
}
func stateRowsNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int { return 0 }

func stateAppendSeeded(w []uint32, b []int8, cols, prog []byte, seed uint64) int {
	return stateAppendSeededGo(w, b, cols, prog, seed)
}
