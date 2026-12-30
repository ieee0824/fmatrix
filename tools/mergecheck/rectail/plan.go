package main

import (
	"fmt"
	"math/big"
	"math/bits"
)

// Signed int64 cells can give a scale of +2^63, a difference of +/-2^64,
// or a jump of +/-2^65. Do not merge distinct integer products modulo 2^64
// when we count reuse.
type scalar struct {
	hi int64
	lo uint64
}

func signed(x int64) scalar { return scalar{x >> 63, uint64(x)} }

func mag(x int64) uint64 {
	if x < 0 {
		return -uint64(x)
	}
	return uint64(x)
}

func withSign(x uint64, neg bool) scalar {
	v := scalar{lo: x}
	if neg {
		return scalar{}.minus(v)
	}
	return v
}

func (x scalar) minus(y scalar) scalar {
	lo, borrow := bits.Sub64(x.lo, y.lo, 0)
	return scalar{x.hi - y.hi - int64(borrow), lo}
}

func (x scalar) asInt(dst *big.Int) *big.Int {
	var lo big.Int
	dst.Lsh(dst.SetInt64(x.hi), 64)
	return dst.Add(dst, lo.SetUint64(x.lo))
}

func (x scalar) validScale() bool {
	return x.hi == 0 && x.lo > 0 && x.lo <= 1<<63 ||
		x.hi == -1 && x.lo >= 1<<63
}

// Quotient toward zero. validScale is checked once per column.
func divide(x int64, c scalar) (scalar, scalar) {
	const min = -1 << 63
	if c == (scalar{lo: 1 << 63}) {
		if x == min {
			return signed(-1), scalar{}
		}
		return scalar{}, signed(x)
	}
	if x == min && c == signed(-1) {
		return scalar{lo: 1 << 63}, scalar{}
	}
	v := int64(c.lo)
	return signed(x / v), signed(x % v)
}

type matrix struct {
	rows, cols int
	cells      []int64
}

func (a matrix) valid() bool {
	return a.rows > 0 && a.cols >= 3 && len(a.cells)/a.cols == a.rows &&
		len(a.cells)%a.cols == 0 && a.cols <= (int(^uint(0)>>1)-1)/2
}

func (a matrix) at(i, j int) int64 { return a.cells[i*a.cols+j] }

// Selected preprocessing events, not clock cycles. Rat operations may contain gcds.
type prep struct {
	comparisons, signs, pairs, planeKeys, dotTests int64
	ratios, ratProducts, lcms, primitiveGCDs       int64
	divisions, differences, voteReads, radixMoves  int64
}

// Symbols are raw x[0:n], suffix S[0:n], and T, in that order.
type term struct {
	src int
	c   scalar
}

type plan struct {
	m, n          int
	order         []int
	scale         []scalar // nil for the direct product
	start         []int
	terms         []term
	jumps, extras int
}

func directPlan(a matrix) *plan {
	p := &plan{m: a.rows, n: a.cols, start: make([]int, a.rows+1), terms: make([]term, len(a.cells))}
	for i := range a.rows {
		p.start[i+1] = (i + 1) * a.cols
		for j := range a.cols {
			p.terms[i*a.cols+j] = term{j, signed(a.at(i, j))}
		}
	}
	return p
}

// A verified majority needs no sort. Otherwise use eight low bytes and
// the signed high byte. A difference has high word -1, 0, or 1.
func modal(diff, buf, tmp []scalar, w *prep) scalar {
	var pick scalar
	votes := 0
	for _, x := range diff {
		if votes == 0 {
			pick = x
		}
		if pick == x {
			votes++
		} else {
			votes--
		}
	}
	hits := 0
	for _, x := range diff {
		if x == pick {
			hits++
		}
	}
	w.voteReads += int64(2 * len(diff))
	if hits > len(diff)/2 {
		return pick
	}
	src, dst := diff, buf
	for shift := 0; shift <= 64; shift += 8 {
		key := func(v scalar) byte {
			if shift == 64 {
				return byte(v.hi) ^ 128
			}
			return byte(v.lo >> shift)
		}
		var count [256]int
		for _, v := range src {
			count[key(v)]++
		}
		pos := 0
		for k, f := range count {
			count[k] = pos
			pos += f
		}
		for _, v := range src {
			k := key(v)
			dst[count[k]] = v
			count[k]++
		}
		w.radixMoves += int64(len(src))
		src = dst
		if shift%16 == 0 {
			dst = tmp
		} else {
			dst = buf
		}
	}
	best := 0
	for l := 0; l < len(src); {
		r := l + 1
		for r < len(src) && src[r] == src[l] {
			r++
		}
		if r-l > best { // smallest signed value on ties
			best, pick = r-l, src[l]
		}
		l = r
	}
	return pick
}

