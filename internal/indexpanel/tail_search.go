//go:build !armprobe || tailprobe

package indexpanel

// Every legal path has exactly one edge crossing s = ceil(sqrt(m)).
// Its immediate endpoints are the only contenders for the best split.
// The graph on either side fits in O(s log s) edges regardless of how
// unbalanced the winning split is. The middle radix can be much larger.
type tailBridge struct {
	u, r, v, q int
}

func bridgeAt(m, u, r int) tailBridge {
	v := u * r
	q := v
	if v >= m || u > 1 && m <= u*(v+1) {
		q = u
	}
	return tailBridge{u, r, v, q}
}

type tailChoice struct {
	axisChoice
	n      int
	widths [16]int
}

func (z tailChoice) scratch(m int) int {
	return 8 * (z.q + (m+z.q-1)/z.q)
}

// The width cap seven is for the header lower bound alone. Larger
// widths can be indispensable for the optimum with predictor charges.
func tailHeaders(s int) []int {
	d := make([]int, s+1)
	for a := 2; a <= s; a++ {
		d[a] = a + 2
		for r := 2; r <= min(a, 7); r++ {
			d[a] = min(d[a], r+2+d[(a+r-1)/r])
		}
	}
	return d
}

// Two relaxations at internal width b. In axis, either projection may
// use an arbitrary function with only its first literal charged. In
// first, the low predictor must be exactly the first digit [1,b].
type tailFloor struct{ axis, first int }

type tailSearch struct {
	borrow bool
	*raggedBuilder
	root                  int
	headers, exact, start []int
	gates                 []tailFloor
	graph                 tailGraph
	best                  tailChoice
	opened                int
}

func newTail(u *raggedBuilder, limit int) *tailSearch {
	s := 2
	for s*s < u.m {
		s++
	}
	t := &tailSearch{raggedBuilder: u, root: s, headers: tailHeaders(s),
		exact: make([]int, s), start: make([]int, s), gates: make([]tailFloor, u.m),
		best: tailChoice{axisChoice: axisChoice{score: limit}}}
	for b := 2; b < s; b++ {
		t.exact[b] = radixHeaders(b)
	}
	return t
}

func tailLower(w, e, c int) int {
	if w > e {
		return c*e + 1
	}
	return c * e
}

// Count errors in the unrestricted upper projection by aligned ranks.
// The periodic projection uses a disagreement lower bound, exact for
// two stripes. A partial sum is safe when the incumbent only shrinks.
func (t *tailSearch) gate(b int) tailFloor {
	if b <= 1 || b >= t.m {
		return tailFloor{}
	}
	if g := t.gates[b]; g.first > 0 {
		return g
	}
	s := shapeForWidth(t.m, b)
	var g tailFloor
	for _, j := range t.reps[:t.distinct] {
		w := t.ones[j]
		if w == 0 {
			continue
		}
		if w == t.m {
			g.first += t.copies[j]
			g.axis += t.copies[j]
			continue
		}
		var high raggedTally
		before := 0
		for i := 1; i < s.a; i++ {
			n := t.rank(j, i*b)
			high.add(n-before, b)
			before = n
		}
		high.add(min(w, t.m-w)-before, s.p)
		diff := t.lag(j, b)
		lo := (diff + 1) / 2
		if s.a == 2 {
			lo = diff
		}
		outer := tailLower(w, high.errors, t.price)
		inner := s.innerBound(w, lo, t.price)
		g.first += min(outer, inner) * t.copies[j]
		g.axis += tailLower(w, min(lo, high.errors), t.price) * t.copies[j]
		if g.axis >= t.best.score {
			break
		}
	}
	t.gates[b] = g
	return g
}

// If the path goes through u before crossing, its first digit must
// divide u. Its remaining complete low digits cost at least F(u/d).
func (t *tailSearch) firstAt(u int) int {
	if v := t.start[u]; v != 0 {
		return v
	}
	v := radixInfinity.units
	for d := 2; d <= u; d++ {
		if u%d == 0 {
			v = min(v, d+2+t.exact[u/d]+t.gate(d).first)
		}
	}
	t.start[u] = v
	return v
}

func (t *tailSearch) viable(q, cost int) bool {
	return (axisChoice{score: cost, q: q}).better(t.best.axisChoice)
}

