//go:build !purego && !armprobe

package trittail

import "golang.org/x/sys/cpu"

//go:noescape
func shortThree(dst *int32, data *byte, b *int8, m, k int, lut *byte)

//go:noescape
func smallThree(dst *int32, data *byte, b *int8, m, k int)

func (p *Plan) nativeThree(dst []int32, b []int8, w []uint32) bool {
	if p.k <= 3 && p.m >= 8 && p.mode != masks {
		var lut *byte
		if p.mode != direct {
			lut = &tightThree[0]
		}
		shortThree(&dst[0], &p.data[0], &b[0], p.m, p.k, lut)
		return true
	}
	if p.mode == direct {
		if p.k <= 8 && p.m >= 8 {
			smallThree(&dst[0], &p.data[0], &b[0], p.m, p.k)
			return true
		}
		p.directThree(dst, b)
		return true
	}
	if p.mode == masks {
		return false
	}
	p.stagedThree(dst, b, w)
	return true
}

//go:noescape
func padThree(dst, b *int8, k int)

//go:noescape
func finishThree(dst, prev *int32, src *byte, table *uint32, m, count, flags, extra int)

func (p *Plan) stagedThree(dst []int32, b []int8, w []uint32) {
	var buf [4 * 127]int8
	padThree(&buf[0], &b[0], p.k)
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		t, extra, flags := n, 0, 0
		if start > 0 {
			flags = 1
		}
		if p.mode == five {
			flags |= 4
		}
		if mixed {
			t--
		}
		for j := t - 1; j >= 0; j-- {
			at := (start + j) * p.width
			makeTernary(&w[2*base(p.mode, j)], &buf[4*at], min(p.width, p.k-at))
		}
		if mixed {
			at := (start + t) * p.width
			extra = base(p.mode, t-1) + powers[p.width] - 1
			makeSubsets(&w[2*extra], &buf[4*at], p.k-at, 1)
		}
		if start+n == p.groups {
			finishThree(&dst[0], &dst[p.m], &p.data[p.m*start], &w[0], p.m, t, flags, extra)
		} else {
			scan(&dst[0], &dst[p.m], &p.data[p.m*start], &w[0], p.m, t, flags, 0)
		}
		start += n
	}
}

//go:noescape
func threeMM(dst *int32, data *byte, b, tail *int8, m, groups int)

//go:noescape
func threeDot(dst *int32, data *byte, b, tail *int8, m, groups int)

//go:noescape
func threeWide(dst *int32, data *byte, b, tail *int8, m, groups int)

// Each repeated byte at the beginning of the second load corresponds
// to four zero triples. The scratch is freshly zeroed by the caller.
func prepareThree(b []int8, groups int, tail *[192]int8) {
	if groups <= 2 {
		copy(tail[:], b)
		return
	}
	h := 2
	for 2*h < groups {
		h *= 2
	}
	at := 0
	if h < 16 {
		copy(tail[:], b[:12*h])
		at = 12 * h
	}
	copy(tail[at+12*(2*h-groups):], b[12*h:])
}

func (p *Plan) directThree(dst []int32, b []int8) {
	var tail [192]int8
	prepareThree(b, p.groups, &tail)
	switch {
	case cpu.ARM64.HasI8MM && p.m >= 2:
		threeMM(&dst[0], &p.data[0], &b[0], &tail[0], p.m, p.groups)
	case cpu.ARM64.HasASIMDDP:
		threeDot(&dst[0], &p.data[0], &b[0], &tail[0], p.m, p.groups)
	default:
		threeWide(&dst[0], &p.data[0], &b[0], &tail[0], p.m, p.groups)
	}
}
