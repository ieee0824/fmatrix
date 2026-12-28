//go:build arm.6 && armprobe && grayprobe && maskprobe && walkprobe && digit3probe && bookprobe && tritprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var GrayNames = [...]string{"dense", "csr", "raw", "ref2", "ref4", "mix2", "mix4", "tile2", "tile4", "mask2", "mask4", "skip2", "skip4", "walk2", "walk4", "walk20", "delta2", "delta4", "tri2", "tri4"}

// The monitor validates the complete original Book frame. New readers
// consume only the original ternary A. All hints are for the controls.
func PrepareGray(id int, a []int8, m, k int, h []byte) (Plan, error) {
	if id < 0 || id >= len(GrayNames) || m < 1 || m > 4096 || k != 128 || len(a) != m*128 || len(h) < 320 || len(h) > 1<<20 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2:
		return PrepareBook(id, a, m, k, h)
	case 3, 4, 5, 6:
		return PrepareBook(id+2, a, m, k, h)
	case 7, 8:
		return PrepareBook(id+9, a, m, k, h)
	case 9:
		return indexpanel.PackTritMasks2(a, m, k)
	case 10:
		return indexpanel.PackTritMasks(a, m, k)
	case 11:
		return indexpanel.PackTritSkip2(a, m, k)
	case 12:
		return indexpanel.PackTritSkip(a, m, k)
	case 13:
		return indexpanel.PackTritWalk(a, m, k, 3)
	case 14:
		return indexpanel.PackTritWalk(a, m, k, 6)
	case 15:
		return indexpanel.PackTritWalk(a, m, k, 32)
	default:
		return indexpanel.PackTritDigits(a, m, k, id&1 == 0, id < 18)
	}
}
