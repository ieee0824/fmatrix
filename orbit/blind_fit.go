package orbit

import (
	"math/bits"
	"sort"
)

func blindAbs(x int64) uint64 {
	if x < 0 {
		return -uint64(x)
	}
	return uint64(x)
}

// Do not give a majority relation to sort.Slice. On arbitrary input
// it can contain cycles. A bounded merge pass still gives a permutation.
func (p *BlindPlan) differences(a []int64, e int) []int64 {
	m, n, votes := p.m, p.n, 4*e+1
	order, tmp := make([]int32, n), make([]int32, n)
	for j := range order {
		order[j] = int32(j)
	}
	before := func(x, y int32) bool {
		score := 0
		for i := range votes {
			u, v := blindAbs(a[i*n+int(x)]), blindAbs(a[i*n+int(y)])
			if u < v {
				score++
			} else if u > v {
				score--
			}
		}
		return score >= 0
	}
	for width := 1; width < n; width *= 2 {
		for start := 0; start < n; start += 2 * width {
			mid, end := min(start+width, n), min(start+2*width, n)
			i, j := start, mid
			for k := start; k < end; k++ {
				if j == end || i < mid && before(order[i], order[j]) {
					tmp[k] = order[i]
					i++
				} else {
					tmp[k] = order[j]
					j++
				}
			}
		}
		order, tmp = tmp, order
	}
	p.order = make([]int32, n)
	ref := int(order[0])
	for k, id := range order {
		opposite := 0
		for i := range votes {
			x, y := a[i*n+ref], a[i*n+int(id)]
			if x != 0 && y != 0 && (x < 0) != (y < 0) {
				opposite++
			}
		}
		p.order[k] = id + 1
		if opposite > votes/2 {
			p.order[k] = -p.order[k]
		}
	}
	d := make([]int64, m*n)
	p.neg = make([]bool, m)
	anyNegative := false
	for i := range m {
		neg := 0
		for t, id := range order {
			x := a[i*n+int(id)]
			if x != 0 && (x < 0) != (p.order[t] < 0) {
				neg++
			}
		}
		p.neg[i] = neg > n/2
		anyNegative = anyNegative || p.neg[i]
		var last int64
		for t, id := range order {
			v := a[i*n+int(id)]
			if p.neg[i] != (p.order[t] < 0) {
				if v == -1<<63 {
					return nil
				}
				v = -v
			}
			diff := v - last
			if (v < last) != (diff < 0) {
				return nil
			}
			d[t*m+i] = diff
			last = v
		}
	}
	if !anyNegative {
		p.neg = nil
	}
	return d
}

func blindGCD(x, y uint64) uint64 {
	for y != 0 {
		x, y = y, x%y
	}
	return x
}

// Exact distance even between the smallest and largest signed values.
func blindGap(x, y int64) uint64 {
	if x < y {
		return uint64(y) - uint64(x)
	}
	return uint64(x) - uint64(y)
}

// y-y0 = signed(b/c)*(x-x0). Keep an anchor instead of a possibly
// overflowing intercept. The absolute numerator and denominator of
// the reduced slope each fit in 64 unsigned bits.
type blindLine struct {
	x0, y0 int64
	b, c   uint64
	neg    bool
}

func blindThrough(x, y, u, v int64) blindLine {
	b, c := blindGap(y, v), blindGap(x, u)
	g := blindGCD(b, c) // the caller has x<u
	return blindLine{x, y, b / g, c / g, v < y}
}
func (l blindLine) contains(x, y int64) bool {
	if l.b == 0 || x == l.x0 {
		return y == l.y0
	}
	if ((y < l.y0) != (x < l.x0)) != l.neg {
		return false
	}
	h1, t1 := bits.Mul64(blindGap(y, l.y0), l.c)
	h2, t2 := bits.Mul64(blindGap(x, l.x0), l.b)
	return h1 == h2 && t1 == t2
}

// Return the inverse only if it is integral and within signed range.
func (l blindLine) inverse(y int64) (int64, bool) {
	v := blindGap(y, l.y0)
	if l.b == 0 || v%l.b != 0 {
		return 0, false
	}
	hi, delta := bits.Mul64(v/l.b, l.c)
	if hi != 0 {
		return 0, false
	}
	at := uint64(l.x0) ^ (uint64(1) << 63)
	if (y < l.y0) != l.neg {
		if delta > at {
			return 0, false
		}
		return l.x0 - int64(delta), true
	}
	if delta > ^at {
		return 0, false
	}
	return l.x0 + int64(delta), true
}

