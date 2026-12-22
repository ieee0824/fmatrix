package residual

import (
	"errors"
	"math"
)

// Change increments one inner coordinate by Delta starting at Vertex.
// Vertices are rows on the left and columns on the right. Each input
// stream must be strictly ordered by (Vertex,Axis). The preceding row
// and column before vertex 0 are zero.
type Change struct {
	Vertex, Axis int
	Delta        float32
}

var ErrChanges = errors.New("residual: changes must be ordered, unique, nonzero and exactly accumulable")

// FromChanges builds both path factors directly from sparse increments.
// No dense operands are allocated or read. The construction takes
// O(m+n+k+len(left)+len(right)) time and O(k) temporary space.
// Every original coordinate must be exactly representable in FP32.
func FromChanges(m, k, n int, left, right []Change) (*Plan, error) {
	if !size(m, k) || !size(k, n) || !size(m, n) {
		return nil, ErrShape
	}
	if len(left) > m*k || len(right) > k*n {
		return nil, ErrChanges
	}
	values := make([]float32, k)
	l, ok := fromStream(left, m, k, false, values)
	if !ok {
		return nil, ErrChanges
	}
	clear(values)
	r, ok := fromStream(right, n, k, true, values)
	if !ok {
		return nil, ErrChanges
	}
	return assemble(l, r, m, k, n), nil
}

func fromStream(stream []Change, h, k int, cols bool, values []float32) (side, bool) {
	rows := h
	if cols {
		rows = k
	}
	s := side{forest: forest{parent: make([]int32, h)}}
	for i := 1; i < h; i++ {
		s.parent[i] = int32(i)
	}
	s.offset = make([]uint32, rows+1)
	lastV, lastT := -1, -1
	for _, e := range stream {
		j, t := e.Vertex, e.Axis
		if j < 0 || j >= h || t < 0 || t >= k || j < lastV || j == lastV && t <= lastT || e.Delta == 0 {
			return side{}, false
		}
		// Exclude nonfinite deltas even when the previous value is zero.
		if math.Float32bits(e.Delta)&0x7fffffff >= 0x7f800000 || !exact(values[t], -e.Delta) {
			return side{}, false
		}
		values[t] += e.Delta
		if cols {
			s.offset[t+1]++
		} else {
			s.offset[j+1]++
		}
		lastV, lastT = j, t
	}
	for i := range rows {
		s.offset[i+1] += s.offset[i]
	}
	s.index = make([]uint32, len(stream))
	s.value = make([]float32, len(stream))
	var head []uint32
	if cols {
		head = append([]uint32(nil), s.offset[:k]...)
	}
	for i, e := range stream {
		at, num := i, e.Axis
		if cols {
			at, num = int(head[e.Axis]), e.Vertex
			head[e.Axis]++
		}
		s.index[at] = uint32(num)
		s.value[at] = e.Delta
	}
	return s, true
}
