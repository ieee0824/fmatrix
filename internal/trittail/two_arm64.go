//go:build !purego && !armprobe

package trittail

import "golang.org/x/sys/cpu"

//go:noescape
func twoDot(dst *int32, data *byte, b, tail *int8, m, groups int)

//go:noescape
func twoWide(dst *int32, data *byte, b, tail *int8, m, groups int)

func prepareTwo(b []int8, groups int, tail *[128]int8) {
	h := 0
	switch {
	case groups > 16:
		h = 16
	case groups > 8:
		h = 8
	case groups > 4:
		h = 4
	case groups > 2:
		h = 2
	default:
		copy(tail[:], b)
		return
	}
	at := 0
	if h < 16 {
		copy(tail[:], b[:8*h])
		at = 8 * h
	}
	copy(tail[at+8*(2*h-groups):], b[8*h:])
}

func directTwo(dst []int32, data []byte, b []int8, m, k int) {
	groups := (k + 3) / 4
	var tail [128]int8
	prepareTwo(b, groups, &tail)
	if cpu.ARM64.HasASIMDDP {
		twoDot(&dst[0], &data[0], &b[0], &tail[0], m, groups)
	} else {
		twoWide(&dst[0], &data[0], &b[0], &tail[0], m, groups)
	}
}

//go:noescape
func makeTwoTernary(dst *uint32, b *int8, width int)

//go:noescape
func scanTwo(dst, prev *int32, src *byte, table *uint32, m, count, flags, extra int)

//go:noescape
func makeTwoExtra(dst *uint32, b *int8, width int)

func (p *Plan) stagedTwo(dst []int32, b []int8, w []uint32) {
	if p.mode == masks {
		p.twoPortable(dst, b, w)
		return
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
		if p.mode == five {
			flags |= 4
		}
		if mixed {
			t--
		}
		for j := t - 1; j >= 0; j-- {
			at := (start + j) * p.width
			makeTwoTernary(&w[base(p.mode, j)], &b[2*at], min(p.width, p.k-at))
		}
		if mixed {
			extra = base(p.mode, t-1) + powers[p.width] - 1
			at := (start + t) * p.width
			makeTwoExtra(&w[extra], &b[2*at], p.k-at)
		}
		scanTwo(&dst[0], &dst[p.m], &p.data[p.m*start], &w[0], p.m, t, flags, extra)
		start += n
	}
}
