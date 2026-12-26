//go:build !armprobe && !purego

package indexpanel

//go:noescape
func gatherManyBytes(dst *int32, src *byte, w *uint32, base *int, pairs, n int)

func stateManyNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int {
	if d.fields <= 3 || len(dst) < 8 {
		return stateRowsNative(dst, w, rows, d)
	}
	pairs := len(dst) / 8
	gatherManyBytes(&dst[0], &rows[0], &w[0], &d.base[0], pairs, d.fields)
	return 2 * pairs
}
