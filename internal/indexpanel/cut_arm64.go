//go:build !armprobe && !purego

package indexpanel

//go:noescape
func cutLUTAsm(dst *int32, rows *byte, w *uint32, n, width int)

func cutLUTNative(dst []int32, w []uint32, rows []byte, width int) bool {
	cutLUTAsm(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}

//go:noescape
func cutBuildAsm(w *uint32, b *int8, cols, parents *byte, k int)

//go:noescape
func cutRowsAsm(dst *int32, rows *byte, w *uint32, n, width int)

//go:noescape
func cutTripleAsm(dst *int32, rows *byte, w *uint32, n, tagged int)

func cutNativeBuild(w []uint32, b []int8, cols, parents []byte) bool {
	cutBuildAsm(&w[0], &b[0], &cols[0], &parents[0], len(cols))
	return true
}
func cutNativeScan(dst []int32, w []uint32, rows []byte, width int) bool {
	cutRowsAsm(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
func cutNativeTriple(dst []int32, w []uint32, rows []byte, tagged bool) bool {
	flag := 0
	if tagged {
		flag = 1
	}
	cutTripleAsm(&dst[0], &rows[0], &w[0], len(dst)/4, flag)
	return true
}
