//go:build !purego && !armprobe

package trittail

// The plan owns the only source of row selectors. Native tables are four
// independent signed halfwords, not the linear encoding of the Go fallback.
//
//go:noescape
func makeTernary(dst *uint32, b *int8, width int)

//go:noescape
func makeSubsets(dst *uint32, b *int8, width, shared int)

//go:noescape
func scan(dst, prev *int32, src *byte, table *uint32, m, count, flags, extra int)

//go:noescape
func directRows(dst *int32, src *byte, b *int8, m, k int)

func (p *Plan) native(dst []int32, b []int8, w []uint32) bool {
	if p.mode == direct {
		directRows(&dst[0], &p.data[0], &b[0], p.m, p.k)
		return true
	}
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		t, extra, flags := n, 0, 0
		if start > 0 {
			flags = 1
		}
		if start+n == p.groups {
			flags |= 2
		}
		if p.mode == masks {
			flags |= 8
			for j := range n {
				at := 4 * (start + j)
				makeSubsets(&w[32*j], &b[4*at], min(4, p.k-at), 0)
			}
		} else {
			if p.mode == five {
				flags |= 4
			}
			if mixed {
				t--
			}
			for j := t - 1; j >= 0; j-- {
				at := (start + j) * p.width
				makeTernary(&w[2*base(p.mode, j)], &b[4*at], min(p.width, p.k-at))
			}
			if mixed {
				extra = base(p.mode, t-1) + powers[p.width] - 1
				at := (start + t) * p.width
				makeSubsets(&w[2*extra], &b[4*at], p.k-at, 1)
			}
		}
		scan(&dst[0], &dst[2*p.m], &p.data[p.m*start], &w[0], p.m, t, flags, extra)
		start += n
	}
	return true
}
