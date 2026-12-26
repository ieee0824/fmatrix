//go:build !armprobe && !purego

package indexpanel

//go:noescape
func lookupLanes(dst *int32, data *byte, work *uint32, rows int, partners *uint16)

//go:noescape
func lookupDigits(dst *int32, data *byte, work *uint32, rows int, partners *uint16, correction int64)

//go:noescape
func blockLanes(dst *int32, data *byte, work *uint32, rows int, partners *byte)

//go:noescape
func blockDigits(dst *int32, data *byte, work *uint32, rows int, partners *byte, correction int64)

func (p *LookupHoles) scan(dst []int32, w []uint32, carry int64) int {
	n := p.h.m / 8 * 8
	if n > 0 {
		if p.blocks {
			if p.h.six {
				blockDigits(&dst[0], &p.h.data[0], &w[0], n, &blockSecond[0], carry)
			} else {
				blockLanes(&dst[0], &p.h.data[0], &w[0], n, &blockSecond[0])
			}
		} else if p.h.six {
			lookupDigits(&dst[0], &p.h.data[0], &w[0], n, &lookupSecond[0], carry)
		} else {
			lookupLanes(&dst[0], &p.h.data[0], &w[0], n, &lookupSecond[0])
		}
	}
	return n
}
