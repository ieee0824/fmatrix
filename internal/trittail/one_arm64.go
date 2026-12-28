//go:build !purego && !armprobe

package trittail

import "golang.org/x/sys/cpu"

//go:noescape
func oneDot(dst *int32, data *byte, b, tail *int8, m, groups int)

//go:noescape
func oneWide(dst *int32, data *byte, b, tail *int8, m, groups int)

// prepareOne closes the last power-of-two packet with right-hand zeros.
// Repeated left bytes then have weight zero in their second occurrence.
func prepareOne(b []int8, groups int, tail *[64]int8) {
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
		copy(tail[:], b[:4*h])
		at = 4 * h
	}
	copy(tail[at+4*(2*h-groups):], b[4*h:])
}

func directOne(dst []int32, data []byte, b []int8, m, k int) {
	groups := (k + 3) / 4
	var tail [64]int8
	prepareOne(b, groups, &tail)
	if cpu.ARM64.HasASIMDDP {
		oneDot(&dst[0], &data[0], &b[0], &tail[0], m, groups)
	} else {
		oneWide(&dst[0], &data[0], &b[0], &tail[0], m, groups)
	}
}

//go:noescape
func oneTernary(dst *int16, b *int8, width int)

//go:noescape
func oneExtra(dst *int16, b *int8, width int)

//go:noescape
func scanOne(dst *int32, src *byte, table *int16, m, count, flags, extra int)

func (p *Plan) stagedOne(dst []int32, b []int8, w []int16) {
	if p.mode == masks {
		p.onePortable(dst, b, w)
		return
	}
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		t, extra, flags := n, 0, 0
		if mixed {
			t--
		}
		if start != 0 {
			flags = 1
		}
		if p.mode == five {
			flags |= 2
		}
		for j := t - 1; j >= 0; j-- {
			at := (start + j) * p.width
			oneTernary(&w[base(p.mode, j)], &b[at], min(p.width, p.k-at))
		}
		if mixed {
			extra = base(p.mode, t-1) + powers[p.width] - 1
			at := (start + t) * p.width
			oneExtra(&w[extra], &b[at], p.k-at)
		}
		scanOne(&dst[0], &p.data[start*p.m], &w[0], p.m, t, flags, extra)
		start += n
	}
}
