//go:build !armprobe && !purego

package indexpanel

//go:noescape
func compactResults(out, table *uint32, data *byte, rows, stride, second int)

//go:noescape
func indexedResults(dst *int32, products *uint32, codes *byte, rows, width int)

func uniqueNative(dst []int32, table, products []uint32, p *UniqueHoles) bool {
	q := p.base
	compactResults(&products[0], &table[0], &q.data[0], q.m, q.stride, q.second)
	indexedResults(&dst[0], &products[0], &p.codes[0], p.m, p.width)
	return true
}