func (t *tailSearch) try(e tailBridge, work int) {
	u, v, q := e.u, e.v, e.q
	h := (t.m + v - 1) / v
	rest := 4 + work + 2 + e.r + t.headers[h]
	fixed := rest + t.exact[u]
	if !t.viable(q, fixed) {
		return
	}
	if u == 1 {
		if !t.viable(q, fixed+t.gate(v).first) {
			return
		}
	} else if !t.viable(q, rest+t.firstAt(u)) {
		return
	}
	if !t.viable(q, fixed+max(t.gate(u).axis, t.gate(v).axis)) {
		return
	}
	t.opened++
	g := &t.graph
	g.prepare(t.m, t.k, t.price, e)
	if !g.prices(t.raggedBuilder, fixed, t.best.axisChoice) {
		return
	}
	t.best = g.solveBridge(t.best, work)
}

// An inexpensive binary path tightens the initial ceiling before any
// large unbalanced graph is built. One sweep of aligned block counts
// per scale costs less than 2m+16 rank queries per distinct column.
func (t *tailSearch) binarySeed() tailChoice {
	z := tailChoice{axisChoice: axisChoice{score: 4}}
	bestArea := radixInfinity.units
	for v := 2; ; v *= 2 {
		z.widths[z.n] = 2
		z.n++
		z.score += 4
		if v >= t.m {
			break
		}
		area := v + (t.m+v-1)/v
		if area < bestArea {
			bestArea = area
			z.q = v
		}
	}
	if !t.borrow {
		z.score += 8 * bestArea
	}
	for _, j := range t.reps[:t.distinct] {
		if !z.better(t.best.axisChoice) {
			return t.best
		}
		w := t.ones[j]
		best := radixBill{priceOfConstant(w, t.m, t.price), min(w, t.m-w)}
		for step := 1; step < t.m; step *= 2 {
			left := 0
			for i := 0; i < t.m; i += 2 * step {
				left += t.rank(j, min(t.m, i+step)) - t.rank(j, i)
			}
			right := min(w, t.m-w) - left
			a := t.m/(step*2)*step + min(step, t.m%(step*2))
			var v raggedTally
			v.add(left, a)
			v.add(right, t.m-a)
			f := v.fit(t.price, 2*w > t.m, false)
			best = cheaperBill(best, radixBill{f.score, f.errors})
			if best.errors == 0 {
				break
			}
		}
		z.score += best.units * t.copies[j]
		z.errors += best.errors * t.copies[j]
	}
	if z.better(t.best.axisChoice) {
		return z
	}
	return t.best
}

func (t *tailSearch) solveTail() tailChoice {
	t.best = t.binarySeed()
	m, s := t.m, t.root
	// Try the split nearest the square root first on either side.
	// For q<s, q=u and the successor v is a multiple of u with
	// v>=s and m<=u*(v+1). For q>=s, q=v and the preceding node is
	// a proper divisor <s. 1 is not a split. The last edge is unique.
	for _, step := range []int{-1, 1} {
		first := s - 1
		if step > 0 {
			first = s
		}
		for q := first; q >= 2 && q < m; q += step {
			a := (m + q - 1) / q
			work := 8 * (q + a)
			if t.borrow {
				work = 0
				// For q>=s the predecessor p of the central edge either equals 1
				// or p*(q+1)<m. Its largest possible value never grows with q.
				// The central width is q/p, so it alone can end the sweep.
				if q >= s {
					p := max(1, min(s-1, (m-1)/(q+1)))
					if 4+2+(q+p-1)/p > t.best.score {
						break
					}
				}
			}
			if 4+work+8 > t.best.score {
				break
			}
			if !t.viable(q, 4+work+8+t.gate(q).axis) {
				continue
			}
			if q < s {
				lo := max(s, a-1)
				for r := max(2, (lo+q-1)/q); r <= a; r++ {
					if !t.viable(q, 4+work+t.exact[q]+r+2) {
						break
					}
					t.try(bridgeAt(m, q, r), work)
				}
			} else {
				for u := min(s-1, q/2); u >= 1; u-- {
					if q%u != 0 || u > 1 && m <= u*(q+1) {
						continue
					}
					t.try(bridgeAt(m, u, q/u), work)
				}
			}
		}
	}
	return t.best
}
