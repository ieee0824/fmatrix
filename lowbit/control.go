//go:build benchcontrol

package lowbit

import "math"

// MulGoIndex uses the same dictionary but decodes the indices in Go.
func (p *IndexedLeft) MulGoIndex(c []int32, b *Right, work []int8) error {
	if p.bits == 8 {
		return p.layout.Mul(c, b)
	}
	d := p.cursor()
	if err := p.layout.panels(c, b, work, p.WorkBytes(), d.decodeGo); err != nil {
		return err
	}
	p.restore(c, b.n)
	return nil
}

// CompressLanes varies the parallelism in the paired experiments.
func (l *Left) CompressLanes(lanes int) (*EntropyLeft, error) {
	if lanes != 4 && lanes != 8 && lanes != 16 {
		return nil, ErrShape
	}
	return l.compress(lanes)
}

// MulGoDecode forces the original decoder and uses the same packed product.
func (e *EntropyLeft) MulGoDecode(c []int32, b *Right, work []int8) error {
	return e.multiply(c, b, work, true)
}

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
			x := p.data[i/8*p.pitch*4:]
			y := b.data[j*b.pitch : j*b.pitch+p.k]
			var a [8]int32
			if scaled {
				a = scaledFour(x, y)
			} else {
				a = shiftFour(x, y)
			}
			for r, v := range a {
				c[(i+r)*b.n+j] = v
			}
		}
	}
}

func scaledFour(x, y []int8) (out [8]int32) {
	for block := 0; block < len(y); block += 16 {
		a := x[:64]
		for j, v := range y[block:min(block+16, len(y))] {
			z := int32(v)
			p, q, r, s := a[j], a[16+j], a[32+j], a[48+j]
			out[0] += int32(p&-16) * z
			out[1] += int32(q&-16) * z
			out[2] += int32(r&-16) * z
			out[3] += int32(s&-16) * z
			out[4] += int32(p<<4) * z
			out[5] += int32(q<<4) * z
			out[6] += int32(r<<4) * z
			out[7] += int32(s<<4) * z
		}
		x = x[64:]
	}
	for i := range out {
		out[i] >>= 4
	}
	return
}

func shiftFour(x, y []int8) (out [8]int32) {
	for block := 0; block < len(y); block += 16 {
		a := x[:64]
		for j, v := range y[block:min(block+16, len(y))] {
			z := int32(v)
			p, q, r, s := a[j], a[16+j], a[32+j], a[48+j]
			out[0] += int32(p>>4) * z
			out[1] += int32(q>>4) * z
			out[2] += int32(r>>4) * z
			out[3] += int32(s>>4) * z
			out[4] += int32(p<<4>>4) * z
			out[5] += int32(q<<4>>4) * z
			out[6] += int32(r<<4>>4) * z
			out[7] += int32(s<<4>>4) * z
		}
		x = x[64:]
	}
	return
}
