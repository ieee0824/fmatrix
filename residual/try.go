package residual

import (
	"math"
	"unsafe"
)

// Budget limits fast-path construction. Zero uses the heuristic defaults:
// at most one nonzero per eight input values in total, and at most one
// residual product per four outputs (at least m+k+n products allowed).
// With default MaxValues, a small deterministic sample can also decline
// a dense input before allocating. Set MaxValues explicitly to skip that
// heuristic. The limits govern work and storage, not accuracy or speed.
type Budget struct {
	MaxValues, MaxProducts int64
}

// TryPaths scans for changes without building a dense difference matrix.
// It either encodes both complete predecessor paths or returns nil, false
// so a caller can fall back to its dense kernel. It declines inexact
// edges, invalid values, and plans over budget. It never alters A or B.
// Invalid dimensions and negative budgets panic.
func TryPaths(a, b []float32, m, k, n int, budget Budget) (*Plan, bool) {
	if !size(m, k) || !size(k, n) || !size(m, n) || len(a) != m*k || len(b) != k*n {
		panic(ErrShape)
	}
	if budget.MaxValues < 0 || budget.MaxProducts < 0 {
		panic(ErrOptions)
	}
	limit := budget.MaxValues
	if limit == 0 {
		limit = (int64(len(a)) + int64(len(b))) / 8
		if denseSample(a, m, k, false) || denseSample(b, k, n, true) {
			return nil, false
		}
	}
	maxK := budget.MaxProducts
	if maxK == 0 {
		maxK = max(int64(m)*int64(n)/4, int64(m)+int64(k)+int64(n))
	}
	l, ok := scan(a, m, k, false, limit)
	if !ok {
		return nil, false
	}
	r, ok := scan(b, k, n, true, limit-int64(len(l.value)))
	if !ok {
		return nil, false
	}
	p := assemble(l, r, m, k, n)
	if p.stats.Products > maxK {
		return nil, false
	}
	return p, true
}

// Test up to 64 adjacent pairs in eight equally spaced runs. A sample
// only rejects the optimization. No incoming value is trusted on this
// basis. A caller can always request the full scan with an explicit cap.
func denseSample(x []float32, h, w int, cols bool) bool {
	if h < 9 || w < 9 {
		return false
	}
	stride, first, width, rows := w, w, w, h-1
	if cols {
		stride, first, width, rows = 1, 1, w-1, h
	}
	count := 0
	for i := range 8 {
		row := i * (rows - 1) / 7
		j := (i * 5) % 8
		col := j * (width - 8) / 7
		pos := first + row*w + col
		for z := range 8 {
			if x[pos+z] != x[pos+z-stride] {
				count++
			}
		}
		if count > 32 {
			return true
		}
	}
	return false
}

// RetainedBytes counts backing array capacities, including unused space
// from appends, unlike the encoded lengths reported in Stats.
func (p *Plan) RetainedBytes() int64 {
	return 8*int64(cap(p.reset)) + p.left.retainedBytes() + p.right.retainedBytes()
}

func (s *side) retainedBytes() int64 {
	return 4 * (int64(cap(s.parent)) + int64(cap(s.order)) + int64(cap(s.offset)) + int64(cap(s.value)) + int64(cap(s.index)))
}

func scan(x []float32, h, w int, cols bool, limit int64) (side, bool) {
	vertices := h
	if cols {
		vertices = w
	}
	var s side
	s.parent = make([]int32, vertices)
	for i := 1; i < vertices; i++ {
		s.parent[i] = int32(i)
	}
	s.offset = make([]uint32, h+1)
	guess := int(min(limit, int64(len(x)), int64(h)+int64(w)))
	s.value = make([]float32, 0, guess)
	s.index = make([]uint32, 0, guess)
	for i := range h {
		row := x[i*w : (i+1)*w]
		if cols {
			if !s.change(0, row[0], 0, limit) || !s.differences(row[1:], row[:w-1], 1, limit) {
				return side{}, false
			}
		} else if i == 0 {
			for j, v := range row {
				if !s.change(j, v, 0, limit) {
					return side{}, false
				}
			}
		} else if !s.differences(row, x[(i-1)*w:i*w], 0, limit) {
			return side{}, false
		}
		s.offset[i+1] = uint32(len(s.value))
	}
	return s, true
}

// Use bitwise comparisons so a negative zero cannot hide next to a
// positive zero. Every skipped value equals a previously checked value;
// this also holds for overlapping adjacent slices of a right input row.
func (s *side) change(j int, x, y float32, limit int64) bool {
	u := math.Float32bits(x)
	if u == math.Float32bits(y) {
		return true
	}
	if u == 1<<31 || u&0x7fffffff >= 0x7f800000 || !exact(x, y) || int64(len(s.value)) >= limit {
		return false
	}
	s.index = append(s.index, uint32(j))
	s.value = append(s.value, x-y)
	return true
}

// Comparing fixed-size arrays of words lets the Go compiler use its
// optimized equality routine. Every read is entirely within both slices.
func (s *side) differences(x, y []float32, start int, limit int64) bool {
	const block = 32
	j := 0
	for ; j <= len(x)-block; j += block {
		a := (*[block]uint32)(unsafe.Pointer(&x[j]))
		b := (*[block]uint32)(unsafe.Pointer(&y[j]))
		if *a == *b {
			continue
		}
		for u := range block {
			if a[u] != b[u] && !s.change(j+u+start, x[j+u], y[j+u], limit) {
				return false
			}
		}
	}
	for ; j < len(x); j++ {
		if !s.change(j+start, x[j], y[j], limit) {
			return false
		}
	}
	return true
}
