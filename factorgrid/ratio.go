// Package factorgrid finds the finest rectangular Kronecker factors
// of a positive matrix, up to arbitrary row/column scalings and independent
// permutations. It also allows nonzero signed row and column multipliers.
// Proportional rows and columns are combined before the finest factors
// are reported. A single factor is always possible for a nontrivial core.
package factorgrid

import (
	"cmp"
	"errors"
	"math/bits"
	"slices"
)

var (
	ErrShape = errors.New("factorgrid: invalid shape")
	ErrSign  = errors.New("factorgrid: zeros or signs not separable into row and column signs")
	ErrWork  = errors.New("factorgrid: short workspace")
)

func abs(x int64) uint64 {
	if x < 0 {
		return -uint64(x)
	}
	return uint64(x)
}

type view struct {
	a                  []int64
	rows, cols, rs, cs int
}

func (v view) transpose() view    { return view{v.a, v.cols, v.rows, v.cs, v.rs} }
func (v view) at(i, j int) uint64 { return abs(v.a[i*v.rs+j*v.cs]) }
func source(a []int64, m, n int) (view, error) {
	if m < 1 || n < 1 || len(a)/m != n || len(a)%m != 0 {
		return view{}, ErrShape
	}
	for i := range m {
		row := a[i*n : (i+1)*n]
		for j, x := range row {
			if x == 0 || x^row[0]^a[j]^a[0] < 0 {
				return view{}, ErrSign
			}
		}
	}
	return view{a, m, n, n, 1}, nil
}

// No floating-point quotients, rounded logarithms or truncated keys.
type fraction struct{ p, q uint64 }

func (v view) ratio(i, j int) fraction { return fraction{v.at(i, j), v.at(0, j)} }
func (f fraction) cmp(g fraction) int {
	hi, lo := bits.Mul64(f.p, g.q)
	h, l := bits.Mul64(f.q, g.p)
	if hi != h {
		return cmp.Compare(hi, h)
	}
	return cmp.Compare(lo, l)
}

// Four 64-bit factors occupy at most four words. Words are little endian.
func product(a, b, c, d uint64) [4]uint64 {
	if a|b|c|d <= 65535 {
		return [4]uint64{a * b * c * d}
	}
	h, l := bits.Mul64(a, b)
	c1, c0 := bits.Mul64(l, c)
	c2, t := bits.Mul64(h, c)
	c1, k := bits.Add64(c1, t, 0)
	c2 += k
	d1, d0 := bits.Mul64(c0, d)
	d2, t := bits.Mul64(c1, d)
	d1, k = bits.Add64(d1, t, 0)
	d3, t := bits.Mul64(c2, d)
	d2, k = bits.Add64(d2, t, k)
	return [4]uint64{d0, d1, d2, d3 + k}
}

// Compare f*g with h*k.
func compare(f, g, h, k fraction) int {
	x := product(f.p, g.p, h.q, k.q)
	y := product(h.p, k.p, f.q, g.q)
	for i := 3; i >= 0; i-- {
		if x[i] != y[i] {
			return cmp.Compare(x[i], y[i])
		}
	}
	return 0
}

type observation struct {
	lo, hi fraction
	row    int
}

// Sort by max_y (Axy/A0y) divided by min_y (Axy/A0y).
// A row that changes two independent nontrivial factors must
// be preceded by both corresponding one-part changes.
func (v view) order() []observation {
	if v.cols < bits.Len(uint(v.rows)) {
		return v.tallOrder()
	}
	out := make([]observation, 0, v.rows-1)
	for i := 1; i < v.rows; i++ {
		lo := v.ratio(i, 0)
		hi := lo
		for j := 1; j < v.cols; j++ {
			r := v.ratio(i, j)
			if r.cmp(lo) < 0 {
				lo = r
			}
			if r.cmp(hi) > 0 {
				hi = r
			}
		}
		if hi.cmp(lo) != 0 {
			out = append(out, observation{lo, hi, i})
		}
	}
	slices.SortFunc(out, func(a, b observation) int {
		if c := compare(a.hi, b.lo, b.hi, a.lo); c != 0 {
			return c
		}
		return cmp.Compare(a.row, b.row)
	})
	return out
}
