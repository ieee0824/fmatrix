//go:build !armprobe && !purego

package indexpanel

//go:noescape
func tightLanes(dst *int32, data *byte, work *uint32, rows, width int)

//go:noescape
func tightDigits(dst *int32, data *byte, work *uint32, rows, width int, correction int64)

//go:noescape
func orbitLanes(dst *int32, data *byte, work *uint32, rows int, descriptors *uint16)

//go:noescape
func orbitDigits(dst *int32, data *byte, work *uint32, rows int, descriptors *uint16, correction int64)

func (p *TightHoles) tightNative(dst []int32, w []uint32, carry int64) int {
	done := p.h.m / 8 * 8
	if done != 0 {
		if p.width == 17 {
			if p.h.six {
				orbitDigits(&dst[0], &p.h.data[0], &w[0], done, &orbitWords[0], carry)
			} else {
				orbitLanes(&dst[0], &p.h.data[0], &w[0], done, &orbitWords[0])
			}
		} else if p.h.six {
			tightDigits(&dst[0], &p.h.data[0], &w[0], done, p.width, carry)
		} else {
			tightLanes(&dst[0], &p.h.data[0], &w[0], done, p.width)
		}
	}
	return done
}
