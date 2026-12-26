//go:build !armprobe && !purego

package indexpanel

//go:noescape
func subsetFill(out, low, high *uint32, codes *uint16, count int)

//go:noescape
func subsetRows(dst *int32, data *byte, first, second, third *uint32, count, width int)

func subsetFillNative(out, low, high []uint32, codes []uint16) bool {
	subsetFill(&out[0], &low[0], &high[0], &codes[0], len(codes))
	return true
}

func subsetRowsNative(dst []int32, data []byte, w []uint32, at [3]int, m, q int) int {
	if q < 16 || q > 42 {
		return 0
	}
	batch := 8
	if q%2 == 0 {
		batch = 4
	}
	if q >= 32 && q%4 == 0 {
		batch = 2
	}
	count := m / batch
	if count != 0 {
		subsetRows(&dst[0], &data[0], &w[0], &w[2*at[1]], &w[2*at[2]], count, q)
	}
	return count * batch
}