func tailPlan(a matrix, order []int, scale []scalar, w *prep) (*plan, error) {
	m, n := a.rows, a.cols
	if !a.valid() || len(order) != n || len(scale) != n {
		return nil, fmt.Errorf("invalid shape or missing scales")
	}
	seen := make([]bool, n)
	for j, k := range order {
		if k < 0 || k >= n || seen[k] || !scale[j].validScale() {
			return nil, fmt.Errorf("invalid order or scale at %d", j)
		}
		seen[k] = true
	}
	p := &plan{m: m, n: n, order: append([]int(nil), order...), scale: append([]scalar(nil), scale...),
		start: make([]int, m+1)}
	diff, buf, tmp := make([]scalar, n-1), make([]scalar, n-1), make([]scalar, n-1)
	rem := make([]scalar, n)
	for i := range m {
		var first, prev scalar
		for k, j := range order {
			q, r := divide(a.at(i, j), scale[k])
			w.divisions++
			rem[k] = r
			if k == 0 {
				first = q
			} else {
				diff[k-1] = q.minus(prev)
				w.differences++
			}
			prev = q
		}
		slope := modal(diff, buf, tmp, w)
		p.terms = append(p.terms, term{n, first}, term{2 * n, slope})
		for k, v := range diff {
			if v != slope {
				p.terms = append(p.terms, term{n + k + 1, v.minus(slope)})
				p.jumps++
			}
		}
		for k, r := range rem {
			if r != (scalar{}) {
				p.terms = append(p.terms, term{order[k], r})
				p.extras++
			}
		}
		p.start[i+1] = len(p.terms)
	}
	return p, nil
}

// Verify every coefficient by a prefix traversal independent of application.
func (p *plan) certify(a matrix) error {
	if p.m != a.rows || p.n != a.cols || !a.valid() {
		return fmt.Errorf("shape mismatch")
	}
	n := p.n
	var v, step, cell, tmp big.Int
	rem := make([]scalar, n)
	for i := range p.m {
		row := p.terms[p.start[i]:p.start[i+1]]
		if p.scale == nil {
			if len(row) != n {
				return fmt.Errorf("bad direct row %d", i)
			}
			for j, t := range row {
				if t.src != j || t.c != signed(a.at(i, j)) {
					return fmt.Errorf("direct coefficient %d,%d", i, j)
				}
			}
			continue
		}
		if len(row) < 2 || row[0].src != n || row[1].src != 2*n {
			return fmt.Errorf("missing base at row %d", i)
		}
		row[0].c.asInt(&v)
		row[1].c.asInt(&step)
		row = row[2:]
		clear(rem)
		for len(row) > 0 && row[len(row)-1].src < n {
			t := row[len(row)-1]
			if t.src < 0 || rem[t.src] != (scalar{}) {
				return fmt.Errorf("invalid residue at row %d", i)
			}
			rem[t.src] = t.c
			row = row[:len(row)-1]
		}
		for k, j := range p.order {
			if k > 0 {
				v.Add(&v, &step)
				if len(row) > 0 && row[0].src == n+k {
					v.Add(&v, row[0].c.asInt(&tmp))
					row = row[1:]
				}
			}
			cell.Mul(&v, p.scale[k].asInt(&tmp))
			cell.Add(&cell, rem[j].asInt(&tmp))
			if !cell.IsInt64() || cell.Int64() != a.at(i, j) {
				return fmt.Errorf("coefficient mismatch at row %d, column %d", i, j)
			}
		}
		if len(row) != 0 {
			return fmt.Errorf("unconsumed jumps at row %d", i)
		}
	}
	return nil
}

// Exact integer application. No coefficient or intermediate is truncated.
func (p *plan) exact(x []int64) []big.Int {
	n := p.n
	s := make([]big.Int, 2*n+1)
	for j := range n {
		s[j].SetInt64(x[j])
	}
	var tmp, product big.Int
	if p.scale != nil {
		for k := n - 1; k >= 0; k-- {
			s[n+k].Mul(p.scale[k].asInt(&tmp), &s[p.order[k]])
			if k+1 < n {
				s[n+k].Add(&s[n+k], &s[n+k+1])
			}
		}
		s[2*n].Set(&s[n+1])
		for k := 2; k < n; k++ {
			s[2*n].Add(&s[2*n], &s[n+k])
		}
	}
	y := make([]big.Int, p.m)
	for i := range p.m {
		for j, t := range p.terms[p.start[i]:p.start[i+1]] {
			product.Mul(t.c.asInt(&tmp), &s[t.src])
			if j == 0 {
				y[i].Set(&product)
			} else {
				y[i].Add(&y[i], &product)
			}
		}
	}
	return y
}
