package factorgrid

import (
	"errors"
	"math/bits"
)

// ErrJohnson means the input is not a complete, nontrivial
// fixed-weight layer with integral endpoint multipliers and base.
var ErrJohnson = errors.New("factorgrid: expected a complete Johnson layer with integer scales")

type layer struct {
	binomial
	base       uint64
	rows, cols []place
}

// Recover Q from an adjacent matched pair. The cross ratio is Q^2,
// which can exceed 64 bits even on valid 2 by 2 inputs. Cancel the
// denominator first and compare exact two-word squares.
func squareBase(a, b, c, d uint64) uint64 {
	for _, den := range [2]uint64{c, d} {
		g := gcd(a, den)
		a, den = a/g, den/g
		if b%den != 0 {
			return 0
		}
		b /= den
	}
	h, l := bits.Mul64(a, b)
	if q := root128(h, l); q >= 2 {
		return q
	}
	return 0
}

// root128 returns zero for a nonsquare.
func root128(h, l uint64) uint64 {
	var root uint64
	for bit := uint64(1) << 63; bit != 0; bit >>= 1 {
		t := root | bit
		u, v := bits.Mul64(t, t)
		if u == h && v == l {
			return t
		}
		if u < h || u == h && v < l {
			root = t
		}
	}
	return 0
}

func (b binomial) unrank(id int, in []bool) {
	need := b.r
	for i := b.k - 1; i >= 0; i-- {
		in[i] = need > 0 && id >= b.at(i, need)
		if in[i] {
			id -= b.at(i, need)
			need--
		}
	}
}

// Moving from parent to child exchanges a point in the origin
// with a greater one outside. Parent ranks are strictly smaller.
type exchange struct{ parent, add, drop int }

func (b binomial) parents(in []bool) []exchange {
	tree := make([]exchange, b.at(b.k, b.r))
	for i := 1; i < len(tree); i++ {
		b.unrank(i, in)
		drop, add := 0, b.k-1
		for in[drop] {
			drop++
		}
		for !in[add] {
			add--
		}
		in[drop], in[add] = true, false
		j, rank := 0, 0
		for a, used := range in {
			if used {
				j++
				rank += b.at(a, j)
			}
		}
		tree[i] = exchange{rank, add, drop}
	}
	return tree
}

// Every row of distances is generated in one pass over the
// exchange tree, including when k exceeds the host word size.
func distances(tree []exchange, in []bool, start int, out []int) {
	out[0] = start
	for j := 1; j < len(tree); j++ {
		e := tree[j]
		d := out[e.parent]
		if in[e.drop] {
			d++
		}
		if in[e.add] {
			d--
		}
		out[j] = d
	}
}

func identifyLayer(v view) (*layer, error) {
	p, ok := v.pairMetric()
	if !ok {
		return nil, ErrJohnson
	}
	b, ok := layerShape(p)
	if !ok {
		return nil, ErrJohnson
	}
	rank, h, adj, ok := p.identify(v, b)
	if !ok {
		return nil, ErrJohnson
	}
	row, col, ref := p.rr[adj], p.cc[adj], p.cc[0]
	q := squareBase(v.at(0, col), v.at(row, ref), v.at(0, ref), v.at(row, col))
	if q < 2 {
		return nil, ErrJohnson
	}
	power := make([]uint64, b.r+1)
	power[0] = 1
	for i := 1; i <= b.r; i++ {
		hi, w := bits.Mul64(power[i-1], q)
		if hi != 0 || w > 1<<63 {
			return nil, ErrJohnson
		}
		power[i] = w
	}
	return checkLayer(v, p, b, q, rank, h, power)
}

// Verify the candidate on every physical cell, including copies.
// Profile values are indexed by distance and need not be powers.
func checkLayer(v view, p pairing, b binomial, q uint64, rank, h []int, profile []uint64) (*layer, error) {
	ref := p.cc[0]
	// Strip the distance factor on one row and column. The gcd
	// picks the primitive row multiplier vector even with copies.
	l := &layer{b, q, make([]place, v.rows), make([]place, v.cols)}
	var g uint64
	for i, u := range p.row {
		a, d := v.at(i, ref), profile[h[u]]
		if a%d != 0 {
			return nil, ErrJohnson
		}
		g = gcd(g, a/d)
	}
	pivot := v.at(0, ref) / profile[0] / g
	last := representatives(p.col, len(rank))
	for j, u := range p.col {
		a, d := v.at(0, j), profile[h[u]]
		if a%d != 0 || a/d%pivot != 0 {
			return nil, ErrJohnson
		}
		word := rank[u]
		if last[u] != j {
			word = ^word
		}
		l.cols[j] = place{word, signed(a/d/pivot, v.a[j]^v.a[0] < 0)}
	}
	last = representatives(p.row, len(rank))
	member := make([]bool, b.k)
	tree := b.parents(member)
	d := make([]int, len(rank))
	for i, u := range p.row {
		word := rank[u]
		b.unrank(word, member)
		distances(tree, member, h[u], d)
		if last[u] != i {
			word = ^word
		}
		w := v.at(i, ref) / profile[h[u]] / g
		l.rows[i] = place{word, signed(w, v.a[i*v.rs] < 0)}
		for j, y := range l.cols {
			hi, x := bits.Mul64(w, abs(y.scale))
			if hi != 0 {
				return nil, ErrJohnson
			}
			hi, x = bits.Mul64(x, profile[d[y.index()]])
			if hi != 0 || x != v.at(i, j) {
				return nil, ErrJohnson
			}
		}
	}
	return l, nil
}
