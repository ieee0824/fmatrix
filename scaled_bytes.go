package fmatrix

import (
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

// ScaledBytes stores a pair of matrices A, B losslessly as signed bytes
// X, Y plus three vectors of binary exponents. The middle vector cancels
// in the product, so a single int32 dot product per output suffices.
// Instances can be shared by concurrent readers.
type ScaledBytes struct {
	m, k, n int
	e       []int16 // r, t, u: A_il = X_il 2^(r_i-t_l), B_lj = Y_lj 2^(t_l-u_j).
	data    []byte  // interleaved pairs, same payload order as AppendBytes
}

// byteInterval returns all exponents h for which x / 2^h is exactly
// representable in int8. The caller handles +0 (no constraints).
func byteInterval(x float32) (lo, hi int) {
	b := math.Float32bits(x)
	e := int(b >> 23 & 255)
	if e == 0 || e == 255 {
		return 1, 0
	} // reject -0, subnormal and non-finite values
	f := b & 0x7fffff
	lo = e - 127 - 6
	if b>>31 != 0 && f == 0 {
		lo--
	} // -128 fits, +128 does not
	return lo, e - 150 + bits.TrailingZeros32(f|1<<23)
}

// Enforce lo_ij <= p_i - q_j <= hi_ij without storing graph edges.
func relaxByteEdges(x []float32, p, q []int) (changed, valid bool) {
	for i := range p {
		v := p[i]
		for j, f := range x[i*len(q) : (i+1)*len(q)] {
			if math.Float32bits(f) == 0 {
				continue
			}
			lo, hi := byteInterval(f)
			if lo > hi {
				return false, false
			}
			if v > q[j]+hi {
				v = q[j] + hi
				changed = true
			}
			if q[j] > v-lo {
				q[j] = v - lo
				changed = true
			}
		}
		p[i] = v
	}
	return changed, true
}

// Integral difference constraints. Fix r[0]=0 by translation. For every
// output require -126 <= r_i-u_j <= 100, so the result scale is normal
// and k*128^2*2^100 is finite. These bounds imply |r_i|<=226,
// -100<=u_j<=126, and t_l<=359 for every non-isolated inner vertex.
// A zero-only feature may use any t. Relaxing these upper bounds from
// above cannot exclude a solution. A negative cycle cannot stabilize.
func byteExponents(a, b []float32, m, k, n int) []int16 {
	d := make([]int, m+k+n)
	r, t, u := d[:m], d[m:m+k], d[m+k:]
	for i := 1; i < m; i++ {
		r[i] = 226
	}
	for l := range t {
		t[l] = 359
	}
	for j := range u {
		u[j] = 126
	}
	for pass := 0; pass <= len(d); pass++ {
		left, ok := relaxByteEdges(a, r, t)
		if !ok || r[0] < 0 {
			return nil
		}
		right, ok := relaxByteEdges(b, t, u)
		if !ok {
			return nil
		}
		changed := left || right
		// The two complete bipartite sets of output constraints need
		// only two minima, not m*n edges or an m*n workspace.
		rLimit, uLimit := slices.Min(u)+100, slices.Min(r)+126
		if rLimit < 0 || uLimit < -100 {
			return nil
		}
		for i, x := range r {
			if x > rLimit {
				r[i] = rLimit
				changed = true
			}
		}
		for j, x := range u {
			if x > uLimit {
				u[j] = uLimit
				changed = true
			}
		}
		if !changed {
			e := make([]int16, len(d))
			for i, x := range d {
				e[i] = int16(x)
			}
			return e
		}
	}
	return nil
}

// PackScaledBytes solves for a reversible signed-byte representation.
// All dimensions must be in [1,8192]. On an unsuitable input it returns
// nil,false, without rounding or modifying the input. No dense copy is kept.
func PackScaledBytes(a, b []float32, m, k, n int) (*ScaledBytes, bool) {
	if min(m, k, n) <= 0 || max(m, k, n) > 8192 || !shape(a, m, k) || !shape(b, k, n) {
		return nil, false
	}
	d := (k + 3) &^ 3
	paddedRows := ((m + 1) &^ 1) + ((n + 1) &^ 1)
	s := &ScaledBytes{m: m, k: k, n: n}
	// Avoid allocating a full byte stream for general FP32 data.
	for _, x := range [][]float32{a, b} {
		for _, v := range x[:min(len(x), 32)] {
			if math.Float32bits(v) != 0 {
				if lo, hi := byteInterval(v); lo > hi {
					return nil, false
				}
			}
		}
	}
	if len(a)+len(b) >= 8192 {
		s.e = predictAxes(a, b, m, k, n)
		if s.e != nil {
			s.data = make([]byte, paddedRows*d)
			if s.certify(a, b, d) {
				return s, true
			}
		}
	}
	e := byteExponents(a, b, m, k, n)
	if e == nil {
		return nil, false
	}
	s.e = e
	if s.data == nil {
		s.data = make([]byte, paddedRows*d)
	}
	for i := range m {
		for l, x := range a[i*k : (i+1)*k] {
			s.data[byteIndex(i, l, d)] = scaledCode(x, int(e[i]-e[m+l]))
		}
	}
	base := ((m + 1) &^ 1) * d
	for l := range k {
		for j, x := range b[l*n : (l+1)*n] {
			s.data[base+byteIndex(j, l, d)] = scaledCode(x, int(e[m+l]-e[m+k+j]))
		}
	}
	return s, true
}

func byteIndex(i, l, d int) int { return (i&^1)*d + (l&^3)*2 + (i&1)*4 + l%4 }

func scaledCode(x float32, h int) byte {
	b := math.Float32bits(x)
	if b == 0 {
		return 0
	}
	// h is in the already verified interval, so shift is in [16,23].
	v := (b&0x7fffff | 1<<23) >> uint(150+h-int(b>>23&255))
	if b>>31 != 0 {
		v = -v
	}
	return byte(v)
}

// Bytes includes the three exponent vectors, alignment and all tail padding.
func (s *ScaledBytes) Bytes() int { return (2*len(s.e)+3)&^3 + len(s.data) }

// LeftBytes assigns the shared inner exponents to the left operand.
func (s *ScaledBytes) LeftBytes() int { return 2*(s.m+s.k) + ((s.m+1)&^1)*((s.k+3)&^3) }

// AppendTo appends r, t, u as little-endian int16, an alignment halfword
// if necessary, and the byte payload. Dimensions are stored externally.
func (s *ScaledBytes) AppendTo(dst []byte) []byte {
	dst = slices.Grow(dst, s.Bytes())
	for _, v := range s.e {
		dst = binary.LittleEndian.AppendUint16(dst, uint16(v))
	}
	if len(s.e)%2 != 0 {
		dst = append(dst, 0, 0)
	}
	return append(dst, s.data...)
}

// Unpack restores the two inputs into separate row-major slices.
func (s *ScaledBytes) Unpack(a, b []float32) {
	m, k, n := s.m, s.k, s.n
	if !shape(a, m, k) || !shape(b, k, n) {
		panic("fmatrix: invalid scaled-byte destinations")
	}
	d := (k + 3) &^ 3
	base := ((m + 1) &^ 1) * d
	for i := range m {
		for l := range k {
			v := int8(s.data[byteIndex(i, l, d)])
			a[i*k+l] = float32(math.Ldexp(float64(v), int(s.e[i]-s.e[m+l])))
		}
	}
	for l := range k {
		for j := range n {
			v := int8(s.data[base+byteIndex(j, l, d)])
			b[l*n+j] = float32(math.Ldexp(float64(v), int(s.e[m+l]-s.e[m+k+j])))
		}
	}
}

// Mul computes C = AB directly from the encoded pair. Accumulation is
// exact in int32. Only the final conversion to float32 can round.
func (s *ScaledBytes) Mul(c []float32) {
	m, k, n := s.m, s.k, s.n
	if !shape(c, m, n) {
		panic("fmatrix: invalid scaled-byte output")
	}
	d := (k + 3) &^ 3
	base := ((m + 1) &^ 1) * d
	fullRows, fullCols := s.byteTiles(c, d, base)
	for i := 0; i < m; i += 2 {
		start := 0
		if i < fullRows {
			start = fullCols
		}
		a := s.data[i*d : (i+2)*d]
		for j := start; j < n; j += 2 {
			b := s.data[base+j*d : base+(j+2)*d]
			var sum [4]int32
			for p := 0; p < 2*d; p += 8 {
				for l := p; l < p+4; l++ {
					a0, a1 := int32(int8(a[l])), int32(int8(a[l+4]))
					b0, b1 := int32(int8(b[l])), int32(int8(b[l+4]))
					sum[0] += a0 * b0
					sum[1] += a0 * b1
					sum[2] += a1 * b0
					sum[3] += a1 * b1
				}
			}
			for r := 0; r < min(2, m-i); r++ {
				for q := 0; q < min(2, n-j); q++ {
					h := int(s.e[i+r] - s.e[m+k+j+q])
					c[(i+r)*n+j+q] = float32(sum[2*r+q]) * math.Float32frombits(uint32(127+h)<<23)
				}
			}
		}
	}
}
