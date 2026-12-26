//go:build (!arm64 || purego) && (!armprobe || statesprobe)

package indexpanel

func stateAppendNative(w []uint32, b []int8, cols, prog []byte) int {
	return stateAppendGo(w, b, cols, prog)
}
func stateRowsNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int { return 0 }
