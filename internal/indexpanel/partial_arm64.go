//go:build !armprobe && !purego

package indexpanel

//go:noescape
func partialARM64(dst *int32, rows *byte, w *uint32, n int, total uint64, mode int)

func partialBlock(w []uint32, seed uint64, delta *uint64, width int) bool {
	return roundBlockNative(w, seed, delta, width, false)
}

func partialNative(dst []int32, rows []byte, w []uint32, total uint64, mode PartialMode) bool {
	partialARM64(&dst[0], &rows[0], &w[0], len(dst)/4, total, int(mode))
	return true
}
