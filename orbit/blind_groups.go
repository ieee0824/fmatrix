package orbit

import (
	"math/bits"
	"sort"
)

// Count deviations within one class, including an extra zero vote.
// In a tie prefer zero, then the first value to reach the winning count.
// Optionally also find a value with the second largest real count.
func blindMode(d []int64, rows []int, base int64, f map[int64]int, split bool) (mode int64, cost int, cut int64, second int) {
	clear(f)
	winner, best, top := int64(0), 1, 0
	for _, i := range rows {
		v := d[i] - base
		f[v]++
		k := f[v]
		if k > top {
			top, winner = k, v
		}
		if v == 0 {
			k++
		}
		if k > best || k == best && v == 0 {
			mode, best = v, k
		}
	}
	if split {
		for _, i := range rows {
			v := d[i] - base
			if v != winner && f[v] > second {
				cut, second = v, f[v]
			}
		}
	}
	return mode, len(rows) + 1 - best, cut, second
}

func (p *BlindPlan) divide(d []int64, c blindClass, budget int) ([]blindClass, int) {
	rows := c.rows
	f := make(map[int64]int, len(rows))
	peak, at, cost := 0, 0, 0
	var pick int64
	for j, ab := range p.coeff {
		t := (j + 1) * p.m
		base := ab.a + ab.b*c.u
		_, price, v, n := blindMode(d[t:][:p.m], rows, base, f, budget > 0)
		cost += price
		if n > peak {
			peak, at, pick = n, t, base+v
		}
	}
	if peak > 0 {
		left := make([]int, 0, peak)
		right := make([]int, 0, len(rows)-peak)
		for _, i := range rows {
			if d[at+i] == pick {
				left = append(left, i)
			} else {
				right = append(right, i)
			}
		}
		a, x := p.divide(d, blindClass{c.u, left}, budget-1)
		b, y := p.divide(d, blindClass{c.u, right}, budget-1)
		if x+y < cost {
			return append(a, b...), x + y
		}
	}
	return []blindClass{c}, cost
}

// Resolve coordinates shared by more than one latent profile. For
// each attempted depth the best pruning of this particular tree is
// exact. The depth budget and the stopping rule are heuristics.
func (p *BlindPlan) refine(d []int64, classes []blindClass) []blindClass {
	limit := bits.Len(uint(p.m - 1))
	for depth := 0; ; depth = min(limit, max(1, 2*depth)) {
		var out []blindClass
		total := 0
		for _, group := range classes {
			rows, cost := p.divide(d, group, depth)
			out = append(out, rows...)
			total += cost
		}
		if depth == limit || uint64(total) <= uint64(8+depth*depth*depth)*uint64(p.n-1) {
			p.stat.Depth = depth
			return out
		}
	}
}

func (p *BlindPlan) detectPolynomial() {
	if p.n < 3 {
		return
	}
	a, b := p.coeff[0].a, p.coeff[0].b
	for j, v := range p.coeff {
		if v.a != a || v.b != int64(2*j+1)*b {
			return
		}
	}
	for c, g := range p.groups {
		if g.u != int64(c) {
			return
		}
	}
	p.stat.Polynomial = true
	p.a, p.b = a, b
}

func blindMost(a []int64) int64 {
	f := make(map[int64]int, len(a))
	var winner int64
	best := 0
	for _, v := range a {
		f[v]++
		if f[v] > best || f[v] == best && v == 0 {
			winner, best = v, f[v]
		}
	}
	return winner
}

type blindTerm struct {
	t int
	v int64
}

