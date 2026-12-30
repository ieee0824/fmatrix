package main

import (
	"fmt"
	"math/big"
)

// Columns of a lower triangular basis of the integer span of num.
// The selected columns supply den*I. Each insertion is unimodular.
func brHermite(f brFit) brRows {
	h := make(brRows, len(f.pivot))
	for i := range h {
		h[i] = brUnit(len(h), i, f.den)
	}
	for _, v := range f.num {
		for i, col := range h {
			x, y := col[i], v[i]
			if y.Sign() == 0 {
				continue
			}
			var s, t big.Int
			g := new(big.Int).GCD(&s, &t, x, y)
			h[i] = brLinear(&s, col, &t, v)
			a := new(big.Int).Quo(x, g)
			b := new(big.Int).Quo(y, g)
			v = brLinear(a, v, b.Neg(b), col)
		}
		for j, col := range h {
			if v[j].Sign() != 0 || col[j].Sign() <= 0 {
				panic("invalid Hermite elimination")
			}
			for i := range j {
				k := new(big.Int).Div(h[i][j], col[j])
				if k.Sign() != 0 {
					h[i] = brLinear(big.NewInt(1), h[i], k.Neg(k), col)
				}
			}
		}
	}
	return h
}

func brCoordinates(h brRows, v brVec) brVec {
	y := brZero(len(h))
	for i, col := range h {
		var rem big.Int
		y[i].QuoRem(v[i], col[i], &rem)
		if rem.Sign() != 0 {
			panic("column outside integer span")
		}
		v = brLinear(big.NewInt(1), v, new(big.Int).Neg(y[i]), col)
	}
	return y
}

func brDivide(v brVec, d *big.Int) (brVec, bool) {
	out := brZero(len(v))
	for i, x := range v {
		var rem big.Int
		out[i].QuoRem(x, d, &rem)
		if rem.Sign() != 0 {
			return brZero(len(v)), false
		}
	}
	return out, true
}

// The leading coordinates are already exact here.
// Only the last entry in each row of the transposed problem may be bad.
func brRefit(cols brRows, row, initial brVec) brVec {
	rows := make(brRows, len(cols))
	for j, col := range cols {
		rows[j] = append(append(brVec(nil), col...), row[j])
	}
	v := brStrip(rows, 0).normal
	r := len(initial)
	if v == nil || v[r].Sign() == 0 {
		return initial
	}
	z, ok := brDivide(v[:r], new(big.Int).Neg(v[r]))
	if !ok {
		return initial
	}
	loss := func(w brVec) int {
		n := 0
		for j, b := range cols {
			if brDot(w, b).Cmp(row[j]) != 0 {
				n++
			}
		}
		return n
	}
	if loss(z) <= loss(initial) {
		return z
	}
	return initial
}

type brVote struct {
	x *big.Int
	n int
}

// Ties favor the first occurrence. A leading zero is one virtual vote.
func brTop(values brVec) (best, second brVote) {
	seen := make(map[string]int)
	var bins []brVote
	for _, v := range values {
		k := v.String()
		i, ok := seen[k]
		if !ok {
			i = len(bins)
			seen[k] = i
			bins = append(bins, brVote{x: v})
		}
		bins[i].n++
	}
	for _, b := range bins {
		if b.n > best.n {
			best, second = b, best
		} else if b.n > second.n {
			second = b
		}
	}
	return best, second
}

// Only the partition changes when a provisional coordinate is ambiguous.
// individual is a per-column allowance for individual, not group, errors.
func brGroups(data, w brRows, individual int) [][]int {
	indices := make(map[string]int)
	var groups, leaves [][]int
	for i, row := range w {
		key := fmt.Sprint(row)
		j, ok := indices[key]
		if !ok {
			j = len(groups)
			groups = append(groups, nil)
			indices[key] = j
		}
		groups[j] = append(groups[j], i)
	}
	var split func([]int, int)
	split = func(ids []int, depth int) {
		peak := brVote{}
		at := -1
		vals := make(brVec, len(ids))
		for j := range data[0] {
			for a, i := range ids {
				vals[a] = data[i][j]
			}
			_, next := brTop(vals)
			if next.n > peak.n {
				peak, at = next, j
			}
		}
		if peak.n <= (depth+1)*individual {
			leaves = append(leaves, ids)
			return
		}
		var left, right []int
		for _, i := range ids {
			if data[i][at].Cmp(peak.x) == 0 {
				left = append(left, i)
			} else {
				right = append(right, i)
			}
		}
		split(left, depth+1)
		split(right, depth+1)
	}
	for _, ids := range groups {
		split(ids, 0)
	}
	return leaves
}

