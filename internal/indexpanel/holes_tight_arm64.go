//go:build !armprobe && !purego

package indexpanel

//go:noescape
func tightLanes(dst *int32, data *byte, work *uint32, rows, width int)

//go:noescape
func tightDigits(dst *int32, data *byte, work *uint32, rows, width int, correction int64)

func (p *TightHoles) tightNative(dst []int32, w []uint32, carry int64) int {
	done := p.h.m / 8 * 8
	if done != 0 {
		if p.h.six {
			tightDigits(&dst[0], &p.h.data[0], &w[0], done, p.width, carry)
		} else {
			tightLanes(&dst[0], &p.h.data[0], &w[0], done, p.width)
		}
	}
	return done
}
