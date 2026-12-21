package fmatrix

import (
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

// AffineBytes represents A_il = (X_il + p_i) * 2^r_i and
// B_lj = (Y_lj + q_j) * 2^s_j with X, Y stored as signed bytes.
// Offsets are removed from the inner loop without rounding the inputs.
type AffineBytes struct {
	m, k, n int
	axis    []affineAxis
	data    []byte
}

type affineAxis struct {
	exp, bias int16
	// For A, the sum includes the bias. For B, the sum excludes it.
	sum int32
}

// The largest common power-of-two unit minimizes the range of integer
// coefficients. The whole vector must fit in one translated int8 window.
func fitAffine(x []float32, step, k int) (affineAxis, bool) {
	h := 128
	lo, hi := x[0], x[0]
	for l := range k {
		v := x[l*step]
		u := math.Float32bits(v)
		if u != 0 {
			e := int(u >> 23 & 255)
			if e == 0 || e == 255 {
				return affineAxis{}, false
			}
			h = min(h, e-150+bits.TrailingZeros32((u&0x7fffff)|1<<23))
		}
		lo = min(lo, v)
		hi = max(hi, v)
	}
	if h == 128 {
		return affineAxis{}, true
	}
	scale := math.Ldexp(1, -h)
	a, b := float64(lo)*scale, float64(hi)*scale
	if a < -511 || b > 510 || b-a > 255 {
		return affineAxis{}, false
	}
	// Choose the closest feasible offset to zero.
	bias := max(int(b)-127, min(0, int(a)+128))
	return affineAxis{exp: int16(h), bias: int16(bias)}, true
}

// PackAffineBytes attempts an exact byte representation for each row of A
// and column of B. It handles unsigned pixels, binary fractions and small
// integer ranges displaced from zero. Reject nonnormal values other than
// positive zero and products outside a conservative exponent envelope.
func PackAffineBytes(a, b []float32, m, k, n int) (*AffineBytes, bool) {
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || !shape(a, m, k) || !shape(b, k, n) {
		return nil, false
	}
	p := &AffineBytes{m: m, k: k, n: n, axis: make([]affineAxis, m+n)}
	var lo, hi [2]int
	for side, x := range [][]float32{a, b} {
		count, start, step, first := m, k, 1, 0
		if side == 1 {
			count, start, step, first = n, 1, n, m
		}
		lo[side], hi[side] = 128, -150
		for i := range count {
			v, ok := fitAffine(x[i*start:], step, k)
			if !ok {
				return nil, false
			}
			p.axis[first+i] = v
			lo[side] = min(lo[side], int(v.exp))
			hi[side] = max(hi[side], int(v.exp))
		}
	}
	if lo[0]+lo[1] < -126 || hi[0]+hi[1] > 96 {
		return nil, false
	}
	d := (k + 3) &^ 3
	base := ((m + 1) &^ 1) * d
	p.data = make([]byte, base+((n+1)&^1)*d)
	for side, x := range [][]float32{a, b} {
		count, start, step, first, off := m, k, 1, 0, 0
		if side == 1 {
			count, start, step, first, off = n, 1, n, m, base
		}
		for i := range count {
			meta := &p.axis[first+i]
			scale := math.Ldexp(1, -int(meta.exp))
			v := x[i*start:]
			var sum int32
			for l := range k {
				z := int32(float64(v[l*step])*scale) - int32(meta.bias)
				p.data[off+byteIndex(i, l, d)] = byte(z)
				sum += z
			}
			if side == 0 {
				sum += int32(k) * int32(meta.bias)
			}
			meta.sum = sum
		}
	}
	return p, true
}

// Bytes includes all offsets, exponents, sums, and alignment padding.
func (p *AffineBytes) Bytes() int { return 8*len(p.axis) + len(p.data) }

// LeftBytes includes all metadata associated with A.
func (p *AffineBytes) LeftBytes() int { return 8*p.m + ((p.m+1)&^1)*((p.k+3)&^3) }

// AppendTo appends the complete payload for the Pi's affine8 mode.
func (p *AffineBytes) AppendTo(dst []byte) []byte {
	dst = slices.Grow(dst, p.Bytes())
	for _, x := range p.axis {
		dst = binary.LittleEndian.AppendUint16(dst, uint16(x.exp))
		dst = binary.LittleEndian.AppendUint16(dst, uint16(x.bias))
		dst = binary.LittleEndian.AppendUint32(dst, uint32(x.sum))
	}
	return append(dst, p.data...)
}

// Unpack restores the original two row-major FP32 matrices.
func (p *AffineBytes) Unpack(a, b []float32) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid affine destinations")
	}
	d := (p.k + 3) &^ 3
	base := ((p.m + 1) &^ 1) * d
	for i, v := range p.axis {
		for l := range p.k {
			off, pos := byteIndex(i, l, d), i*p.k+l
			dst := a
			if i >= p.m {
				off, pos, dst = base+byteIndex(i-p.m, l, d), l*p.n+i-p.m, b
			}
			z := int16(int8(p.data[off])) + v.bias
			dst[pos] = float32(math.Ldexp(float64(z), int(v.exp)))
		}
	}
}

func affineValue(a, b affineAxis, dot int32) float32 {
	v := dot + a.sum*int32(b.bias) + int32(a.bias)*b.sum
	return float32(v) * math.Float32frombits(uint32(127+a.exp+b.exp)<<23)
}

// Mul computes AB directly on signed bytes. The entire corrected integer
// dot is accumulated before the one conversion to FP32.
func (p *AffineBytes) Mul(c []float32) {
	m, k, n := p.m, p.k, p.n
	if !shape(c, m, n) {
		panic("fmatrix: invalid affine output")
	}
	d := (k + 3) &^ 3
	base := ((m + 1) &^ 1) * d
	fullRows, fullCols := p.affineTiles(c, d, base)
	for i := range m {
		start := 0
		if i < fullRows {
			start = fullCols
		}
		for j := start; j < n; j++ {
			var dot int32
			for l := range k {
				dot += int32(int8(p.data[byteIndex(i, l, d)])) * int32(int8(p.data[base+byteIndex(j, l, d)]))
			}
			c[i*n+j] = affineValue(p.axis[i], p.axis[m+j], dot)
		}
	}
}
