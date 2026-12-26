//go:build !armprobe && !purego

package indexpanel

//go:noescape
func scaledLanes(dst *int32, data *byte, work *uint32, rows int, desc *uint32, scale uint32)

//go:noescape
func scaledDigits(dst *int32, data *byte, work *uint32, rows int, desc *uint32, scale uint32, correction int64)

func (p *ScaledHoles) scan(dst []int32, w []uint32, carry int64) int {
	n := p.h.m / 8 * 8
	if n > 0 {
		scale := scale7
		if p.fast {
			scale = scale6
		}
		if p.h.six {
			scaledDigits(&dst[0], &p.h.data[0], &w[0], n, &p.desc[0], scale, carry)
		} else {
			scaledLanes(&dst[0], &p.h.data[0], &w[0], n, &p.desc[0], scale)
		}
	}
	return n
}