// Detect a possible arithmetic progression down the first column.
// The mode guesses only affect compression. All discrepancies, even
// after a wrapped difference, are saved as ordinary residual terms.
func (p *BlindPlan) progression(cells [][]blindTerm) {
	size := int(p.groups[0].end)
	for c, g := range p.groups {
		if int(g.end) != (c+1)*size {
			return
		}
	}
	trial := append([]int64(nil), p.first...)
	sort.Slice(trial, func(i, j int) bool { return trial[i] < trial[j] })
	for i := 0; i < p.m-1; i++ {
		trial[i] = trial[i+1] - trial[i]
	}
	step := blindMost(trial[:p.m-1])
	if step <= 0 {
		return
	}
	for c := range p.groups {
		y := trial[c*size:][:size]
		for j, id := range p.rows[c*size:][:size] {
			y[j] = p.first[id]
		}
		sort.Slice(y, func(i, j int) bool { return y[i] < y[j] })
	}
	for j := range trial {
		trial[j] -= int64(j) * step
	}
	initial := blindMost(trial)
	order := make([]int32, p.m)
	for i := range order {
		order[i] = -1
	}
	edits := 0
	left := make([]int32, 0, size)
	for c := range p.groups {
		left = left[:0]
		start := c * size
		for _, id := range p.rows[start:][:size] {
			v := p.first[id] - initial
			k := v / step
			if v%step == 0 && k >= int64(start) && k < int64(start+size) && order[k] < 0 {
				order[k] = id
			} else {
				left = append(left, id)
			}
		}
		edits += len(left)
		for j := start; j < start+size; j++ {
			if order[j] < 0 {
				order[j] = left[len(left)-1]
				left = left[:len(left)-1]
			}
		}
	}
	if 2*edits > p.m+len(p.groups)-5 {
		return
	}
	p.stat.Progression = true
	p.initial, p.step = initial, step
	p.rows = order
	for j, id := range order {
		v := p.first[id] - initial - int64(j)*step
		if v != 0 {
			cells[id] = append(cells[id], blindTerm{0, v})
			p.stat.InitialEdits++
		}
	}
	p.first = nil
}

// Collapse opposite coefficients on adjacent suffixes into one
// reference to the unaccumulated RHS. Then factor equal magnitudes
// per destination. A signed index carries the sign even for MinInt64.
func (p *BlindPlan) emitBlind(dst int, terms []blindTerm) {
	if len(terms) == 0 {
		return
	}
	f := make(map[uint64][]int32)
	var keys []uint64
	for j := 0; j < len(terms); j++ {
		t, v := terms[j].t, terms[j].v
		if j+1 < len(terms) && terms[j+1].t == t+1 && terms[j+1].v == -v {
			t += p.n
			j++
			p.stat.Pairs++
		}
		key := blindAbs(v)
		if len(f[key]) == 0 {
			keys = append(keys, key)
		}
		id := int32(t + 1)
		if v < 0 {
			id = -id
		}
		f[key] = append(f[key], id)
	}
	for _, key := range keys {
		p.refs = append(p.refs, f[key]...)
		p.blocks = append(p.blocks, blindBlock{int64(key), int32(dst), int32(len(p.refs))})
		if key != 1 {
			p.stat.NonUnit++
		}
	}
}

func (p *BlindPlan) schedule(d []int64, classes []blindClass) {
	cells := make([][]blindTerm, p.m)
	if p.stat.Polynomial {
		p.progression(cells)
	}
	var shifted []blindTerm
	for c, group := range classes {
		shifted = shifted[:0]
		f := make(map[int64]int, len(group.rows))
		for j, ab := range p.coeff {
			t := j + 1
			col := d[t*p.m:][:p.m]
			base := ab.a + ab.b*group.u
			v, _, _, _ := blindMode(col, group.rows, base, f, false)
			if v != 0 {
				shifted = append(shifted, blindTerm{t, v})
				p.stat.GroupTerms++
			}
			for _, id := range group.rows {
				if h := col[id] - base - v; h != 0 {
					cells[id] = append(cells[id], blindTerm{t, h})
					p.stat.CellTerms++
				}
			}
		}
		p.emitBlind(c, shifted)
	}
	p.groupEnd = len(p.blocks)
	for i, terms := range cells {
		p.emitBlind(i, terms)
	}
	if p.stat.Polynomial {
		p.coeff = nil
	}
}
