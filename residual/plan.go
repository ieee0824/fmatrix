// Package residual multiplies row-major float32 matrices using exact
// differences on rows of A and columns of B. No dense inputs, partial
// products or numerical answers are retained in a Plan.
//
// A plan may be shared by goroutines that use disjoint outputs and scratch.
// Each product runs on its caller's thread. As with other factorizations,
// floating-point evaluation order differs from a dense dot product.
package residual

import (
	"errors"
	"math"
)

// Options controls the linear-time predecessor representation. A positive
// span starts an independent stripe every span vertices. Span 1 stores
// each vertex directly (sparse input). Zero uses a single stripe.
type Options struct {
	RowSpan, ColSpan int
}

// Stats counts array payload bytes, excluding Go headers, allocator
// rounding, caller-owned output and temporary encoding buffers.
type Stats struct {
	M, K, N                             int
	LeftNNZ, RightNNZ                   int
	RowLinks, ColLinks                  int
	Products, RestoreAdds               int64
	LeftBytes, RightBytes, ScratchBytes int64
}

type sparse struct {
	offset, index []uint32
	value         []float32
}

// A link +/- (p+1) denotes a reference to +/- vertex p. Zero means root.
// A nil order denotes increasing vertex order.
type forest struct {
	parent []int32
	order  []uint32
}

type side struct {
	sparse
	forest
}

// Plan stores the two sparse residual matrices in CSR and the two forests.
type Plan struct {
	m, k, n     int
	left, right side
	// When the right forest consists of paths in storage order, reset
	// contains one bit per column, set at the start of every path.
	reset []uint64
	wide  bool // at least one left residual row has more than two terms
	stats Stats
}

func (p *Plan) Stats() Stats { return p.stats }

// ScratchWords returns the number of uint64 words required by MulRuns.
func (p *Plan) ScratchWords() int { return len(p.reset) }

var (
	ErrShape   = errors.New("residual: need positive dimensions and exact slice lengths, at most 2^31-1 entries per matrix")
	ErrValue   = errors.New("residual: inputs must be finite and cannot contain negative zero")
	ErrOptions = errors.New("residual: invalid options")
)

func size(r, c int) bool {
	return r > 0 && c > 0 && r <= math.MaxInt32/c && max(r, c) < math.MaxInt32
}

func validate(a, b []float32, m, k, n int) error {
	if !size(m, k) || !size(k, n) || !size(m, n) || len(a) != m*k || len(b) != k*n {
		return ErrShape
	}
	for _, x := range [2][]float32{a, b} {
		for _, v := range x {
			bits := math.Float32bits(v)
			if bits == 1<<31 || bits&0x7fffffff >= 0x7f800000 {
				return ErrValue
			}
		}
	}
	return nil
}

// For finite binary32 operands FastTwoSum gives the exact subtraction
// error from one of these two round trips (depending on magnitude).
// Checking both avoids a magnitude branch. A single test can miss a
// very small addend. Explicit rounding also excludes an overflowing edge.
func exact(x, y float32) bool {
	if x == y || x == 0 || y == 0 {
		return true
	}
	d := float32(x - y)
	return float32(x-d) == y && float32(y+d) == x
}

func path(x []float32, h, w, span int, cols bool) forest {
	v := h
	if cols {
		v = w
	}
	f := forest{parent: make([]int32, v)}
	if span == 1 {
		return f
	}
	if span == 0 {
		span = v
	}
	for i := 1; i < v; i++ {
		if i%span != 0 {
			f.parent[i] = int32(i)
		}
	}
	for i := 0; i < h; i++ {
		row := x[i*w : (i+1)*w]
		if cols {
			for j := 1; j < w; j++ {
				if !exact(row[j], row[j-1]) {
					f.parent[j] = 0
				}
			}
		} else if f.parent[i] != 0 {
			prev := x[(i-1)*w : i*w]
			for j, v := range row {
				if !exact(v, prev[j]) {
					f.parent[i] = 0
					break
				}
			}
		}
	}
	return f
}

