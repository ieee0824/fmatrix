// Package tritdense is the full signed-byte control for ternary products.
// It preserves a reusable left matrix in 8-by-8 tiles, with no quantization.
package tritdense

import (
	"errors"
	"math"
)

// MaxInner bounds the sum of absolute products for arbitrary int8 inputs.
const MaxInner = math.MaxInt32 / (128 * 128)

var ErrShape = errors.New("tritdense: invalid dimensions or buffers")

type Plan struct {
	m, k, pitch int
	data        []int8
}

// Bytes includes all padding. The original left matrix is not retained.
func (p *Plan) Bytes() int { return len(p.data) }

// Pack owns a copy of the m-by-k row-major signed bytes.
func Pack(a []int8, m, k int) (*Plan, error) {
	if k < 1 || k > MaxInner || m < 1 || m > math.MaxInt/4 || m > math.MaxInt/k || len(a) != m*k {
		return nil, ErrShape
	}
	pitch, height := (k+7)&^7, (m+7)&^7
	if height > math.MaxInt/pitch {
		return nil, ErrShape
	}
	p := &Plan{m: m, k: k, pitch: pitch, data: make([]int8, pitch*height)}
	for i := 0; i < m; i += 8 {
		for r := range min(8, m-i) {
			src := a[(i+r)*k:][:k]
			dst := p.data[i*pitch+8*r:]
			j := 0
			for ; j+8 <= k; j += 8 {
				copy(dst[8*j:8*j+8], src[j:j+8])
			}
			if j != k {
				copy(dst[8*j:8*j+k-j], src[j:])
			}
		}
	}
	return p, nil
}

// Sizes counts elements. One right panel and one partial strip suffice for
// every shape. A contiguous, aligned-length vector is read without staging.
type Sizes struct {
	Right  int
	Output int
}

func (s Sizes) Bytes() int64 { return int64(s.Right) + 4*int64(s.Output) }

type Workspace struct {
	Right  []int8
	Output []int32
}

func (s Sizes) Make() Workspace {
	return Workspace{Right: make([]int8, s.Right), Output: make([]int32, s.Output)}
}

func width(n int) int {
	if n == 1 {
		return 1
	}
	return (n + 1) &^ 1
}

func (p *Plan) Sizes(n int) (Sizes, error) {
	if p == nil || p.m < 1 || p.k < 1 || n < 1 || n > math.MaxInt/p.k || n > (math.MaxInt/4)/p.m {
		return Sizes{}, ErrShape
	}
	cols := min(n, 8)
	var s Sizes
	if n != 1 || p.k != p.pitch {
		s.Right = p.pitch * width(cols)
	}
	if p.m%8 != 0 {
		s.Output = 8 * cols
	}
	return s, nil
}

// Mul overwrites dst with A*b in row-major order. b is k-by-n. The buffers
// must not overlap. The plan is reusable with a different n on each call.
// Right-hand packing is part of every product, with no heap allocations.
func (p *Plan) Mul(dst []int32, b []int8, n int, w Workspace) error {
	s, err := p.Sizes(n)
	if err != nil || len(dst) != p.m*n || len(b) != p.k*n || len(w.Right) < s.Right || len(w.Output) < s.Output {
		return ErrShape
	}
	full := p.m &^ 7
	for j := 0; j < n; j += 8 {
		cols := min(8, n-j)
		right := b
		if s.Right != 0 {
			right = w.Right[:p.pitch*width(cols)]
			packRight(right, b[j:], p.k, n, cols)
		}
		if full > 0 {
			multiply(dst[j:], p.data, right, full/8, p.pitch/8, n, cols)
		}
		if full < p.m {
			tail := w.Output[:8*cols]
			multiply(tail, p.data[full*p.pitch:], right, 1, p.pitch/8, cols, cols)
			if cols == n {
				copy(dst[full*n:], tail[:(p.m-full)*cols])
			} else {
				for i := range p.m - full {
					start := (full+i)*n + j
					copy(dst[start:start+cols], tail[i*cols:(i+1)*cols])
				}
			}
		}
	}
	return nil
}

// The packed B panel is traversed in eight-row steps, a column at a time
// within each step. Odd multi-column widths use a zero high half in the
// final pair. The final partial depth is cleared even with reused scratch.
func packRight(dst, src []int8, k, stride, cols int) {
	if stride == 1 {
		copy(dst, src[:k])
		clear(dst[k:])
		return
	}
	pairs := width(cols)
	first := transpose(dst, src, k, stride, cols)
	for i := first; i < k; i += 8 {
		tile := dst[i*pairs:][:8*pairs]
		count := min(k-i, 8)
		if count < 8 || pairs != cols {
			clear(tile)
		}
		for r := range count {
			start := (i + r) * stride
			for j, v := range src[start : start+cols] {
				tile[j*8+r] = v
			}
		}
	}
}

func multiplyGo(dst []int32, a, b []int8, strips, blocks, stride, cols int) {
	step := 8 * width(cols)
	for i := range strips {
		for j := range cols {
			var acc [8]int32
			for h := range blocks {
				left := a[(i*blocks+h)*64:][:64]
				right := b[h*step+j*8:][:8]
				for k, x := range right {
					v := int32(x)
					acc[0] += int32(left[k]) * v
					acc[1] += int32(left[8+k]) * v
					acc[2] += int32(left[16+k]) * v
					acc[3] += int32(left[24+k]) * v
					acc[4] += int32(left[32+k]) * v
					acc[5] += int32(left[40+k]) * v
					acc[6] += int32(left[48+k]) * v
					acc[7] += int32(left[56+k]) * v
				}
			}
			for row, x := range acc {
				dst[(8*i+row)*stride+j] = x
			}
		}
	}
}
