//go:build !armprobe || rivalprobe

package indexpanel

import "math/bits"

// carryIndex reuses Fence's chains of equal (up to sign) differences.
// bound[h-1] is a lower bound for a suffix starting with a reference
// of period h. It is only used when such a reference is possible.
type carryIndex struct {
	fenceIndex
	bound [2]shiftPrice
}

// Extend the chosen suffix at t+1 by one row. The old source was
// allowed to touch t, so check both ends against the new boundary.
func (g *carryIndex) inherit(t int, s *priceState) bool {
	v := s.choice[t+1]
	if v.length <= 1 {
		return true
	}
	d := shiftDir(v.flags)
	p := int(v.from) - d
	last := p + d*int(v.length)
	if p < 0 || p >= t || last < 0 || last >= t {
		return true
	}
	if !g.tick() {
		return false
	}
	g.info.Extensions++
	h := shiftStep(v.flags)
	a := shiftChange(g.x[p], g.x[p+d*h])
	if v.flags&shiftSubtract != 0 {
		a = fenceOpp(a)
	}
	if a != shiftChange(g.x[t], g.x[t+h]) {
		return true
	}
	// The anchor cost can change. At step two the two raw flags
	// also trade places. Reprice from scratch at the original end.
	v.from = uint16(p)
	v.length++
	v.flags &^= shiftRaw | shiftRaw<<1
	v, price := shiftPriceOf(g.x, t, v, true)
	z := price.plus(s.upper.dp[t+int(v.length)])
	if z.less(s.upper.dp[t]) {
		s.upper.dp[t], s.choice[t] = z, v
		g.info.Hits++
	}
	return true
}

func carryMin(a, b shiftPrice) shiftPrice {
	if b.less(a) {
		return b
	}
	return a
}

func carryMax(a, b shiftPrice) shiftPrice {
	if a.less(b) {
		return b
	}
	return a
}

// Drop the first row of a reference of length >= h+2. A direct
// difference keeps its price. An anchor changes from W[t] to W[t+h].
// The first anchor alone also costs at least W[t] entries, so correct
// the all-length lower bound by the excess over the whole list floor.
func (g *carryIndex) longBound(t, h, w, floor int, all shiftPrice) shiftPrice {
	j := g.bound[h-1]
	j.adds++
	direct := carryMax(all, j)
	extra := max(0, w-floor)
	anchor := all.plus(shiftPrice{extra, extra})
	if !anchor.less(direct) {
		return direct
	}
	delta := w - shiftWeight(g.x[t+h])
	anchor = carryMax(anchor, j.plus(shiftPrice{delta, delta}))
	return carryMin(direct, anchor)
}

// The skips only involve the h (or h+1 at the second difference)
// positions which still overlap the child. No older parent is lost.
func carryPrevious(link []uint16, start, t, h int) int {
	q := int(link[start]) - 1
	for q >= 0 && q+h >= t {
		q = int(link[q]) - 1
	}
	return q
}

// Compare the chain lengths up to three, without another rank array.
// Only affects which chain to enumerate, never which parents are legal.
func carryRarer(link []uint16, first, second int) bool {
	a, b := link[first], link[second]
	if a == 0 || b == 0 {
		return b < a
	}
	return link[b-1] == 0 && link[a-1] != 0
}

// If the first difference is common and the second is rare, q is
// indexed by the latter. Check the missing first difference before
// calling the ordinary extender. Its first comparison may then repeat
// the indexed difference, and is counted like any other extension.
func (g *carryIndex) source(t, p, h, reach, offset int, flags byte, s *priceState) bool {
	if offset != 0 {
		if !g.tick() {
			return false
		}
		g.info.Extensions++
		a := shiftChange(g.x[p], g.x[p+shiftDir(flags)*h])
		if flags&shiftSubtract != 0 {
			a = fenceOpp(a)
		}
		if a != shiftChange(g.x[t], g.x[t+h]) {
			return true
		}
	}
	return g.extend(t, p, h, reach, flags, s)
}

