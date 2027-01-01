package main

import (
	"math/bits"
	"sort"

	"fmatrix/internal/benchpair"
)

// A line is stored once for both exact recovery and overlap bounds.
// These masks require no Gram matrix or pair-dependent preparation.
type overlapMasks struct {
	words   int
	a       []geoMask
	b       [benchpair.Changes][]geoMask
	weight  []int
	columns [benchpair.Changes][]int
}

func (r *rowData) supports() *overlapMasks {
	words := (r.k + 63) / 64
	p := &overlapMasks{words: words, a: make([]geoMask, r.m*words), weight: make([]int, r.m)}
	for i := range r.m {
		a := p.a[i*words:][:words]
		geoMaskLine(a, r.a[i*r.k:], r.k, 1)
		for _, m := range a {
			p.weight[i] += bits.OnesCount64(m.nonzero)
		}
	}
	for j, z := range r.b {
		p.b[j] = make([]geoMask, r.n*words)
		p.columns[j] = make([]int, r.n)
		for col := range r.n {
			b := p.b[j][col*words:][:words]
			geoMaskLine(b, z[col:], r.k, r.n)
			for _, v := range b {
				p.columns[j][col] += bits.OnesCount64(v.nonzero)
			}
		}
	}
	return p
}

func (m *overlapMasks) common(j, row, col int) int {
	w := m.words
	a, b := m.a[row*w:][:w], m.b[j][col*w:][:w]
	n := 0
	for i, x := range a {
		n += bits.OnesCount64(x.nonzero & b[i].nonzero)
	}
	return n
}

func (m *overlapMasks) direct(j, row, col int) int {
	w := m.words
	a, b := m.a[row*w:][:w], m.b[j][col*w:][:w]
	return geoDot(a, b)
}

// The maximum s for which each |x_i| <= s guarantees direct reading.
// Use the actual cap min(s,W_i), leave a margin for reciprocal error,
// and bound the two first rounded products before any subtraction.
type marginTriple struct {
	row    [3]int
	radix  oddRadix
	limits peakLimit
	s      int
}

func safeMargin(weight [3]int) (radix oddRadix, lim peakLimit, s int) {
	lo, hi := 0, max(weight[0], weight[1], weight[2])
	s = -1
	for lo <= hi {
		t := (lo + hi) / 2
		x, y, z := min(t, weight[0]), min(t, weight[1]), min(t, weight[2])
		b := max(129, weight[0]+x+1, 2*x+5) | 1
		c := max(129, weight[1]+y+1, 2*y+3) | 1
		if b > 511 || c > 511 {
			hi = t - 1
			continue
		}
		raw := min((1<<24)-512, (1<<25)-(weight[0]+b*(weight[1]+c*weight[2])))
		if x+b*(y+c*z) > raw {
			hi = t - 1
			continue
		}
		radix = oddRadix{b, c}
		lim = peakLimit{raw, b - weight[0] - 1, c - weight[1] - 1}
		s = t
		lo = t + 1
	}
	return
}

type marginPlan struct {
	groups        []marginTriple
	left, product []float32
	masks         *overlapMasks
}

type marginStats struct {
	rescans, wide, overlap, words, possible, parity, changed, direct int
	fallback                                                         bool
}

// First pair the lightest row with the heaviest. Match pair sums
// in increasing order to the middle third in decreasing order.
// Each output is written straight to its initial row.
func marginOrder(weight []int, balanced bool) [][3]int {
	m := len(weight)
	h := m / 3
	order := make([][3]int, h)
	if !balanced {
		for i := range h {
			order[i] = [3]int{i, i + h, i + 2*h}
		}
		return order
	}
	ids := make([]int, m)
	for i := range ids {
		ids[i] = i
	}
	sort.Slice(ids, func(i, j int) bool {
		x, y := ids[i], ids[j]
		return weight[x] < weight[y] || weight[x] == weight[y] && x < y
	})
	for i := range h {
		order[i] = [3]int{ids[i], ids[m-1-i], 0}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		x, y := weight[a[0]]+weight[a[1]], weight[b[0]]+weight[b[1]]
		return x < y || x == y && a[0] < b[0]
	})
	for i := range order {
		order[i][1], order[i][2] = ids[2*h-1-i], order[i][1]
	}
	return order
}

