//go:build benchcontrol

package lowbit

import "math"

// Extracted uses a conventional two's complement nibble for both
// rows. This control is built only for the paired experiments.
// Dimensions are shared with the matched 8-bit control. Require
// eight whole rows and a safe *16 dot before its final right shift.
type Extracted struct {
	m, k, pitch int
	data        []int8
}

func (a *Left) Conventional() (*Extracted, error) {
	if a.m%8 != 0 || a.width != 4 {
		return nil, ErrShape
	}
	if a.k > math.MaxInt32>>14 {
		return nil, ErrRange
	}
	p := &Extracted{m: a.m, k: a.k, pitch: a.pitch, data: make([]int8, len(a.data))}
	for i, v := range a.data {
		p.data[i] = v ^ 8
	}
	return p, nil
}

func (p *Extracted) Bytes() int64   { return int64(len(p.data)) }
func (p *Extracted) WorkBytes() int { return 2 * len(p.data) }

func (p *Extracted) check(c []int32, b *Right) bool {
	return p.k == b.k && b.width == 8 && b.pitch == p.pitch && p.m <= math.MaxInt32/b.n && len(c) == p.m*b.n
}

// Mul extracts both rows. Scaled keeps both digits shifted left by
// four and normalizes only after the reduction.
func (p *Extracted) Mul(c []int32, b *Right, scaled bool) error {
	if !p.check(c, b) {
		return ErrShape
	}
	if !p.direct(c, b, scaled) {
		p.portable(c, b, scaled)
	}
	return nil
}

// ExpandMul performs one complete conversion to the exact same
// layout as PackLeft(..., 8) on each call. Buffer reuse is allowed.
func (p *Extracted) ExpandMul(c []int32, b *Right, work []int8) error {
	if !p.check(c, b) || len(work) < p.WorkBytes() {
		return ErrShape
	}
	if !p.expand(work) {
		for i, v := range p.data {
			pos := i/64*128 + i%64
			work[pos] = v >> 4
			work[pos+64] = (v << 4) >> 4
		}
	}
	a := Left{m: p.m, k: p.k, width: 8, pitch: p.pitch, data: work[:p.WorkBytes()]}
	return a.Mul(c, b)
}

func (p *Extracted) portable(c []int32, b *Right, scaled bool) {
	for i := 0; i < p.m; i += 8 {
		for j := range b.n {
			var a [8]int32
			for t, v := range b.data[j*b.pitch : j*b.pitch+p.k] {
				h := i/8*p.pitch*4 + t/16*64 + t%16
				for r := range 4 {
					word := p.data[h+16*r]
					hi, lo := word&-16, word<<4
					if !scaled {
						hi >>= 4
						lo >>= 4
					}
					a[r] += int32(hi) * int32(v)
					a[r+4] += int32(lo) * int32(v)
				}
			}
			for r, v := range a {
				if scaled {
					v >>= 4
				}
				c[(i+r)*b.n+j] = v
			}
		}
	}
}
