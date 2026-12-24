//go:build arm.6 && !purego

package blockdot

//go:noescape
func formPairs(x, y *int8, dst *uint32, n int)

//go:noescape
func dotNear(buf, items *uint32, n int) int32

func nearPairs(x, y []int8, dst []uint32) {
	n := len(x) / 8
	if n != 0 {
		formPairs(&x[0], &y[0], &dst[0], n)
	}
	scalarPairs(x[8*n:], y[8*n:], dst[8*n:])
}

func nearRow(items, buf []uint32) int32 {
	if len(items) == 0 {
		return 0
	}
	return dotNear(&buf[0], &items[0], len(items))
}
