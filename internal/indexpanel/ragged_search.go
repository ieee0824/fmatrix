//go:build !armprobe || raggedprobe

package indexpanel

import "math/bits"

// There are a-1 complete rows and p real cells in the last row. Thus
// p columns have height a, the other b-p columns height a-1.
type raggedShape struct{ a, b, p int }

func shapeForWidth(m, b int) raggedShape {
	rows := (m - 1) / b
	return raggedShape{rows + 1, b, m - rows*b}
}

// With y positive columns, the total number of predicted ones ranges
// from L(y) to U(y). On the plateau where the mismatch floor t suffices,
// the literal fee is concave. Outside it one step towards the plateau
// saves at least c and costs at most one. Its two ends, or the two
// neighboring integers if the plateau is empty, suffice.
func (s raggedShape) innerBound(w, t, c int) int {
	a, b, p := s.a, s.b, s.p
	g := a - 1
	hi := min(g*b+p, w+t)
	lo := max(0, w-t)
	y1 := (hi + b - p) / a
	if hi <= g*(b-p) {
		y1 = hi / g
	}
	y2 := (lo - p + g - 1) / g
	if lo <= a*p {
		y2 = (lo + a - 1) / a
	}
	cost := func(y int) int {
		e := max(t, g*y+max(0, y-b+p)-w, w-g*y-min(y, p))
		return c*e + min(y, 1+b-y)
	}
	return min(cost(y1), cost(y2))
}

func (s raggedShape) outerBound(w, c int) int {
	// Fix the prediction for the short row, then round the count for
	// the other rows to the adjacent integers. Clamp at both ends.
	best := radixInfinity.units
	for bit := range 2 {
		rem := w - bit*s.p
		y := min(s.a-1, max(0, rem)/s.b)
		for i := y; i <= min(y+1, s.a-1); i++ {
			delta := rem - i*s.b
			best = min(best, c*max(delta, -delta)+min(i+bit, 1+s.a-i-bit))
		}
	}
	return best
}

type raggedBuilder struct {
	*axisBuilder
	prefix       []uint16
	reps, copies [128]int
	distinct     int
}

func newRagged(s *axisBuilder) *raggedBuilder {
	u := &raggedBuilder{axisBuilder: s, prefix: make([]uint16, (s.pitch+1)*s.k)}
	for j := range s.k {
		rank := u.prefix[j*(s.pitch+1):]
		words := s.rare[j*s.pitch : (j+1)*s.pitch]
		for i, v := range words {
			rank[i+1] = rank[i] + uint16(bits.OnesCount32(v))
		}
		// Reuse a price only on exact equality. Complementary columns
		// need not have the same one-byte base charge.
		rep := j
		for _, prev := range u.reps[:u.distinct] {
			if s.ones[prev] != s.ones[j] {
				continue
			}
			other := s.rare[prev*s.pitch : (prev+1)*s.pitch]
			i := 0
			for i < len(words) && words[i] == other[i] {
				i++
			}
			if i == len(words) {
				rep = prev
				break
			}
		}
		if rep == j {
			u.reps[u.distinct] = j
			u.distinct++
		}
		u.copies[rep]++
	}
	// b=m-1 and a=2 can require m+1 counters.
	s.count = make([]uint16, s.m+1)
	return u
}

// Count stored (possibly inverted) ones in [0,t).
func (u *raggedBuilder) rank(j, t int) int {
	n := int(u.prefix[j*(u.pitch+1)+(t>>5)])
	if t&31 != 0 {
		n += bits.OnesCount32(u.rare[j*u.pitch+(t>>5)] & (1<<(t&31) - 1))
	}
	return n
}

// Adjacent unequal bits b apart force at least one correction per two
// disagreements. For two rows the pairs are disjoint and this is exact.
func (u *raggedBuilder) lag(j, b int) int {
	x := u.rare[j*u.pitch : (j+1)*u.pitch]
	y, shift := x[b>>5:], uint(b&31)
	n, count := u.m-b, 0
	for i := 0; n > 0; i++ {
		v := y[i] >> shift
		if shift != 0 && i+1 < len(y) {
			v |= y[i+1] << (32 - shift)
		}
		v ^= x[i]
		if n < 32 {
			v &= 1<<n - 1
		}
		count += bits.OnesCount32(v)
		n -= 32
	}
	return count
}

type raggedTally struct{ ones, zeros, errors int }

func (v *raggedTally) add(h, g int) {
	v.errors += min(h, g-h)
	if h*2 > g {
		v.ones++
	} else if h*2 < g {
		v.zeros++
	}
}

func (v raggedTally) fit(price int, invert, inner bool) axisFit {
	if invert {
		v.ones, v.zeros = v.zeros, v.ones
	}
	return axisFit{v.errors*price + min(v.ones, 1+v.zeros), v.errors, 1+v.zeros < v.ones, inner}
}

