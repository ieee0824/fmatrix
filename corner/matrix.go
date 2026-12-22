// Package corner multiplies integer matrices from sparse mixed
// differences. Rows and columns are zero based. With entries outside
// the top and left edges set to zero, the corner at (i,j) is
//
//	A[i,j] - A[i-1,j] - A[i,j-1] + A[i-1,j-1].
//
// Matrices can be constructed directly from these nonzeros. A plan
// never expands either operand or allocates a table of inner products.
package corner

import (
	"errors"
	"math"
	"slices"
)

var (
	ErrShape = errors.New("corner: invalid dimensions or slice length")
	ErrEntry = errors.New("corner: noncanonical or out-of-bounds difference")
	ErrRange = errors.New("corner: cannot certify signed 64-bit range")
)

// Entry adds Value to every element weakly below and to the right of
// (Row,Col). Its in-memory size is sixteen bytes on 32- and 64-bit Go.
type Entry struct {
	Row, Col int32
	Value    int64
}

// Matrix retains its mixed differences in row-major order.
// A constructed Matrix is immutable and safe for concurrent readers.
type Matrix struct {
	m, n  int
	data  []Entry
	bound int64
}

func valid(m, n int) bool {
	return m > 0 && n > 0 && m <= math.MaxInt32 && n <= math.MaxInt32
}

func fits(size, m, n int) bool {
	return valid(m, n) && size/n == m && size%n == 0
}

func less(a, b Entry) int {
	if a.Row != b.Row {
		return int(a.Row - b.Row)
	}
	return int(a.Col - b.Col)
}

// New constructs an m by n matrix without an m*n or inner-dimension
// allocation. Entries may be unsorted but must be nonzero and unique
// by position. The sum of their magnitudes bounds every matrix entry.
func New(m, n int, entries []Entry) (*Matrix, error) {
	if !valid(m, n) {
		return nil, ErrShape
	}
	var bound int64
	sorted := true
	for i, e := range entries {
		if e.Row < 0 || int(e.Row) >= m || e.Col < 0 || int(e.Col) >= n || e.Value == 0 {
			return nil, ErrEntry
		}
		if i > 0 && less(entries[i-1], e) >= 0 {
			sorted = false
		}
		v := e.Value
		if v < 0 {
			v = -v
		}
		if v < 0 || math.MaxInt64-bound < v {
			return nil, ErrRange
		}
		bound += v
	}
	a := &Matrix{m: m, n: n, data: slices.Clone(entries), bound: bound}
	if !sorted {
		slices.SortFunc(a.data, less)
		for i := 1; i < len(a.data); i++ {
			if less(a.data[i-1], a.data[i]) == 0 {
				return nil, ErrEntry
			}
		}
	}
	return a, nil
}

// Pack reads a dense row-major matrix of signed 32-bit integers.
// It records the exact maximum magnitude, which can give a much
// tighter product certificate than the sum of corner magnitudes.
func Pack(values []int32, m, n int) (*Matrix, error) {
	if !fits(len(values), m, n) {
		return nil, ErrShape
	}
	a := &Matrix{m: m, n: n}
	var low, high int32
	for i := 0; i < m; i++ {
		var last int64
		offset := i * n
		for j, v := range values[offset : offset+n] {
			low = min(low, v)
			high = max(high, v)
			vertical := int64(v)
			if i > 0 {
				vertical -= int64(values[offset-n+j])
			}
			if vertical != last {
				a.data = append(a.data, Entry{int32(i), int32(j), vertical - last})
			}
			last = vertical
		}
	}
	a.bound = max(-int64(low), int64(high))
	return a, nil
}

// Dims reports the logical row and column counts.
func (a *Matrix) Dims() (rows, cols int) { return a.m, a.n }

// Count returns the number of nonzero mixed differences.
func (a *Matrix) Count() int { return len(a.data) }

// Bytes returns the retained array capacity, excluding the Go header.
func (a *Matrix) Bytes() int64 { return 16 * int64(cap(a.data)) }

// Bound is an upper bound on the magnitude of every represented value.
func (a *Matrix) Bound() int64 { return a.bound }

// Entries appends the differences in row-major order to dst.
func (a *Matrix) Entries(dst []Entry) []Entry { return append(dst, a.data...) }

// Expand reconstructs the matrix into row-major storage.
func (a *Matrix) Expand(dst []int64) error {
	if a == nil || !fits(len(dst), a.m, a.n) {
		return ErrShape
	}
	clear(dst)
	for _, e := range a.data {
		dst[int(e.Row)*a.n+int(e.Col)] = e.Value
	}
	restore(dst, a.n)
	return nil
}

// restore integrates the columns and rows, with no auxiliary arrays.
func restore(dst []int64, n int) {
	first := dst[:n]
	for j := 1; j < n; j++ {
		first[j] += first[j-1]
	}
	for i := n; i < len(dst); i += n {
		prev, cur := dst[i-n:i], dst[i:i+n]
		var v int64
		for j, x := range cur {
			v += x
			cur[j] = prev[j] + v
		}
	}
}
