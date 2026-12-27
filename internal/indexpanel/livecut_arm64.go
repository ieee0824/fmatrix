//go:build !armprobe && !purego

package indexpanel

//go:noescape
func liveBuildARM64(w *uint32, b *int8, code *byte)

//go:noescape
func liveRowsARM64(dst *int32, rows *byte, w *uint32, n, width int)

func liveNativeBuild(w []uint32, b []int8, code []byte) bool {
	liveBuildARM64(&w[0], &b[0], &code[0])
	return true
}
func liveNativeScan(dst []int32, w []uint32, rows []byte, width int) bool {
	liveRowsARM64(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
