package fmatrix

import (
	"encoding/binary"
	"slices"
)

// Panel4Left is the reusable A prefix of the Pi's interleaved FP32
// panel4 or panel4-24 layout. It holds no pointers to the input matrix.
type Panel4Left struct {
	k       int
	compact bool
	data    []byte
}

// PackPiPanel4Left encodes a copy of A, optionally using lossless
// records. Either representation can be retained between column tiles.
func PackPiPanel4Left(a []float32, m, k int, compact bool) (*Panel4Left, bool) {
	if min(m, k) < 1 || max(m, k) > 8192 || !shape(a, m, k) {
		return nil, false
	}
	side := panel4Side{a, m, k, k, 1}
	header := 0
	if compact {
		header = 4
	}
	size := side.bytes(compact)
	data := make([]byte, header+size)
	if compact {
		binary.LittleEndian.PutUint32(data, uint32(size))
	}
	side.write(data[header:], compact)
	return &Panel4Left{k, compact, data}, true
}

// Bytes includes the A-length word in the compact format.
func (p *Panel4Left) Bytes() int { return len(p.data) }

// AppendPi emits the same payload as AppendPiPanel4 with this A.
func (p *Panel4Left) AppendPi(dst []byte, b []float32, n int) ([]byte, bool) {
	if n < 1 || n > 8192 || !shape(b, p.k, n) {
		return dst, false
	}
	side := panel4Side{b, n, p.k, 1, n}
	size := side.bytes(p.compact)
	dst = append(slices.Grow(dst, len(p.data)+size), p.data...)
	start := len(dst)
	dst = dst[:start+size]
	side.write(dst[start:], p.compact)
	return dst, true
}

// RightPanelBytes measures the number of bytes per independently splittable
// unit of B. It returns the width in columns, then the lengths. The final
// unit may have fewer columns. Concatenated units have additive byte costs
// even though records from different depth slabs appear in another order.
func (p *Panel4Left) RightPanelBytes(b []float32, n int) (int, []int, bool) {
	if n < 1 || n > 8192 || !shape(b, p.k, n) {
		return 0, nil, false
	}
	// Each group of 4 columns contributes four values per padded depth.
	// All full slabs have 64 levels. At the last slab, choose a width
	// that ends exactly at a 64-value record boundary. Depth is even,
	// so the least admissible power of two is always <= 32.
	unit := 4
	if p.compact {
		even := (p.k + 1) &^ 1
		for unit*even%64 != 0 {
			unit *= 2
		}
	}
	sizes := make([]int, (n+unit-1)/unit)
	for start := 0; start < n; start += unit {
		cols := min(unit, n-start)
		side := panel4Side{b[start:], cols, p.k, 1, n}
		sizes[start/unit] = side.bytes(p.compact)
	}
	return unit, sizes, true
}
