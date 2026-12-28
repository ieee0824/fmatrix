//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// PackTritDirect builds the exact natural-order dictionary representation
// for a plan with no updates. A LUT can reorder the columns even when there
// are no updates. Such a layout must still pass through PackTritBook.
func PackTritDirect(a []int8, m int, dual bool, size int) (*TritBook, error) {
	if m < 1 || m > 4096 || len(a) != 128*m || size < m || size > 258*m {
		return nil, ErrShape
	}
	for _, v := range a {
		if uint8(v+1) > 2 {
			return nil, ErrShape
		}
	}
	p := &TritBook{m: m, slots: 128, dual: dual, data: make([]byte, size)}
	if !tritDirect(p.data, a, m, dual) {
		return nil, ErrShape
	}
	return p, nil
}
