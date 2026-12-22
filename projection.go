package fmatrix

import (
	"encoding/binary"
	"math"
)

// ProjectionLayout specifies BOTH storage order and precision. The integer
// layouts are lossy and are never chosen implicitly for FP32 matrix products.
type ProjectionLayout uint8

const (
	FP32x8 ProjectionLayout = iota + 1 // consecutive inputs each supply eight outputs
	FP32x16
	Q8Row    // one signed byte per weight
	Q8Pair   // interleave two rows, four weights from each
	Q4Row    // eight biased nibbles per word, low nibble first
	Q4Pair   // interleave two rows, eight weights from each
	Q4Pair32 // Q4Pair, FP32 scale per 32 weights
	Q8Pair32 // Q8Pair, FP32 scale per 32 weights
)

// Projection stores a fixed M-by-K matrix. The same bytes serve a row lookup
// and a full matrix-vector product. It is immutable after construction.
type Projection struct {
	m, k, bits, group, lanes int
	data                     []byte
	sixLayout                ProjectionLayout
}

func (p *Projection) Bytes() int { return len(p.data) }
func (p *Projection) Rows() int  { return p.m }
func (p *Projection) Depth() int { return p.k }
func (p *Projection) Bits() int  { return p.bits }

// AppendTo appends the matrix bytes and any scales, without a header.
func (p *Projection) AppendTo(dst []byte) []byte { return append(dst, p.data...) }

func projectionSpec(m, k int, layout ProjectionLayout) (Projection, bool) {
	if m < 1 || m > 8192 || k < 16 || k > 4096 || k%16 != 0 {
		return Projection{}, false
	}
	p := Projection{m: m, k: k, group: k, lanes: 1}
	switch layout {
	case FP32x8, FP32x16:
		p.bits, p.lanes = 32, 8
		if layout == FP32x16 {
			p.lanes = 16
		}
	case Q8Row, Q8Pair, Q8Pair32:
		p.bits = 8
		if layout != Q8Row {
			p.lanes = 2
		}
	case Q6Linear, Q6Rotate, Q6Literal, Q6RotatePair, Q6LiteralPair:
		p.bits, p.sixLayout = 6, layout
		if layout == Q6RotatePair || layout == Q6LiteralPair {
			p.lanes = 2
		}
	case Q4Row, Q4Pair, Q4Pair32:
		p.bits = 4
		if layout != Q4Row {
			p.lanes = 2
		}
	default:
		return Projection{}, false
	}
	if layout == Q4Pair32 || layout == Q8Pair32 {
		p.group = 32
	}
	return p, m%p.lanes == 0 && k%p.group == 0
}

// PackProjection packs finite normal FP32 values and zeros. Weights in
// integer layouts are rounded to nearest, ties to even, symmetrically
// around zero with maxima 127, 31 or 7. A zero block has scale zero.
// Unsupported shape, nonnormal scale or invalid data returns nil, false.
func PackProjection(w []float32, m, k int, layout ProjectionLayout) (*Projection, bool) {
	p, ok := projectionSpec(m, k, layout)
	if !ok || len(w) != m*k {
		return nil, false
	}
	for _, v := range w {
		if !projectionValue(v) {
			return nil, false
		}
	}
	raw := m * k * p.bits / 8
	if p.bits == 32 {
		p.data = make([]byte, raw)
		for r := range m {
			for j, v := range w[r*k : (r+1)*k] {
				binary.LittleEndian.PutUint32(p.data[p.floatIndex(r, j):], math.Float32bits(v))
			}
		}
		return &p, true
	}
	p.data = make([]byte, raw+4*(m*k/p.group))
	limit := float32(int(1)<<(p.bits-1) - 1)
	codes := make([]int8, p.group)
	for i := 0; i < len(w); i += p.group {
		block := w[i : i+p.group]
		peak := float32(0)
		for _, v := range block {
			peak = max(peak, v, -v)
		}
		scale := peak / limit
		if peak != 0 && (scale == 0 || !projectionValue(scale)) {
			return nil, false
		}
		binary.LittleEndian.PutUint32(p.data[raw+4*(i/p.group):], math.Float32bits(scale))
		for j, v := range block {
			q := int8(0)
			if scale != 0 {
				q = int8(math.RoundToEven(float64(v / scale)))
			}
			codes[j] = q
		}
		p.writeCodes(i, codes)
	}
	return &p, true
}

// Exclude the subnormal range as the device runs VFP11 in flush-to-zero mode.
func projectionValue(x float32) bool {
	v := math.Float32bits(x) & 0x7fffffff
	return v == 0 || (v >= 0x00800000 && v < 0x7f800000)
}

