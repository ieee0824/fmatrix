//go:build arm.6 && !purego

package blockdot

//go:noescape
func cellAC(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cellAB(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cellAD(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cell16(src *int8, dst *uint32, n int, order *byte)

//go:noescape
func cell4(src *int8, dst *uint32, n int, order *byte)

func (a *Cell4) ordered(dst []int32, b []int8, w []uint32) error {
	n := len(b) / 16
	if n != 0 {
		src := alignedCells(b[:16*n], w)
		codes := a.order.codes
		switch a.order.shift {
		case 0:
			cell4(&src[0], &w[0], n, &codes[0])
		case 2:
			cell16(&src[0], &w[0], n, &codes[0])
		default:
			switch codes[0] {
			case 1:
				cellAB(&src[0], &w[0], n, &codes[0])
			case 2:
				cellAD(&src[0], &w[0], n, &codes[0])
			default:
				cellAC(&src[0], &w[0], n, &codes[0])
			}
		}
	}
	a.order.right16(b, w, n)
	return a.p.Mul4(dst, w)
}
