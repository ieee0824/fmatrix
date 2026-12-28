//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// tritDirect builds a natural-column body with no update commands. The caller
// has validated every trit and provides disjoint slices. The LUT variant can
// reorder columns even without updates and must still check its hints.
func tritDirect(dst []byte, a []int8, m int, dual bool) bool {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return false
	}
	headers := m
	if !dual {
		headers += m
	}
	n := len(dst) - headers
	if n < 0 || n > 256*m || n&1 != 0 {
		return false
	}
	if dual {
		return tritDirectDual(dst, a, m)
	}
	return tritDirectSplitGo(dst, a, m)
}

func tritDirectDualGo(dst []byte, a []int8, m int) bool {
	lo, end := 0, len(dst)-m
	for i := range m {
		start := lo
		for j, v := range a[128*i : 128*(i+1)] {
			if v == 0 {
				continue
			}
			if lo == end {
				return false
			}
			dst[lo], dst[lo+1] = byte(j<<4)|(byte(v)&8), byte(j>>4)
			lo += 2
		}
		dst[len(dst)-1-i] = byte(128 - (lo-start)/2)
	}
	return lo == end
}

// Positive offsets precede negative offsets within each row. Buffer only the
// latter so the input is read once and the output is written sequentially.
func tritDirectSplitGo(dst []byte, a []int8, m int) bool {
	var negative [128]uint16
	lo, end := 0, len(dst)-2*m
	for i := range m {
		start, n := lo, 0
		for j, v := range a[128*i : 128*(i+1)] {
			if v < 0 {
				negative[n] = uint16(j) << 3
				n++
			} else if v > 0 {
				if lo == end {
					return false
				}
				dst[lo], dst[lo+1] = byte(j<<3), byte(j>>5)
				lo += 2
			}
		}
		if end-lo < 2*n {
			return false
		}
		dst[len(dst)-1-2*i], dst[len(dst)-2-2*i] = byte(128-(lo-start)/2), byte(128-n)
		for _, off := range negative[:n] {
			dst[lo], dst[lo+1] = byte(off), byte(off>>8)
			lo += 2
		}
	}
	return lo == end
}