func (g *carryIndex) search(t, h, reach, w int, s *priceState) (int, bool) {
	link := g.link[h-1]
	q := carryPrevious(link, t, t, h)
	if q < 0 {
		return 0, true
	}
	reach = min(t, max(h, reach)+1)
	next := -1
	if reach > h+1 {
		next = carryPrevious(link, t+1, t, h)
		if next < 0 {
			reach = h + 1
		}
	}
	// Keep reach structural even on a price cut. The previous start
	// may need a longer reference than is profitable here.
	floor := g.floor(t, h)
	_, all := s.upper.best(t, reach, floor)
	dp := s.upper.dp
	if !all.less(dp[t]) {
		g.bound[h-1] = all
		return reach, true
	}
	short := floor.plus(dp[t+h+1])
	short.adds += h + 1
	long := dp[t] // No long reference can improve when reach == h+1.
	if reach > h+1 {
		long = g.longBound(t, h, w, floor.adds, all)
	}
	lower := carryMin(short, long)
	g.bound[h-1] = lower
	if !lower.less(dp[t]) {
		return reach, true
	}
	offset := 0
	// With offset one the shortest case is already dominated, so
	// lower == long. If a later offer beats long we return before
	// attempting to use the second edge as a shortest source.
	if next >= 0 && !short.less(dp[t]) && carryRarer(link, q, next) {
		q, offset = next, 1
	}
	a := shiftChange(g.x[t+offset], g.x[t+offset+h])
	if h == 1 && offset == 0 && !long.less(dp[t]) && t >= 4 && a == (shiftDiff{}) {
		// Retain Fence's witness for consecutive pairs of equal rows.
		b := t >> 2
		p := t - 4*(b&-b)
		if !g.tick() {
			return 0, false
		}
		if g.x[p] == g.x[p+1] {
			s.offer(t, shiftMatch{uint16(p), 2, 0})
			if !lower.less(dp[t]) {
				g.info.Hits++
				return reach, true
			}
		}
	}
	// Subtraction always pays for every first row in full.
	anchors := w
	if h == 2 {
		anchors += shiftWeight(g.x[t+1])
	}
	extra := anchors - floor.adds
	negative := all.plus(shiftPrice{extra, extra})
	for ; q >= 0; q = int(link[q]) - 1 {
		if !g.tick() {
			return 0, false
		}
		g.info.Parents++
		z := shiftChange(g.x[q], g.x[q+h])
		if !long.less(dp[t]) {
			// At minimum length the positive orientation always
			// dominates subtraction, even for a zero difference.
			f := byte(h-1) * shiftTwo
			p := q
			if z != a {
				f |= shiftReverse
				p += h
			}
			s.offer(t, shiftMatch{uint16(p), uint16(h + 1), f})
		} else {
			for dir := 0; dir < 2; dir++ {
				// At offset one the physical edge is p+1 for
				// forward reads and p-h-1 for reversed reads.
				p := q - offset + dir*(h+2*offset)
				f := byte(h-1)*shiftTwo | byte(dir)*shiftReverse
				if p >= 0 && p < t {
					if z == a {
						if !g.source(t, p, h, reach, offset, f, s) {
							return 0, false
						}
						if !lower.less(dp[t]) {
							return reach, true
						}
					}
					if z == fenceOpp(a) && negative.less(dp[t]) {
						if !g.source(t, p, h, reach, offset, f|shiftSubtract, s) {
							return 0, false
						}
						if !lower.less(dp[t]) {
							return reach, true
						}
					}
				}
				z = fenceOpp(z)
			}
		}
		if !lower.less(dp[t]) {
			break
		}
	}
	return reach, true
}

// carryPlan uses the same fee and test budget as fencePlan. Tests is
// the number of index probes, disjoint chain entries (Parents), paired
// ancestor probes, and additional signed comparisons (Extensions,
// including the attempt to extend a winner left). As in Fence, fixed
// overlap skips, run lengths and DP operations are not charged. Hits
// counts improving left extensions and successful ancestor witnesses.
// A failed tick reports the first over-budget test, not a partial plan.
func carryPlan(x []shiftMask, k, budget int) (*TranslatePlan, FenceSearch) {
	m := len(x)
	if budget <= 0 || m == 0 || m > 65535 || k < 1 || k > 128 {
		return nil, FenceSearch{}
	}
	g := carryIndex{fenceIndex: fenceIndex{
		x: x, table: make([]uint16, 1<<bits.Len(uint(2*m-1))),
		limit: min(budget, int(^uint(0)>>1)-1),
	}}
	for i := range 2 {
		g.link[i] = make([]uint16, m)
		if !g.create(i + 1) {
			return nil, g.info
		}
	}
	if !g.history() {
		return nil, g.info
	}
	g.runs()
	s := priceState{x: x, choice: make([]shiftMatch, m), upper: newPriceSuffix(m), limit: -1}
	var reach [2]int
	periodic := int(g.right[0]) == m
	for t := m - 1; t >= 0; t-- {
		s.choice[t].length = 1
		price := shiftLiteralPrice(x[t])
		s.upper.dp[t] = price.plus(s.upper.dp[t+1])
		if !periodic && t+1 < m && !g.inherit(t, &s) {
			return nil, g.info
		}
		for h := 2; h >= 1; h-- {
			if h == 1 && t+2 <= m {
				s.upper.minima.push(s.upper.dp, t+2)
			}
			var ok bool
			if periodic {
				reach[h-1], ok = g.scan(t, h, reach[h-1], &s)
			} else {
				reach[h-1], ok = g.search(t, h, reach[h-1], price.adds, &s)
			}
			if !ok {
				return nil, g.info
			}
		}
		// Only now is dp[t] a lower bound for either period.
		for i, r := range reach {
			if r != 0 {
				g.bound[i] = carryMax(g.bound[i], s.upper.dp[t])
			}
		}
	}
	c := s.upper.dp[0]
	g.info.ParentSearch = ParentSearch{Bytes: c.size, Adds: c.adds, Lower: c.size, LowerAdds: c.adds}
	g.info.Path = "carry"
	return shiftEncode(x, k, s.choice, c.size), g.info
}
