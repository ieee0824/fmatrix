package lowbit

import (
	"math"
	"math/bits"
)

// Segment gives a width and the nonnegative scale of each row of
// an eight-row strip. Consecutive segments fill that strip until
// they reach k. The next segment starts a new strip. A final segment
// is clipped at the end of the row, never extended into another row.
type Segment struct {
	Width int
	Scale [8]float32
}

// SegmentedLeft uses the signs of four scale factors to encode each
// interval length. Negating the corresponding digits before packing
// leaves the product unchanged, without a sign mask in the dot loop.
type SegmentedLeft struct {
	m, k, pitch int
	data        []int8
	scale       []float32
}

// PackSegments accepts row-major integers in [-7,7] and nominal widths
// 16,32,...,524288. Missing rows are treated as zeros and the scale
// array always has eight entries per interval. There is no directory.
func PackSegments(a []int8, m, k int, segments []Segment) (*SegmentedLeft, error) {
	if err := check(a, m, k, 4); err != nil {
		return nil, err
	}
	rows := (int64(m) + 7) / 8
	pitch := (int64(k) + 15) &^ 15
	size := rows * 4 * pitch
	if size > math.MaxInt32 || int64(len(segments)) < rows || int64(len(segments)) > size/64 {
		return nil, ErrShape
	}
	for _, v := range a {
		if v < -7 || v > 7 {
			return nil, ErrValue
		}
	}
	p := &SegmentedLeft{m: m, k: k, pitch: int(pitch), data: make([]int8, size), scale: make([]float32, len(segments)*8)}
	t := 0
	for strip := 0; strip < m; strip += 8 {
		data := p.data[strip/8*p.pitch*4:][:p.pitch*4]
		for start := 0; start < k; {
			if t == len(segments) {
				return nil, ErrShape
			}
			z := &segments[t]
			if !segmentWidth(z.Width) {
				return nil, ErrShape
			}
			code := bits.TrailingZeros(uint(z.Width)) - 4
			n := min(z.Width, k-start)
			for r := range 8 {
				alpha := z.Scale[r]
				if !(alpha >= 0 && alpha <= math.MaxFloat32) {
					return nil, ErrScale
				}
				sign := (code >> r) & 1
				// Canonicalize -0 on input, but preserve -0 when its
				// sign is needed to describe the length of this group.
				p.scale[t*8+r] = math.Float32frombits(math.Float32bits(alpha)&0x7fffffff | uint32(sign)<<31)
				if r >= m-strip {
					continue
				}
				mult := int8(1 - 2*sign)
				if r < 4 {
					mult *= 16
				}
				off := (strip+r)*k + start
				for j, v := range a[off : off+n] {
					col := start + j
					data[col/4*16+(r%4)*4+col%4] += mult * v
				}
			}
			t++
			start += n
		}
	}
	if t != len(segments) {
		return nil, ErrShape
	}
	return p, nil
}

func segmentWidth(w int) bool { return w >= 16 && w <= 1<<19 && w&(w-1) == 0 }

func signCode(scale []float32) uint8 {
	var v uint8
	for i := range 4 {
		v |= uint8(math.Float32bits(scale[i])>>31) << i
	}
	return v
}

// Dims returns the logical matrix dimensions and total segment count.
func (p *SegmentedLeft) Dims() (m, k, segments int) { return p.m, p.k, len(p.scale) / 8 }

// Bytes includes all padding and scales. No segment widths or row
// offsets are separately retained.
func (p *SegmentedLeft) Bytes() int64 { return int64(len(p.data)) + 4*int64(len(p.scale)) }

// MulVec multiplies one new signed vector in order of the intervals.
// The result uses separate FP32 multiplication and addition as in
// ScaledLeft.MulVec. The caller must allow sufficient FP32 range.
func (p *SegmentedLeft) MulVec(dst []float32, x []int8) error {
	// Dot-product CPUs shift the low digit before the dot only
	// through 64 columns. Both paths use the same bytes and rounding.
	return p.apply(dst, x, nil, 64)
}

func (p *SegmentedLeft) mul(dst []float32, x []int8, explicit []uint8) error {
	return p.apply(dst, x, explicit, -1)
}

func (p *SegmentedLeft) apply(dst []float32, x []int8, explicit []uint8, limit int) error {
	if p == nil || p.m == 0 || p.m != len(dst) || p.k != len(x) {
		return ErrShape
	}
	if limit >= 0 {
		if p.shortNative(dst, x, limit) {
			return nil
		}
	} else if p.nativeSegments(dst, x, explicit) {
		return nil
	}
	t := 0
	for i := 0; i < p.m; i += 8 {
		data := p.data[i/8*p.pitch*4:][:p.pitch*4]
		var y [8]float32
		for start := 0; start < p.k; {
			scale := p.scale[t*8:][:8]
			var code uint8
			if explicit == nil {
				code = signCode(scale)
			} else {
				code = explicit[t]
			}
			n := min(16<<code, p.k-start)
			dot := quadDot(data, x[start:start+n], start, true, 0)
			for j, d := range dot {
				y[j] += float32(float32(d) * scale[j])
			}
			start += n
			t++
		}
		copy(dst[i:min(i+8, p.m)], y[:])
	}
	return nil
}
