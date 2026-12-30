package factorgrid

// Each occurrence of a pair has at most one exterior atom. The three IDs
// refer to representative entries, plus one. z=0 means a direct output.
type tieOccurrence struct{ x, y, z uint32 }

// Only f=0,1,2 and f>=3 behave differently. Keep at most the first
// three distinct extensions entering from each side, including ties of
// position with different coefficients. No count above three is needed.
type tieWing struct {
	at    [3]int32
	twice [3]bool
	n     uint8
}

func (w *tieWing) left(c int, twice bool) {
	if w.n < 3 {
		w.at[w.n], w.twice[w.n] = int32(c), twice
		w.n++
	}
}

// Positions arrive in increasing order. Retain the largest three in
// decreasing order so the smallest remaining one expires next.
func (w *tieWing) right(c int, twice bool) {
	w.at[2], w.at[1], w.at[0] = w.at[1], w.at[0], int32(c)
	w.twice[2], w.twice[1], w.twice[0] = w.twice[1], w.twice[0], twice
	if w.n < 3 {
		w.n++
	}
}

func (w *tieWing) duplicates() int {
	n := 0
	for _, twice := range w.twice[:w.n] {
		if twice {
			n++
		}
	}
	return n
}

type tiePair struct {
	a, b, direct, next int32
	lo, hi             tieWing
}

type tieIndex struct {
	pairs []tiePair
	head  []int32 // one-based links, keyed by inclusive right endpoint
	base  tieScore
}

// Group by exact (position, coefficient) using the same stable radix
// sort as the leaf compiler. No negation or magnitude conversion is used.
func (s *mergeSearch) tieOccurrences(count int) []tieOccurrence {
	ids := make([]uint32, len(s.entries))
	prev := make([]uint32, s.d)
	for _, j := range linearOrder(len(ids), func(i int) uint64 {
		return uint64(s.entries[i].value)
	}) {
		e := s.entries[j]
		x := prev[e.leaf]
		if x == 0 || s.entries[x-1].value != e.value {
			x = uint32(j + 1)
			prev[e.leaf] = x
		}
		ids[j] = x
	}
	out := make([]tieOccurrence, 0, count)
	order := s.order
	for len(order) != 0 {
		i := 1
		for i < len(order) && s.entries[order[0]].out == s.entries[order[i]].out {
			i++
		}
		switch i {
		case 2:
			out = append(out, tieOccurrence{ids[order[0]], ids[order[1]], 0})
		case 3:
			x, y, z := ids[order[0]], ids[order[1]], ids[order[2]]
			out = append(out, tieOccurrence{x, y, z}, tieOccurrence{y, z, x})
		}
		order = order[i:]
	}
	return out
}

func (s *mergeSearch) tiePairs(count int) tieIndex {
	rows := s.tieOccurrences(count)
	pos := func(x uint32) int { return s.rank[s.entries[x-1].leaf] }
	byThird := linearOrder(len(rows), func(i int) uint64 {
		z := rows[i].z
		if z == 0 {
			return 0
		}
		return uint64(pos(z)+1)<<32 | uint64(z)
	})
	order := linearOrder(len(rows), func(i int) uint64 {
		v := rows[byThird[i]]
		return uint64(v.x)<<32 | uint64(v.y)
	})
	groups := 0
	var last tieOccurrence
	for j, i := range order {
		order[j] = byThird[i]
		v := rows[order[j]]
		if v.x != last.x || v.y != last.y {
			groups++
		}
		last = v
	}
	p := tieIndex{pairs: make([]tiePair, 0, groups), head: make([]int32, s.k)}
	for len(order) != 0 {
		first := rows[order[0]]
		a, b := pos(first.x), pos(first.y)
		g := tiePair{a: int32(a), b: int32(b), next: p.head[b]}
		for len(order) != 0 {
			v := rows[order[0]]
			if v.x != first.x || v.y != first.y {
				break
			}
			n := 1
			for n < len(order) && rows[order[n]] == v {
				n++
			}
			order = order[n:]
			if v.z == 0 {
				g.direct = int32(min(n, 3))
				continue
			}
			c := pos(v.z)
			if c < a {
				g.lo.left(c, n == 2)
				continue
			}
			g.hi.right(c, n == 2)
			// Count a triple once, at its first pair only.
			p.base.adds++
			if n >= 2 {
				p.base.named++
			}
			if n == 2 {
				p.base.extra++
			}
		}
		p.pairs = append(p.pairs, g)
		p.head[b] = int32(len(p.pairs))
	}
	return p
}

// f counts direct output copies and distinct consuming triples. n counts
// the consuming triples with exactly two physical outputs. Every one of
// these triples was credited in base.extra. If f=1 its pair is folded,
// so its list has length three and the credit must be revoked. If f=2,
// the pair itself can be used instead of the leaves of its conflict star.
func tieCharge(f, n int) tieScore {
	switch f {
	case 0:
		return tieScore{}
	case 1:
		return tieScore{adds: 1, extra: -n}
	case 2:
		if n == 0 {
			return tieScore{adds: 1, named: 1, extra: 1}
		}
	}
	return tieScore{adds: 1, named: 1}
}

func tieRectangle(delta []tieScore, d, lo, hi, a, b int, v tieScore) {
	if v == (tieScore{}) {
		return
	}
	line := func(row int, w tieScore) {
		i := row*d + a + 1
		delta[i] = delta[i].plus(w)
		if b+1 < d {
			j := row*d + b + 1
			delta[j] = delta[j].minus(w)
		}
	}
	line(hi, v)
	if lo != 0 {
		line(lo-1, (tieScore{}).minus(v))
	}
}

// A pair (a,b) is used by a triple iff its third position c lies outside
// the interval of the lowest common ancestor of a and b. For an inclusive
// interval [l,h] that means c<l or h<c. Each pair is scheduled at b and
// at no more than three distinct later endpoints. Mutate its one link
// in place instead of materializing a separate event for each rectangle.
func (p tieIndex) advance(h int, delta []tieScore) {
	for id := p.head[h]; id != 0; {
		g := &p.pairs[id-1]
		next := g.next
		a, b := int(g.a), int(g.b)
		old, oldTwo := int(g.hi.n), g.hi.duplicates()
		for g.hi.n > 0 && int(g.hi.at[g.hi.n-1]) == h {
			g.hi.n--
		}
		now, nowTwo := int(g.hi.n), g.hi.duplicates()
		lo, f, n := 0, int(g.direct), 0
		for j := 0; ; {
			hi := a
			if j < int(g.lo.n) {
				hi = int(g.lo.at[j])
			}
			v := tieCharge(f+now, n+nowTwo)
			if h != b {
				v = v.minus(tieCharge(f+old, n+oldTwo))
			}
			tieRectangle(delta, len(p.head), lo, hi, a, b, v)
			if hi == a {
				break
			}
			for j < int(g.lo.n) && int(g.lo.at[j]) == hi {
				f++
				if g.lo.twice[j] {
					n++
				}
				j++
			}
			lo = hi + 1
		}
		if now > 0 {
			at := g.hi.at[now-1]
			g.next, p.head[at] = p.head[at], id
		}
		id = next
	}
}