func (s raggedShape) length(inner bool, i int) int {
	if inner {
		if i < s.p {
			return s.a
		}
		return s.a - 1
	}
	if i == s.a-1 {
		return s.p
	}
	return s.b
}

func (s raggedShape) tally(v []uint16, inner bool) raggedTally {
	var t raggedTally
	for i, h := range v {
		t.add(int(h), s.length(inner, i))
	}
	return t
}

func raggedBetter(x, y axisFit) axisFit {
	if y.score < x.score || y.score == x.score && y.errors < x.errors {
		return y
	}
	return x
}

// Evaluate the outer predictor by successive word ranks. Skip the inner
// histogram when its lower bound cannot beat the outer fit or the budget.
// A returned bound larger than room is used only to reject this width.
func (u *raggedBuilder) fitBudget(s raggedShape, j, room int) axisFit {
	w := u.ones[j]
	inv := w*2 > u.m
	if w == 0 || w == u.m {
		return axisFit{score: priceOfConstant(w, u.m, u.price), base: inv}
	}
	var high raggedTally
	before := 0
	for i := 1; i < s.a; i++ {
		v := u.rank(j, i*s.b)
		high.add(v-before, s.b)
		before = v
	}
	rare := min(w, u.m-w)
	high.add(rare-before, s.p)
	outer := high.fit(u.price, inv, false)
	diff := u.lag(j, s.b)
	if s.a == 2 {
		// There are diff ties, then whole pairs of ones and singletons.
		paired := u.rank(j, s.p) + rare - u.rank(j, s.b)
		n := (paired-diff)/2 + rare - paired
		low := raggedTally{n, s.b - n - diff, diff}
		return raggedBetter(outer, low.fit(u.price, inv, true))
	}
	bound := s.innerBound(w, (diff+1)/2, u.price)
	if bound > outer.score {
		return outer
	}
	if bound > room {
		return axisFit{score: bound}
	}
	_, lo := u.hist(j, s.a, s.b, ^uint32(0)/uint32(s.b)+1)
	return raggedBetter(outer, s.tally(lo, true).fit(u.price, inv, true))
}

// Recompute the two lists for the winning width. Also used by exhaustive
// tests to evaluate a width without ranks or mismatch bounds.
func (u *raggedBuilder) raw(s raggedShape, j int, table []cutMask) axisFit {
	invert := 2*u.ones[j] > u.m
	hi, lo := u.hist(j, s.a, s.b, ^uint32(0)/uint32(s.b)+1)
	best := raggedBetter(s.tally(hi, false).fit(u.price, invert, false),
		s.tally(lo, true).fit(u.price, invert, true))
	if table != nil {
		data, offset := hi, 0
		if best.inner {
			data, offset = lo, s.a
		}
		for i, h := range data {
			g := s.length(best.inner, i)
			n := int(h)
			if invert {
				n = g - n
			}
			if 2*n != g && (2*n > g) != best.base {
				table[offset+i].toggle(j)
			}
		}
	}
	return best
}

func (u *raggedBuilder) tryWidth(best axisChoice, s raggedShape, prune bool) axisChoice {
	z := axisChoice{score: 4 + 9*(s.a+s.b), q: s.b}
	var lower [128]int
	if prune {
		for _, j := range u.reps[:u.distinct] {
			w := u.ones[j]
			lower[j] = min(s.outerBound(w, u.price), s.innerBound(w, 0, u.price))
			z.score += lower[j] * u.copies[j]
			if !z.better(best) {
				return best
			}
		}
	}
	for j := range u.k {
		var fit axisFit
		copies := 1
		if prune {
			copies = u.copies[j]
			if copies == 0 {
				continue
			}
			fit = u.fitBudget(s, j, (best.score-z.score)/copies+lower[j])
		} else {
			fit = u.raw(s, j, nil)
		}
		z.score += (fit.score - lower[j]) * copies
		z.errors += fit.errors * copies
		if prune && !z.better(best) {
			return best
		}
	}
	if z.better(best) {
		return z
	}
	return best
}

// The fixed cost is monotone on each side of the square root. Try the
// closest shapes first, keeping ties by correction count and then width.
func (u *raggedBuilder) solveAll(limit int, prune bool) axisChoice {
	best := axisChoice{score: limit}
	root := 1
	for (root+1)*(root+1) <= u.m {
		root++
	}
	for _, step := range []int{-1, 1} {
		start := root
		if step > 0 {
			start++
		}
		for b := start; b >= 2 && b < u.m; b += step {
			s := shapeForWidth(u.m, b)
			if prune && 4+9*(s.a+s.b) > best.score {
				break
			}
			best = u.tryWidth(best, s, prune)
		}
	}
	return best
}