type brTerm struct {
	i, j int
	x    *big.Int
}

type brPlan struct {
	b            brRows // by columns
	coord        brRows // by group
	group        []int
	shared, cell []brTerm
}

type brCheck struct {
	h                         brRows
	invalid, maxTerms, radius int
}

func brBuild(data brRows, f brFit, individual int, dual bool) (brPlan, brCheck) {
	c := brCheck{h: brHermite(f)}
	p := brPlan{group: make([]int, len(data))}
	for _, col := range f.num {
		p.b = append(p.b, brCoordinates(c.h, col))
	}
	w := make(brRows, len(data))
	for i, row := range data {
		z := brSelect(row, f.pivot)
		y := make(brVec, len(c.h))
		for j, col := range c.h {
			y[j] = brDot(z, col)
		}
		var ok bool
		w[i], ok = brDivide(y, f.den)
		if !ok {
			c.invalid++
		}
		if dual {
			w[i] = brRefit(p.b, row, w[i])
		}
	}
	groups := brGroups(data, w, individual)
	for a, ids := range groups {
		p.coord = append(p.coord, w[ids[0]])
		for _, i := range ids {
			p.group[i] = a
		}
	}
	for j, b := range p.b {
		before := len(p.shared) + len(p.cell)
		missed := 0
		for a, ids := range groups {
			z := brDot(p.coord[a], b)
			values := brVec{new(big.Int)}
			for _, i := range ids {
				v := new(big.Int).Sub(data[i][j], z)
				values = append(values, v)
				if v.Sign() != 0 {
					missed++
				}
			}
			best, _ := brTop(values)
			if best.x.Sign() != 0 {
				p.shared = append(p.shared, brTerm{a, j, best.x})
			}
			for k, i := range ids {
				e := new(big.Int).Sub(values[k+1], best.x)
				if e.Sign() != 0 {
					p.cell = append(p.cell, brTerm{i, j, e})
				}
			}
		}
		c.radius = max(c.radius, missed)
		c.maxTerms = max(c.maxTerms, len(p.shared)+len(p.cell)-before)
	}
	return p, c
}

// Count the actual multiply/add pairs, including zero and unit factors.
// Copying from the group to an output row uses no arithmetic.
func (p brPlan) mul(x brVec) (brVec, int) {
	steps := 0
	var product big.Int
	add := func(dst, a, b *big.Int) {
		dst.Add(dst, product.Mul(a, b))
		steps++
	}
	buf := brZero(len(p.b[0]))
	for j, col := range p.b {
		for k, b := range col {
			add(buf[k], b, x[j])
		}
	}
	v := brZero(len(p.coord))
	for i, u := range p.coord {
		for k, a := range u {
			add(v[i], a, buf[k])
		}
	}
	for _, e := range p.shared {
		add(v[e.i], e.x, x[e.j])
	}
	y := brZero(len(p.group))
	for i, a := range p.group {
		y[i].Set(v[a])
	}
	for _, e := range p.cell {
		add(y[e.i], e.x, x[e.j])
	}
	return y, steps
}

// Exact minimum support for a full-rank short coordinate table.
// Group sizes weight the physical rows, including repeated coordinates.
func (p brPlan) distance() (int, int) {
	r := len(p.b[0])
	count := make([]int, len(p.coord))
	for _, a := range p.group {
		count[a]++
	}
	distance := len(p.group) + 1
	tried := brNormals(p.coord, r, func(v brVec) bool {
		outside := 0
		for a, u := range p.coord {
			if brDot(u, v).Sign() != 0 {
				outside += count[a]
			}
		}
		distance = min(distance, outside)
		return false
	})
	if distance <= 0 || distance > len(p.group) {
		panic("rank-deficient coordinates")
	}
	return distance, tried
}
