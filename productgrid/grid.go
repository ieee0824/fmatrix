// Package productgrid discovers a scaled Kronecker product of factors
// J + delta*I, with J all ones, from a dense matrix. Axis count, sizes,
// positive integral deltas, signed nonzero integer row and column
// scales and independent row and column permutations are all unknown.
// Compile verifies every entry over the integers. Application uses
// int64 arithmetic modulo 2^64, including for intermediate values.
package productgrid

import (
	"errors"
	"math/bits"
	"slices"
	"unsafe"
)

var (
	ErrShape = errors.New("productgrid: invalid shape")
	ErrGrid  = errors.New("productgrid: no complete product with the required scales")
	ErrWork  = errors.New("productgrid: short workspace")
)

// Axis specifies J + Delta*I. The first axis varies fastest.
type Axis struct {
	Width int
	Delta int64
}
type slot struct {
	index int
	scale int64
}

// Matrix owns its program and can be shared by independent callers.
type Matrix struct {
	pairs      bool
	axes       []Axis
	rows, cols []slot
}

// Compile accepts an n by n row-major matrix, n>=2. It uses O(n)
// auxiliary words and O(n²) word operations on fixed-width integers.
func Compile(a []int64, n int) (*Matrix, error) {
	if n < 2 || len(a)/n != n || len(a)%n != 0 {
		return nil, ErrShape
	}
	s := normalize(a, n)
	if s == nil {
		return nil, ErrGrid
	}
	p := s.build()
	if p == nil || !p.certify(a) {
		return nil, ErrGrid
	}
	return p, nil
}

type line struct {
	weight  uint64
	singles []int
}

func (s *source) build() *Matrix {
	n := s.n
	d := make([]uint64, n)
	for i := range n {
		d[i] = s.distance(i, 0)
		if d[i] == 0 || i > 0 && d[i] == 1 {
			return nil
		}
	}
	// A point differs in just one coordinate iff its interval from
	// the origin has no third point. Product distances may collide.
	var axes []line
outer:
	for i := 1; i < n; i++ {
		for j := 1; j < n; j++ {
			if d[j] < d[i] && d[i]%d[j] == 0 && s.distance(i, j) == d[i]/d[j] {
				continue outer
			}
		}
		for h, f := range axes {
			if d[i] == f.weight && s.distance(i, f.singles[0]) == f.weight {
				axes[h].singles = append(f.singles, i)
				continue outer
			}
		}
		axes = append(axes, line{d[i], []int{i}})
	}

	width, peak := 1, uint64(1)
	p := &Matrix{axes: make([]Axis, len(axes)), rows: make([]slot, n), cols: make([]slot, n)}
	for i, f := range axes {
		w := len(f.singles) + 1
		if width > n/w || peak > s.peak/f.weight {
			return nil
		}
		p.axes[i] = Axis{w, int64(f.weight - 1)}
		width *= w
		peak *= f.weight
	}
	if width != n || peak != s.peak {
		return nil
	}

	// In each class moving the origin to a single point strictly
	// shortens the distance precisely for the matching nonzero digit.
	for i := range n {
		pos := 0
		stride := 1
		for _, f := range axes {
			digit := 0
			for a, j := range f.singles {
				if s.distance(i, j) < d[i] {
					if digit != 0 {
						return nil
					}
					digit = a + 1
				}
			}
			pos += digit * stride
			stride *= len(f.singles) + 1
		}
		if p.rows[pos].scale != 0 {
			return nil
		}
		j := s.col[i]
		u, v := int64(s.rowScale[i]), int64(s.colScale[j])
		if (s.a[i*n] < 0) != (s.a[0] < 0) {
			u = -u
		}
		if s.a[j] < 0 {
			v = -v
		}
		p.rows[pos] = slot{i, u}
		p.cols[pos] = slot{j, v}
	}
	return p
}

// Expand one scaled row by copying the partial product to new digits.
// The partial lengths sum to less than 2n, even with log2(n) axes.
func (p *Matrix) certify(a []int64) bool {
	n := len(p.rows)
	tmp := make([]uint64, n)
	for i, r := range p.rows {
		tmp[0] = mag(r.scale)
		stride := 1
		for _, f := range p.axes {
			digit := i / stride % f.Width
			w := uint64(f.Delta) + 1
			for j := 1; j < f.Width; j++ {
				copy(tmp[j*stride:][:stride], tmp[:stride])
			}
			for j := digit * stride; j < (digit+1)*stride; j++ {
				hi, v := bits.Mul64(tmp[j], w)
				if hi != 0 || v > limit {
					return false
				}
				tmp[j] = v
			}
			stride *= f.Width
		}
		row := a[r.index*n : (r.index+1)*n]
		for j, c := range p.cols {
			v := row[c.index]
			h, l := bits.Mul64(tmp[j], mag(c.scale))
			if h != 0 || l != mag(v) || ((r.scale < 0) != (c.scale < 0)) != (v < 0) {
				return false
			}
		}
	}
	return true
}

// DirectPairs returns a plan sharing the same immutable storage.
// It evaluates each two-symbol axis directly, replacing three additions
// per pair with two. For Delta==1 it also introduces two multiplies.
func (p *Matrix) DirectPairs() *Matrix {
	q := *p
	q.pairs = true
	return &q
}

// Axes returns a copy of the factors in the recovered order.
func (p *Matrix) Axes() []Axis { return slices.Clone(p.axes) }

// Stats counts scalar operations per right-hand column. Both endpoint
// multiplications are charged. The axis loop skips multiplication by 1.
type Stats struct {
	Order, Axes, Additions, Multiplies int
}

func (p *Matrix) Stats() Stats {
	n := len(p.rows)
	s := Stats{Order: n, Axes: len(p.axes), Multiplies: 2 * n}
	for _, f := range p.axes {
		if f.Width == 2 && p.pairs {
			s.Additions += n
			s.Multiplies += n
			continue
		}
		s.Additions += 2*n - n/f.Width
		if f.Delta != 1 {
			s.Multiplies += n
		}
	}
	return s
}

// RetainedBytes counts the plan and backing arrays, excluding allocator
// overhead, scratch, the original input and any copy returned by Axes.
func (p *Matrix) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.axes))*uint64(unsafe.Sizeof(Axis{})) +
		uint64(cap(p.rows)+cap(p.cols))*uint64(unsafe.Sizeof(slot{}))
}

// WorkLen is the required workspace in int64 elements at any width.
func (p *Matrix) WorkLen() int { return len(p.rows) }