func (r *rowData) margin(mask *overlapMasks, balanced bool) *marginPlan {
	p := r.marginGroups(mask, balanced)
	if len(p.groups) > 0 {
		p.product = make([]float32, len(p.groups)*r.n)
	}
	return p
}

func (r *rowData) marginGroups(mask *overlapMasks, balanced bool) *marginPlan {
	if r.m < 1 || r.n < 1 || r.k < 1 || r.k > 2047 {
		panic("margin shape")
	}
	if r.m%3 != 0 {
		return &marginPlan{}
	}
	h, k := r.m/3, r.k
	p := &marginPlan{groups: make([]marginTriple, h), masks: mask, left: make([]float32, h*k)}
	for i, rows := range marginOrder(mask.weight, balanced) {
		weights := [3]int{mask.weight[rows[0]], mask.weight[rows[1]], mask.weight[rows[2]]}
		radix, lim, s := safeMargin(weights)
		if s < 0 {
			return &marginPlan{}
		}
		p.groups[i] = marginTriple{rows, radix, lim, s}
		for l := range k {
			x, y, h := int(r.a[rows[0]*k+l]), int(r.a[rows[1]*k+l]), int(r.a[rows[2]*k+l])
			p.left[i*k+l] = float32(x + radix.low*(y+radix.middle*h))
		}
	}
	return p
}

func (m *overlapMasks) read(z, b, j, row, col int, st *marginStats) int {
	x := centeredOdd(z, b)
	if oddAbs(x)+min(m.weight[row], m.columns[j][col]) < b {
		return x
	}
	st.parity++
	w := m.words
	a, r := m.a[row*w:][:w], m.b[j][col*w:][:w]
	var v uint64
	for i, t := range a {
		v ^= t.nonzero & r[i].nonzero
	}
	if bits.OnesCount64(v)&1 != x&1 {
		st.changed++
		x -= oddSign(x) * b
	}
	return x
}

// Only a failed packed bound needs an intersection of the HIGH
// supports. If it still fails, compute all three true digits directly.
func (p *marginPlan) rescan(t marginTriple, lo, mid, hi, src []float32, j, start int, st *marginStats) {
	st.rescans++
	m, x, y, z := p.masks, t.row[0], t.row[1], t.row[2]
	b, c := t.radix.low, t.radix.middle
	for pos, v := range src {
		val := int(v)
		col := start + pos
		if oddAbs(val) > t.limits.raw {
			st.wide++
			limit := (1 << 24) - 512
			if oddAbs(val) <= limit {
				cap := m.columns[j][col]
				a0, a1, a2 := min(m.weight[x], cap), min(m.weight[y], cap), min(m.weight[z], cap)
				limit = min(limit, (1<<25)-(a0+b*(a1+c*a2)))
				if oddAbs(val) > limit {
					st.overlap++
					w := m.words
					left, right := m.a[z*w:][:w], m.b[j][col*w:][:w]
					if cap < m.weight[z] {
						left, right = right, left
					}
					for i, l := range left {
						st.words++
						a2 -= bits.OnesCount64(l.nonzero &^ right[i].nonzero)
						limit = (1 << 25) - (a0 + b*(a1+c*a2))
						if oddAbs(val) <= limit {
							break
						}
					}
				}
			}
			if oddAbs(val) > limit {
				st.direct += 3
				lo[pos], mid[pos], hi[pos] = float32(m.direct(j, x, col)), float32(m.direct(j, y, col)), float32(m.direct(j, z, col))
				continue
			}
		}
		if oddAbs(int(lo[pos])) <= t.limits.low && oddAbs(int(mid[pos])) <= t.limits.mid {
			continue
		}
		st.possible++
		a := m.read(val, b, j, x, col, st)
		rem := (val - a) / b
		d := m.read(rem, c, j, y, col, st)
		lo[pos], mid[pos], hi[pos] = float32(a), float32(d), float32((rem-d)/c)
	}
}
