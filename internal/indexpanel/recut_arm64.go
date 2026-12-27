//go:build !armprobe && !purego

package indexpanel

//go:noescape
func recutRulesARM64(w *uint32, program *byte, n int)

//go:noescape
func recutRowsARM64(dst *int32, rows *byte, w *uint32, n, width int)

func recutNativeRules(w []uint32, program []byte) bool {
	recutRulesARM64(&w[0], &program[0], len(program)/3)
	return true
}
func recutNativeScan(dst []int32, w []uint32, rows []byte, width int, paged bool) bool {
	if paged {
		width = -1
	}
	recutRowsARM64(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