func (p *Projection) floatIndex(r, j int) int { return 4 * ((r-r%p.lanes)*p.k + j*p.lanes + r%p.lanes) }
func (p *Projection) intIndex(r, j int) int {
	if p.lanes == 1 {
		return r*p.k + j
	}
	block := 32 / p.bits
	return (r&^1)*p.k + (j-j%block)*2 + (r&1)*block + j%block
}
func (p *Projection) scale(i int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(p.data[p.m*p.k*p.bits/8+4*(i/p.group):]))
}
func (p *Projection) q(r, j int) int32 {
	if p.bits == 6 {
		return p.six(r*p.k + j)
	}
	pos := p.intIndex(r, j)
	if p.bits == 8 {
		return int32(int8(p.data[pos]))
	}
	return int32((p.data[pos/2]>>uint(4*(pos&1)))&15) - 8
}

// Row fetches one embedding. For integer layouts this dequantizes K values.
// No second table and no full FP32 scratch matrix are required.
func (p *Projection) Row(dst []float32, row int) bool {
	if row < 0 || row >= p.m || len(dst) != p.k {
		return false
	}
	if p.bits == 32 {
		for j := range dst {
			dst[j] = math.Float32frombits(binary.LittleEndian.Uint32(p.data[p.floatIndex(row, j):]))
		}
		return true
	}
	for g := 0; g < p.k; g += p.group {
		scale := p.scale(row*p.k + g)
		for j := g; j < g+p.group; j++ {
			dst[j] = float32(p.q(row, j)) * scale
		}
	}
	return true
}

// QuantizeActivation writes signed values in logical order and returns
// their FP32 scale. The multiplier is computed once per input vector.
func QuantizeActivation(dst []int8, x []float32) (float32, bool) {
	return quantActivation(dst, x, 127)
}

// QuantizeActivation16 uses all 15 magnitude bits of an SMLAD halfword.
// MulVec16 and the corresponding firmware restrict reduction depth to 512.
func QuantizeActivation16(dst []int16, x []float32) (float32, bool) {
	return quantActivation(dst, x, 32767)
}

func quantActivation[T int8 | int16](dst []T, x []float32, limit float32) (float32, bool) {
	if len(dst) != len(x) || len(x) == 0 {
		return 0, false
	}
	var peak float32
	for _, v := range x {
		if !projectionValue(v) {
			return 0, false
		}
		peak = max(peak, v, -v)
	}
	if peak == 0 {
		clear(dst)
		return 0, true
	}
	mul, scale := limit/peak, peak/limit
	if !projectionValue(mul) || !projectionValue(scale) || scale == 0 || mul == 0 {
		return 0, false
	}
	for j, v := range x {
		dst[j] = T(math.RoundToEven(float64(float32(v * mul))))
	}
	return scale, true
}

// MulVec is the portable Go reference for the device. It computes y = W x
// without unpacking W. Inputs and outputs must not overlap. Supply at least K
// scratch bytes for integer layouts, nil for FP32. No heap allocation occurs.
func (p *Projection) MulVec(y, x []float32, scratch []int8) bool {
	if len(y) != p.m || len(x) != p.k {
		return false
	}
	if p.bits == 32 {
		clear(y)
		for i := 0; i < p.m; i += p.lanes {
			pos := i * p.k * 4
			for _, v := range x {
				for r := i; r < i+p.lanes; r++ {
					w := math.Float32frombits(binary.LittleEndian.Uint32(p.data[pos:]))
					y[r] += float32(w * v)
					pos += 4
				}
			}
		}
		return true
	}
	return mulQuantized(p, y, x, scratch, 127)
}

// MulVec16 uses signed 16-bit activations. At K <= 512 even 512
// terms of magnitude 32767*128 fit in a signed 32-bit accumulator.
func (p *Projection) MulVec16(y, x []float32, scratch []int16) bool {
	if p.k > 512 || p.bits == 32 || len(y) != p.m || len(x) != p.k {
		return false
	}
	return mulQuantized(p, y, x, scratch, 32767)
}
func mulQuantized[T int8 | int16](p *Projection, y, x []float32, scratch []T, limit float32) bool {
	if len(scratch) < p.k {
		return false
	}
	q := scratch[:p.k]
	s, ok := quantActivation(q, x, limit)
	if !ok {
		return false
	}
	for r := range p.m {
		var sum float32
		for g := 0; g < p.k; g += p.group {
			var d int32
			for j := g; j < g+p.group; j++ {
				d += int32(q[j]) * p.q(r, j)
			}
			sum += float32(float32(float32(d)*s) * p.scale(r*p.k+g))
		}
		y[r] = sum
	}
	return true
}
