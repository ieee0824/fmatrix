//go:build benchcontrol

package lowbit

import "math"

// ConventionalTile uses the same 8-element blocks with two ordinary
// signed nibbles for comparison. The matrix instruction sees each
// digit multiplied by 16, then the complete dot is shifted back.
func (l *TileLeft) ConventionalTile() (*TileLeft, error) {
	if l == nil || l.width != 4 || l.scaled {
		return nil, ErrWidth
	}
	z := *l
	z.scaled = true
	z.data = make([]int8, len(l.data))
	for i, p := range l.data {
		z.data[i] = p ^ 8
	}
	return &z, nil
}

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

// ScaledControl is a matched 16x control for full strip inputs.
type ScaledControl struct{ base *ScaledLeft }

func (e *Extracted) WithScales(group int, scales []float32) (*ScaledControl, error) {
	if group%16 != 0 || e.k%16 != 0 {
		return nil, ErrShape
	}
	l := Left{m: e.m, k: e.k, pitch: e.pitch, width: 4, data: e.data}
	s, err := l.WithScales(group, scales)
	if err != nil {
		return nil, err
	}
	return &ScaledControl{base: s}, nil
}

func (p *ScaledControl) Quad() (*ScaledControl, error) {
	s, err := p.base.Quad()
	if err != nil {
		return nil, err
	}
	return &ScaledControl{s}, nil
}

func (p *ScaledControl) Bytes() int64 { return p.base.Bytes() }

func (p *ScaledControl) MulVec(dst []float32, x []int8) error {
	s := p.base
	l := s.layout
	if l.m != len(dst) || l.k != len(x) {
		return ErrShape
	}
	if p.native(dst, x) {
		return nil
	}
	for i := 0; i < l.m; i += 8 {
		var y [8]float32
		for g := range s.groups {
			start := g * s.group
			n := min(s.group, l.k-start)
			data := l.data[(i/8*l.pitch+start)*4:]
			var dot [8]int32
			if s.quad {
				for j, v := range x[start : start+n] {
					for r := range 4 {
						b := data[j/4*16+4*r+j%4]
						dot[r] += int32(b>>4) * int32(v)
						dot[r+4] += int32((b<<4)>>4) * int32(v)
					}
				}
			} else {
				dot = scaledFour(data, x[start:start+n])
			}
			for r, v := range dot {
				y[r] += float32(float32(v) * s.scales[i*s.groups+g*8+r])
			}
		}
		copy(dst[i:i+8], y[:])
	}
	return nil
}

// MulVecSplit keeps one call per strip and group, with exactly the
// same dot kernel, scaling order and conversions as the fused loop.
func (s *ScaledLeft) MulVecSplit(dst []float32, x []int8, sums []int32) error {
	if s.index != nil || s.entropy != nil || len(dst) != s.layout.m || len(x) != s.layout.k {
		return ErrShape
	}
	_, count := s.Workspace()
	if len(sums) < count {
		return ErrWorkspace
	}
	for g := range count {
		start := g * s.group
		sums[g] = vectorSum(x[start : start+min(s.group, len(x)-start)])
	}
	s.separate(dst, s.layout.data, x, sums, s.scales, 0)
	return nil
}

// MulVariant varies only the inner product dependency chains or the
// number of groups unrolled. The fixed-width layout is mandatory.
func (s *ScaledLeft) MulVariant(dst []float32, x []int8, mode int) error {
	if !s.balanced || s.entropy != nil || s.index != nil || s.layout.m != len(dst) || s.layout.k != len(x) || len(dst)%8 != 0 || len(x)%16 != 0 || s.group%16 != 0 {
		return ErrShape
	}
	if s.quad && mode != 2 && mode != 1 || !s.quad && (mode != 32 || s.group != 32) {
		return ErrShape
	}
	if s.variant(dst, x, mode) {
		return nil
	}
	return s.MulVec(dst, x, nil, nil)
}

func (p *ScaledControl) FixedConversion(dst []float32, x []int8) error {
	s := p.base
	if s.quad || len(dst) != s.layout.m || len(x) != s.layout.k {
		return ErrShape
	}
	if s.variant(dst, x, -4) {
		return nil
	}
	return p.MulVec(dst, x)
}

func (p *ScaledControl) Mul32(dst []float32, x []int8) error {
	s := p.base
	if s.group != 32 || s.quad || len(dst) != s.layout.m || len(x) != s.layout.k {
		return ErrShape
	}
	if s.variant(dst, x, -32) {
		return nil
	}
	return p.MulVec(dst, x)
}

// ExplicitSegments is the same operator with an additional width
// code per interval. Only the source of the loop bound changes.
type ExplicitSegments struct {
	base  *SegmentedLeft
	codes []uint8
}

func (p *SegmentedLeft) Explicit() *ExplicitSegments {
	q := &ExplicitSegments{p, make([]uint8, len(p.scale)/8)}
	for i := range q.codes {
		q.codes[i] = signCode(p.scale[8*i:])
	}
	return q
}
func (q *ExplicitSegments) Bytes() int64                         { return q.base.Bytes() + int64(len(q.codes)) }
func (q *ExplicitSegments) MulVec(dst []float32, x []int8) error { return q.base.mul(dst, x, q.codes) }

// MulFull uses the whole packed byte and the upper digit at all lengths.
// This keeps the previous control available after changing MulVec.
func (p *SegmentedLeft) MulFull(dst []float32, x []int8) error {
	return p.mul(dst, x, nil)
}

// MulShort uses the alternative lower-digit identity on groups up to
// limit elements. Scaled lower products fit through 131072 columns.
func (p *SegmentedLeft) MulShort(dst []float32, x []int8, limit int) error {
	if p.m == 0 || p.m != len(dst) || p.k != len(x) {
		return ErrShape
	}
	if limit < 0 || limit > 1<<17 || limit%16 != 0 {
		return ErrRange
	}
	return p.apply(dst, x, nil, limit)
}

// ReferenceIndex selects the original four-shift literal scan while
// retaining exactly the same code, dictionary and row permutation.
func (p *IndexedLeft) ReferenceIndex() *IndexedLeft {
	if p.local || p.literal == nil {
		return p
	}
	q := *p
	q.originalScan = true
	return &q
}

// MulRankIndex changes only the scan on vectors carrying literals.
// It leaves dictionary choice, panel layout and the product unchanged.
func (p *IndexedLeft) MulRankIndex(c []int32, b *Right, work []int8, word bool) error {
	if p.bits == 8 {
		return p.layout.Mul(c, b)
	}
	d := p.cursor()
	if err := p.layout.panels(c, b, work, p.WorkBytes(), func(out []int8) {
		d.decodeRanks(out, word)
	}); err != nil {
		return err
	}
	p.restore(c, b.n)
	return nil
}