// Each residue class of sorted positions has at most three points,
// with distinct horizontal coordinates. Five Misra-Gries counters
// retain every line occurring in over one sixth of the candidate pairs.
func blindFit(x, y []int64, ids []int, k int) (blindLine, bool) {
	var lines [5]blindLine
	var count [5]int
	push := func(l blindLine) {
		free := -1
		for j, f := range count {
			h := lines[j]
			if f == 0 {
				free = j
			} else if h.b == l.b && h.c == l.c && h.neg == l.neg && h.contains(l.x0, l.y0) {
				count[j]++
				return
			}
		}
		if free >= 0 {
			lines[free], count[free] = l, 1
		} else {
			for j := range count {
				count[j]--
			}
		}
	}
	for a := 0; a < k; a++ {
		for i := a; i < len(ids); i += k {
			for j := i + k; j < len(ids); j += k {
				u, v := ids[i], ids[j]
				push(blindThrough(x[u], y[u], x[v], y[v]))
			}
		}
	}
	var best blindLine
	support := 0
	for j, f := range count {
		if f == 0 {
			continue
		}
		hits := 0
		for i, v := range x {
			if lines[j].contains(v, y[i]) {
				hits++
			}
		}
		if hits > support {
			support, best = hits, lines[j]
		}
	}
	return best, support > len(ids)/2
}

// A majority, when present, is the only multiplicity required for
// choosing a pilot. The true maximum of the pilot is found after sorting.
func blindPilot(d []int64, m, n int) int {
	pivot, minimum := 0, m
	for t := 1; t < n; t++ {
		v := d[t*m:][:m]
		var z int64
		count := 0
		for _, x := range v {
			if count == 0 {
				z = x
			}
			if z == x {
				count++
			} else {
				count--
			}
		}
		count = 0
		for _, x := range v {
			if z == x {
				count++
			}
		}
		if count <= m/2 {
			return t
		}
		if count < minimum {
			minimum, pivot = count, t
		}
	}
	return pivot
}

type blindClass struct {
	u    int64
	rows []int
}

func (p *BlindPlan) coordinates(d []int64) []blindClass {
	m, n := p.m, p.n
	t := blindPilot(d, m, n)
	if t == 0 {
		return nil
	}
	p.stat.Pivot = t
	x := d[t*m:][:m]
	ids := make([]int, m)
	for i := range ids {
		ids[i] = i
	}
	sort.Slice(ids, func(i, j int) bool {
		u, v := ids[i], ids[j]
		return x[u] < x[v] || x[u] == x[v] && u < v
	})
	k := (m + 2) / 3
	for a := 0; a < m; {
		b := a + 1
		for b < m && x[ids[b]] == x[ids[a]] {
			b++
		}
		k = max(k, b-a)
		a = b
	}
	lines := make([]blindLine, n-1)
	active := 0
	for j := range lines {
		line, ok := blindFit(x, d[(j+1)*m:][:m], ids, k)
		if !ok {
			return nil
		}
		lines[j] = line
		if line.b != 0 {
			active++
		}
	}
	z := make([]int64, m)
	good := make([]bool, m)
	var anchor int64
	validRows := 0
	for i := range m {
		score := 0
		for j, l := range lines {
			v, ok := l.inverse(d[(j+1)*m+i])
			if !ok {
				continue
			}
			if score == 0 {
				z[i] = v
			}
			if z[i] == v {
				score++
			} else {
				score--
			}
		}
		hits := 0
		for j, l := range lines {
			if blindGap(z[i], l.x0)%l.c != 0 {
				hits = 0
				break
			}
			if l.b != 0 && l.contains(z[i], d[(j+1)*m+i]) {
				hits++
			}
		}
		if hits > active/2 {
			good[i] = true
			if validRows == 0 || z[i] < anchor {
				anchor = z[i]
			}
			validRows++
		}
	}
	if validRows == 0 {
		return nil
	}
	p.stat.Rejected = m - validRows
	var grid uint64
	for i := range z {
		if !good[i] {
			z[i] = anchor
		}
		grid = blindGCD(grid, blindGap(z[i], anchor))
	}
	// Every accepted coordinate is congruent to x0 modulo c.
	// Thus grid/c is integral. Only after exact division do we
	// intentionally take the low 64 bits of a coefficient.
	p.coeff = make([]blindAB, n-1)
	for j, l := range lines {
		v := int64(blindGap(anchor, l.x0) / l.c * l.b)
		if (anchor < l.x0) != l.neg {
			v = -v
		}
		b := int64(grid / l.c * l.b)
		if l.neg {
			b = -b
		}
		p.coeff[j] = blindAB{l.y0 + v, b}
	}
	sort.Slice(ids, func(i, j int) bool {
		u, v := ids[i], ids[j]
		return z[u] < z[v] || z[u] == z[v] && u < v
	})
	var groups []blindClass
	for start := 0; start < m; {
		end := start + 1
		for end < m && z[ids[end]] == z[ids[start]] {
			end++
		}
		var u int64
		if grid != 0 {
			u = int64(blindGap(z[ids[start]], anchor) / grid)
		}
		groups = append(groups, blindClass{u, ids[start:end:end]})
		start = end
	}
	return groups
}
