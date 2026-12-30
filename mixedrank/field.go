// Package mixedrank assigns blocks to two orientations, certifies
// bounds on the sum of local ranks, and executes exact matrix products.
// A block is not required to be equal or proportional to any other.
// Prime-field products and lifted integer products have separate APIs.
package mixedrank

import (
	"errors"
	"math"
)

// Prime is the modulus of the field used to test dependencies.
// Its elements are represented by residues 0,...,Prime-1.
const Prime = 65521

var (
	ErrShape   = errors.New("mixedrank: invalid shape, input size or index range")
	ErrSplit   = errors.New("mixedrank: invalid assignment or dependence certificate")
	ErrOptions = errors.New("mixedrank: invalid search options")
	ErrWork    = errors.New("mixedrank: invalid product shape or insufficient workspace")
)

// Shape separates the dimensions of the matrix from its block sizes.
// Rows and Cols must be positive multiples of Height and Width.
type Shape struct {
	Rows, Cols, Height, Width int
}

// Pair selects one physical column vector and one physical row vector
// in the same block. The scalar at their intersection may be zero.
type Pair struct {
	Block int // row-major block index
	P, Q  int // within-block row and column
}

// Split assigns every block and optionally carries a lower-bound
// certificate for the rank sum. All blocks, including zero blocks,
// participate in the formal sizes of the chosen bundles.
type Split struct {
	ByRow   []bool
	Witness []Pair
}

type grid struct {
	Shape
	a      []uint16
	nr, nc int
}

// Bound index arithmetic and reject impossible single buffers before
// allocating. Even a field product with only one right-hand column may
// need Rows+peak uint64 words. The residual tests can also use several
// literal vertices per coefficient. This size ceiling is not a promise
// about peak memory or the host's available RAM.
func (s Shape) valid(length int) bool { return s.fits(length, math.MaxInt) }
func (s Shape) fits(length, limit int) bool {
	return min(s.Rows, s.Cols, s.Height, s.Width) > 0 && max(s.Rows, s.Cols) <= math.MaxInt32 &&
		s.Rows%s.Height == 0 && s.Cols%s.Width == 0 &&
		length/s.Rows == s.Cols && length%s.Rows == 0 && length <= limit/256
}
func field(a []uint16, s Shape) (grid, error) {
	if !s.valid(len(a)) {
		return grid{}, ErrShape
	}
	for _, x := range a {
		if x >= Prime {
			return grid{}, ErrShape
		}
	}
	return grid{s, a, s.Rows / s.Height, s.Cols / s.Width}, nil
}

// Each side has 'count' bundles, vectors of dimension 'dim', and
// 'span' different vector positions within one block.
type side struct {
	grid
	row                     bool
	count, span, dim, other int
}

func (g grid) side(row bool) side {
	if row {
		return side{g, true, g.nr * g.Width, g.Width, g.Height, g.nc}
	}
	return side{g, false, g.nc * g.Height, g.Height, g.Width, g.nr}
}
func (s side) key(e, t int) int {
	if s.row {
		return e/s.nc*s.span + t
	}
	return e%s.nc*s.span + t
}

// block returns the j-th candidate block in block row/column u.
func (s side) block(u, j int) int {
	if s.row {
		return u*s.nc + j
	}
	return j*s.nc + u
}

// Index of the external operand or result for a selected vector.
func (s side) outer(e, t int) int {
	if s.row {
		return e%s.nc*s.span + t
	}
	return e/s.nc*s.span + t
}
func (s side) at(e, t int) (int, int) {
	base := e/s.nc*s.Height*s.Cols + e%s.nc*s.Width
	if s.row {
		return base + t, s.Cols
	}
	return base + t*s.Cols, 1
}
func (s side) get(e, t int, v []uint16) {
	pos, step := s.at(e, t)
	for j := range s.dim {
		v[j] = s.a[pos]
		pos += step
	}
}
func (s side) ticket(e, t int) Pair {
	if s.row {
		return Pair{e, t % s.Height, t}
	}
	return Pair{e, t, t % s.Width}
}

func mult(x, y uint16) uint16 { return uint16(uint32(x) * uint32(y) % Prime) }
func sub(x, y, c uint16) uint16 {
	return uint16((uint32(x) + Prime*(Prime-1) - uint32(y)*uint32(c)) % Prime)
}
func plus(x, y, c uint16) uint16 {
	return uint16((uint32(x) + uint32(y)*uint32(c)) % Prime)
}

func inverse(x uint16) uint16 {
	if x == 0 {
		panic("mixedrank: zero pivot")
	}
	y := uint16(1)
	for n := Prime - 2; n > 0; n >>= 1 {
		if n&1 != 0 {
			y = mult(y, x)
		}
		x = mult(x, x)
	}
	return y
}

type pivot struct {
	at, id     int
	line, comb []uint16
}
type basis []pivot

// reduce replaces the vector by a residual. If coords is non-nil
// it also returns the coefficients in the ORIGINAL independent
// vectors, not the normalized pivot lines.
func (b basis) reduce(v, coords []uint16) int {
	if coords != nil {
		clear(coords[:len(b)])
	}
	for _, p := range b {
		factor := v[p.at]
		if factor == 0 {
			continue
		}
		for j, z := range p.line {
			v[j] = sub(v[j], z, factor)
		}
		if coords != nil {
			for j, z := range p.comb {
				coords[j] = plus(coords[j], z, factor)
			}
		}
	}
	for j, x := range v {
		if x != 0 {
			return j
		}
	}
	return -1
}
func (b basis) insert(v, coords []uint16, at, id int) basis {
	inv := inverse(v[at])
	p := pivot{at: at, id: id, line: make([]uint16, len(v))}
	for j, x := range v {
		p.line[j] = mult(x, inv)
	}
	if coords != nil {
		p.comb = make([]uint16, len(b)+1)
		for j, x := range coords[:len(b)] {
			p.comb[j] = sub(0, x, inv)
		}
		p.comb[len(b)] = inv
	}
	return append(b, p)
}

// cache keeps one independent basis per bundle. Only the algorithm
// that needs exchanges stores the coordinates of the pivot lines.
type cache struct {
	side
	bases []basis
	v, c  []uint16
}

func (s side) cache(track bool) cache {
	f := cache{s, make([]basis, s.count), make([]uint16, s.dim), nil}
	if track {
		f.c = make([]uint16, s.dim)
	}
	return f
}

func (f *cache) test(e, t int) int {
	f.get(e, t, f.v)
	return f.bases[f.key(e, t)].reduce(f.v, f.c)
}
func (f *cache) add(e, t, at, id int) {
	j := f.key(e, t)
	f.bases[j] = f.bases[j].insert(f.v, f.c, at, id)
}

// Insert on both sides or neither. A zero at (p,q) does not imply
// that the corresponding column or the corresponding row is zero.
func (g grid) check(pairs []Pair, track bool) (cache, cache, bool) {
	l, r := g.side(true).cache(track), g.side(false).cache(track)
	for i, x := range pairs {
		e, p, q := x.Block, x.P, x.Q
		if e < 0 || e >= g.nr*g.nc || p < 0 || p >= g.Height || q < 0 || q >= g.Width {
			return l, r, false
		}
		u, v := l.test(e, q), r.test(e, p)
		if u < 0 || v < 0 {
			return l, r, false
		}
		l.add(e, q, u, i)
		r.add(e, p, v, i)
	}
	return l, r, true
}
