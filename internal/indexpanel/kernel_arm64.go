//go:build !purego

package indexpanel

//go:noescape
func tableRows(dst *int32, table *int8, codes *byte, desc *panel, blocks, count, wide int)

//go:noescape
func indexRows(dst *int32, b *int8, cols *byte, rows, degree int)

func mulBlocks(dst []int32, table []int8, codes []byte, desc []panel, blocks int, wide bool) int {
	w := 0
	if wide {
		w = 1
	}
	tableRows(&dst[0], &table[0], &codes[0], &desc[0], blocks, len(desc), w)
	return blocks * 32
}

func directRows(dst []int32, b []int8, columns []byte, m, d int) bool {
	indexRows(&dst[0], &b[0], &columns[0], m, d)
	return true
}
