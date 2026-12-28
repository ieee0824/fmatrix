//go:build !purego && !armprobe

package trittail

// Each index is the three-trit base-3 ordinal. The value is the same
// three coefficients in signed two-bit fields, low pair first.
var tightThree = [32]byte{
	0, 1, 3, 4, 5, 7, 12, 13, 15,
	16, 17, 19, 20, 21, 23, 28, 29, 31,
	48, 49, 51, 52, 53, 55, 60, 61, 63,
}

//go:noescape
func shortOne(dst *int32, data *byte, b *int8, m, k int, lut *byte)

//go:noescape
func shortTwo(dst *int32, data *byte, b *int8, m, k int, lut *byte)

//go:noescape
func shortFour(dst *int32, data *byte, b *int8, m, k int, lut *byte)

func (p *Plan) short(dst []int32, b []int8, n int) bool {
	if p.k > 3 || p.m < 16 || p.mode == masks {
		return false
	}
	var lut *byte
	if p.mode != direct {
		lut = &tightThree[0]
	}
	switch n {
	case 1:
		shortOne(&dst[0], &p.data[0], &b[0], p.m, p.k, lut)
	case 2:
		shortTwo(&dst[0], &p.data[0], &b[0], p.m, p.k, lut)
	case 4:
		shortFour(&dst[0], &p.data[0], &b[0], p.m, p.k, lut)
	default:
		return false
	}
	return true
}
