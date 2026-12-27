//go:build !armprobe && !purego

package indexpanel

//go:noescape
func skipRows(dst *int32, data *byte, w *uint32, rows, count int, seed uint64)

func skipNative(dst []int32, data []byte, w []uint32, m, count int, seed uint64) bool {
	skipRows(&dst[0], &data[0], &w[0], m, count, seed)
	return true
}
