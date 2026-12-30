package main

import "math/bits"

// Bound all products, including d * sum(extra), by a small multiple of
// d^4. This cap is for the checker, not the mathematical construction.
const maxLeaves = 1 << 14

func extra(m int) int64 {
	n := int64(m)
	return (n - 1) * (n - 2) * (n + 3) / 6
}

func marginal(t int) int64 {
	n := int64(t)
	return n * (n + 3) / 2
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type tree struct{ kids []*tree }

func branch(kids ...*tree) *tree { return &tree{kids: kids} }

// price[h+1] is for score bound h. Level -1 is also a single leaf.
// value is d times the optimal objective at price j/d.
// At >= d leaves, only the saturation flag (leaves == d) is needed,
// plus the branching decision if no child is already saturated.
type quote struct {
	leaves, middle int
	cost, value    int64
}

func price(d, degree, h int, j int64) []quote {
	p := make([]quote, h+2)
	p[0] = quote{leaves: 1, value: j}
	p[1] = p[0]
	scale := int64(d)
	for level := 1; level <= h; level++ {
		a, b := p[level], p[level-1]
		if a.leaves >= d {
			p[level+1] = quote{leaves: d}
			continue
		}
		lo, hi := 0, degree-1
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if scale*marginal(mid) <= b.value {
				lo = mid
			} else {
				hi = mid
			}
		}
		t := lo
		n := 2*a.leaves + t*b.leaves
		q := quote{leaves: minInt(n, d), middle: t}
		if n < d {
			q.cost = 2*a.cost + int64(t)*b.cost + extra(t+2)
			q.value = j*int64(n) - scale*q.cost
		}
		p[level+1] = q
	}
	return p
}

type certificate struct {
	h      int
	j      int64 // low price numerator; -1 if the binary tree fits
	lo, hi []quote
}

func certify(d, degree int, budget int64) certificate {
	scale := int64(d)
	for h := 1; h <= bits.Len(uint(d-1)); h++ {
		if 1<<h >= d {
			return certificate{h: h, j: -1}
		}
		left, right := int64(0), scale*marginal(degree-2)
		if price(d, degree, h, right)[h+1].leaves < d {
			continue
		}
		for right-left > 1 {
			mid := (left + right) / 2
			if price(d, degree, h, mid)[h+1].leaves < d {
				left = mid
			} else {
				right = mid
			}
		}
		lo := price(d, degree, h, left)
		q := lo[h+1]
		if scale*q.cost+left*int64(d-q.leaves) <= scale*budget {
			return certificate{h: h, j: left, lo: lo, hi: price(d, degree, h, right)}
		}
	}
	panic("no binary certificate")
}

func balanced(n int) *tree {
	if n == 1 {
		return branch()
	}
	return branch(balanced(n/2), balanced(n-n/2))
}

// Only called on an unsaturated state.
func materialize(h int, p []quote) *tree {
	if h <= 0 {
		return branch()
	}
	k := p[h+1].middle
	u := &tree{kids: make([]*tree, k+2)}
	u.kids[0] = materialize(h-1, p)
	for i := 1; i <= k; i++ {
		u.kids[i] = materialize(h-2, p)
	}
	u.kids[k+1] = materialize(h-1, p)
	return u
}

// Every physical boundary is visited once. The closing boundary costs zero.
func weights(u *tree, out *[]int64) {
	m := int64(len(u.kids))
	for i, v := range u.kids {
		if i > 0 {
			*out = append(*out, (m-2)*(m+3)) // six times e(m)/(m-1)
		}
		weights(v, out)
	}
}

// Project onto [lo,hi), deleting empty nodes and contracting unary ones.
func project(u *tree, lo, hi int, pos *int) *tree {
	if len(u.kids) == 0 {
		i := *pos
		*pos = i + 1
		if i >= lo && i < hi {
			return u
		}
		return nil
	}
	var kids []*tree
	for _, child := range u.kids {
		if v := project(child, lo, hi, pos); v != nil {
			kids = append(kids, v)
		}
	}
	switch len(kids) {
	case 0:
		return nil
	case 1:
		return kids[0]
	default:
		return branch(kids...)
	}
}

func window(u *tree, k int) *tree {
	if k == 1 {
		return branch()
	}
	var w []int64
	weights(u, &w)
	w = append(w, 0)
	n := len(w)
	var sum int64
	for _, v := range w[:k-1] {
		sum += v
	}
	first, best := 0, sum
	for i := 1; i < n; i++ {
		sum += w[(i+k-2)%n] - w[i-1]
		if sum < best {
			first, best = i, sum
		}
	}
	pos := 0
	if first+k <= n {
		return project(u, first, first+k, &pos)
	}
	left := project(u, first, n, &pos)
	pos = 0
	return branch(left, project(u, 0, first+k-n, &pos))
}

// First grow every existing child, then insert new middle children before
// the right endpoint. Return the one partial package for a new binary root.
func expand(u *tree, h int, hi []quote, need *int) *tree {
	if h <= 0 || *need == 0 {
		return nil
	}
	for i, child := range u.kids {
		level := h - 1
		if i != 0 && i+1 != len(u.kids) {
			level--
		}
		tail := expand(child, level, hi, need)
		if *need == 0 {
			return tail
		}
	}
	for len(u.kids)-2 < hi[h+1].middle && *need > 0 {
		n := hi[h-1].leaves
		child := materialize(h-2, hi)
		if *need < n {
			k := *need
			*need = 0
			return window(child, k)
		}
		*need -= n
		last := len(u.kids) - 1
		u.kids = append(u.kids, u.kids[last])
		u.kids[last] = child
	}
	return nil
}

func (c certificate) witness(d int) *tree {
	if c.j < 0 {
		return balanced(d)
	}
	u := materialize(c.h, c.lo)
	need := d - c.lo[c.h+1].leaves
	tail := expand(u, c.h, c.hi, &need)
	if need != 0 {
		panic("high-price tree too small")
	}
	if tail != nil {
		return branch(u, tail)
	}
	return u
}