// Prepare encodes A (m by k) and B (k by n). It links a row or column
// to its immediate predecessor unless a stripe starts or some difference
// is inexact. No sorting or search is needed.
func Prepare(a, b []float32, m, k, n int, opt Options) (*Plan, error) {
	if opt.RowSpan < 0 || opt.ColSpan < 0 {
		return nil, ErrOptions
	}
	if err := validate(a, b, m, k, n); err != nil {
		return nil, err
	}
	return encode(a, b, m, k, n, path(a, m, k, opt.RowSpan, false), path(b, k, n, opt.ColSpan, true)), nil
}

func at(x []float32, i, stride, j int, link int32) float32 {
	a := x[i*stride+j]
	if link > 0 {
		return a - x[(int(link)-1)*stride+j]
	}
	if link < 0 {
		return a + x[(-int(link)-1)*stride+j]
	}
	return a
}

// Two passes give tightly sized slices, even on uncompressible input.
func compress(x []float32, h, w int, f forest, cols bool) side {
	s := side{forest: f}
	s.offset = make([]uint32, h+1)
	nz := 0
	for pass := 0; pass != 2; pass++ {
		if pass == 1 {
			s.index = make([]uint32, nz)
			s.value = make([]float32, nz)
			nz = 0
		}
		for i := 0; i < h; i++ {
			for j := 0; j < w; j++ {
				var d float32
				if cols {
					d = at(x[i*w:], j, 1, 0, f.parent[j])
				} else {
					d = at(x, i, w, j, f.parent[i])
				}
				if d == 0 {
					continue
				}
				if pass == 1 {
					s.index[nz] = uint32(j)
					s.value[nz] = d
				}
				nz++
			}
			s.offset[i+1] = uint32(nz)
		}
	}
	return s
}

func (s *side) bytes() int64 {
	return 4 * (int64(len(s.parent)) + int64(len(s.order)) + int64(len(s.offset)) + 2*int64(len(s.value)))
}

func encode(a, b []float32, m, k, n int, rows, cols forest) *Plan {
	return assemble(compress(a, m, k, rows, false), compress(b, k, n, cols, true), m, k, n)
}

func assemble(left, right side, m, k, n int) *Plan {
	p := &Plan{m: m, k: k, n: n, left: left, right: right}
	rows, cols := left.forest, right.forest
	s := Stats{M: m, K: k, N: n, LeftNNZ: len(p.left.value), RightNNZ: len(p.right.value)}
	for i, v := range rows.parent {
		if left.offset[i+1]-left.offset[i] > 2 {
			p.wide = true
		}
		if v != 0 {
			s.RowLinks++
		}
	}
	chain := true
	for j, v := range cols.parent {
		if v != 0 {
			s.ColLinks++
			if int(v) != j {
				chain = false
			}
		}
	}
	if chain && s.ColLinks > 0 {
		p.reset = make([]uint64, 1+(n-1)/64)
		for j, v := range cols.parent {
			if v == 0 {
				p.reset[j>>6] |= 1 << uint(j&63)
			}
		}
	}
	for _, t := range p.left.index {
		s.Products += int64(p.right.offset[t+1] - p.right.offset[t])
	}
	s.RestoreAdds = int64(s.RowLinks)*int64(n) + int64(s.ColLinks)*int64(m)
	s.LeftBytes = p.left.bytes()
	s.RightBytes = p.right.bytes() + 8*int64(len(p.reset))
	s.ScratchBytes = 8 * int64(len(p.reset))
	p.stats = s
	return p
}

func (f forest) vertex(i int) int {
	if len(f.order) != 0 {
		return int(f.order[i])
	}
	return i
}

func (s *side) unpack(x []float32, h, w int, cols bool) {
	clear(x)
	for i := 0; i < h; i++ {
		for q := s.offset[i]; q < s.offset[i+1]; q++ {
			x[i*w+int(s.index[q])] = s.value[q]
		}
	}
	if cols {
		for i := 0; i < h; i++ {
			s.forest.restore(x[i*w : (i+1)*w])
		}
	} else {
		for pos := 0; pos < h; pos++ {
			i := s.vertex(pos)
			restoreRow(x, i, w, s.parent[i])
		}
	}
}

// Unpack recovers both original inputs, including every nonzero mantissa.
// The two output slices must be disjoint and exactly sized.
func (p *Plan) Unpack(a, b []float32) {
	if len(a) != p.m*p.k || len(b) != p.k*p.n {
		panic(ErrShape)
	}
	p.left.unpack(a, p.m, p.k, false)
	p.right.unpack(b, p.k, p.n, true)
}
