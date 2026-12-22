// Package lowbit multiplies packed signed integer matrices using
// products of their high-order digits. Inputs and outputs are row-major.
// Integer products are exact in int32. Packing never rounds a value.
// Scaled products apply explicit FP32 factors to exact group dots.
// Packed inputs are immutable and can be shared with disjoint outputs.
package lowbit

//go:generate go run ./internal/gen

import (
	"errors"
	"math"
)

var (
	ErrShape = errors.New("lowbit: invalid dimensions or slice length")
	ErrWidth = errors.New("lowbit: signed width must be 1, 2, 4 or 8")
	ErrValue = errors.New("lowbit: input outside the chosen signed width")
	ErrRange = errors.New("lowbit: cannot guarantee a signed int32 result")
)

// Left stores strips of eight rows. In a strip, byte stream g holds
// rows g, g+width, ... in order of decreasing significance. Successive
// 16-byte blocks of the streams are interleaved.
type Left struct {
	m, k, width, pitch int
	data               []int8
	sum                []int32 // row sums, used only if the right operand also packs digits
}

// Right holds consecutive columns in one byte stream. A partial
// group occupies the low part of each signed byte with sign extension.
// The sums apply to signed prefixes, one per real output column.
type Right struct {
	k, n, width, pitch int
	data               []int8
	sum                []int32
}

func check(x []int8, r, c, w int) error {
	if w != 1 && w != 2 && w != 4 && w != 8 {
		return ErrWidth
	}
	if r <= 0 || c <= 0 || r > math.MaxInt32/c || len(x) != r*c {
		return ErrShape
	}
	return nil
}

// PackLeft compresses m rows of length k. Width w uses signed digits
// in [-2^(w-1), 2^(w-1)-1]. In particular a one-bit digit is -1 or 0.
func PackLeft(a []int8, m, k, w int) (*Left, error) {
	if err := check(a, m, k, w); err != nil {
		return nil, err
	}
	stride := (int64(k) + 15) &^ 15
	size := ((int64(m) + 7) / 8) * stride * int64(w)
	if size > math.MaxInt32 {
		return nil, ErrShape
	}
	l := &Left{m: m, k: k, width: w, pitch: int(stride), data: make([]int8, size), sum: make([]int32, m)}
	bias := 1 << (w - 1)
	for i := range m {
		base := (i/8)*w*l.pitch + (i%w)*16
		shift := uint(8 - w*(1+i%8/w))
		add := bias
		if i%8 < w {
			add = 0
		}
		row := a[i*k : (i+1)*k]
		var s int32
		for block := 0; block < k; block += 16 {
			dst := l.data[base : base+16]
			for idx, v := range row[block:min(block+16, k)] {
				if int(v) < -bias || int(v) >= bias {
					return nil, ErrValue
				}
				dst[idx] |= int8((int(v) + add) << shift)
				s += int32(v)
			}
			base += 16 * w
		}
		l.sum[i] = s
	}
	return l, nil
}

// PackRight compresses a row-major k by n operand. Width 8 keeps
// full signed bytes, transposed for contiguous dot products.
func PackRight(b []int8, k, n, w int) (*Right, error) {
	if err := check(b, k, n, w); err != nil {
		return nil, err
	}
	stride := (int64(k) + 15) &^ 15
	d := 8 / w
	size := ((int64(n) + int64(d) - 1) / int64(d)) * stride
	if size > math.MaxInt32 {
		return nil, ErrShape
	}
	r := &Right{k: k, n: n, width: w, pitch: int(stride), data: make([]int8, size), sum: make([]int32, n)}
	bias := 1 << (w - 1)
	for j := 0; j < n; j += d {
		pos := (j / d) * r.pitch
		dst := r.data[pos : pos+k]
		s := r.sum[j:min(j+d, n)]
		for t := range k {
			var p int32
			for q, v := range b[t*n+j : t*n+j+len(s)] {
				if int(v) < -bias || int(v) >= bias {
					return nil, ErrValue
				}
				p = (p << uint(w)) + int32(v)
				if q > 0 {
					p += int32(bias)
				}
				s[q] += p
			}
			dst[t] = int8(p)
		}
	}
	return r, nil
}

// Bytes includes alignment, partly occupied strips and row sums.
// It excludes Go headers and allocator rounding.
func (l *Left) Bytes() int64 { return int64(len(l.data)) + 4*int64(len(l.sum)) }

// Bytes includes padding and all prefix sums.
func (r *Right) Bytes() int64 { return int64(len(r.data)) + 4*int64(len(r.sum)) }

// Dims returns the row count, column count, and signed digit width.
func (l *Left) Dims() (int, int, int) { return l.m, l.k, l.width }

// Dims returns the row count, column count, and signed digit width.
func (r *Right) Dims() (int, int, int) { return r.k, r.n, r.width }

func digit(v int8, w, i int) int8 {
	p := v >> uint(8-w*(i+1))
	if i == 0 {
		return p
	}
	return int8((int(p) & ((1 << w) - 1)) - (1 << (w - 1)))
}

// Unpack restores the original rows into a.
func (l *Left) Unpack(a []int8) error {
	if l.m == 0 || len(a) != l.m*l.k {
		return ErrShape
	}
	for i := range l.m {
		start := (i/8)*l.width*l.pitch + (i%l.width)*16
		for t := range l.k {
			v := l.data[start+t/16*l.width*16+t%16]
			a[i*l.k+t] = digit(v, l.width, i%8/l.width)
		}
	}
	return nil
}

// Unpack restores the row-major right operand into b.
func (r *Right) Unpack(b []int8) error {
	if r.n == 0 || len(b) != r.k*r.n {
		return ErrShape
	}
	d := 8 / r.width
	for j := range r.n {
		pad := uint((d - min(d, r.n-j/d*d)) * r.width)
		for t := range r.k {
			b[t*r.n+j] = digit(r.data[j/d*r.pitch+t]<<pad, r.width, j%d)
		}
	}
	return nil
}
