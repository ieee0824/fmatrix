// The two-read dictionary of graph/PARTIAL.md, with arbitrary word
// addresses, counted at full price. one/REVIEW.md gives the incidence
// and common-neighbour bounds. This check relaxes the colored components
// as independent, and lets the residual classes reuse the same words.
// Passing the relaxation is not a construction.
package main

import (
	"math/bits"
	"testing"
)

const (
	paintN   = 64 * 56
	paintM   = 256
	paintMax = 239
)

type paintRanks [9][paintMax + 1]int

// Enumerate shifted families of the smaller layer. Opposite vertices
// are then taken in descending order of their degree into the family.
func paintShift(k, h int, e *[paintMax + 1]int) int {
	var a, b []int
	for z := 0; z < 1<<k; z++ {
		switch bits.OnesCount(uint(z)) {
		case h - 1:
			a = append(a, z)
		case h:
			b = append(b, z)
		}
	}
	capB := len(b)
	if k == 8 && h == 4 {
		capB = 64
	}
	if len(a) > len(b) {
		a, b = b, a
		capB = len(b)
	}
	before := make([]uint64, len(a))
	next := make([][]int, len(a))
	for i, x := range a {
		for j, y := range a[:i] {
			// A leftward shift by one free position. Transitive
			// closure supplies every move to a smaller free index.
			if bits.OnesCount(uint(x^y)) == 2 && bits.OnesCount(uint(x-y)) == 1 {
				before[i] |= uint64(1) << j
			}
		}
		for j, y := range b {
			if bits.OnesCount(uint(x^y)) == 1 {
				next[i] = append(next[i], j)
			}
		}
	}
	if len(a) > 64 {
		panic("mask too short")
	}
	deg := make([]int, len(b))
	var hist [9]int
	hist[0] = len(b)
	n := 0
	var visit func(int, uint64)
	visit = func(i int, taken uint64) {
		if i == len(a) {
			n++
			y := bits.OnesCount64(taken)
			m, x := 0, 0
			for d := k; d > 0; d-- {
				for j := 0; j < hist[d] && x < capB; j++ {
					x++
					m += d
					r := x + y - 1
					e[r] = max(e[r], m)
				}
			}
			return
		}
		visit(i+1, taken)
		if before[i]&^taken != 0 {
			return
		}
		for _, j := range next[i] {
			hist[deg[j]]--
			deg[j]++
			hist[deg[j]]++
		}
		visit(i+1, taken|uint64(1)<<i)
		for _, j := range next[i] {
			hist[deg[j]]--
			deg[j]--
			hist[deg[j]]++
		}
	}
	visit(0, 0)
	return n
}

func paintCeilings(t *testing.T) *paintRanks {
	t.Helper()
	e := new(paintRanks)
	n := 0
	for k := 1; k <= 8; k++ {
		for h := max(1, k-4); h <= min(k, 4); h++ {
			q := paintShift(k, h, &e[k])
			if k == 8 && q != 2431 {
				t.Fatal("8-point ideals", q)
			}
			n += q
		}
		// A single image class may split into many components on the
		// original dedicated columns. Their ranks add within a class.
		for r := 1; r <= paintMax; r++ {
			v := max(e[k][r], e[k-1][r], e[k][r-1])
			for s := 1; s <= r/2; s++ {
				v = max(v, e[k][s]+e[k][r-s])
			}
			e[k][r] = min(v, paintM)
		}
	}
	if n != 2976 || e[8][26] != 41 || e[8][34] != 60 || e[8][55] != 105 || e[8][119] != 256 {
		t.Fatal(n, e[8][:120])
	}
	t.Log("shifted layers", n)
	return e
}

func paintPairs(n int) int { return n * (n - 1) / 2 }

// Minimum number of pairs of incident edges within b bins.
func paintLoad(d, b int) int {
	if b == 0 {
		if d == 0 {
			return 0
		}
		return 1 << 30
	}
	q := d / b
	return b*paintPairs(q) + q*(d%b)
}

// n equal-image vertices of the same parity. If m colored edges
// use the class, at least k colors and two sides of size >=mu are
// necessary. The number of same-response pairs in this class is
// bounded by pairs. At most largest can use any one response.
type paintType struct{ n, m, k, mu, largest, pairs int }

func paintTypes(e *paintRanks) [paintMax + 1][]paintType {
	var types [paintMax + 1][]paintType
	for n := 1; n <= paintMax; n++ {
		k, mu := 0, 0
		for m := 0; m <= e[8][n-1]; m++ {
			for k <= 8 && e[k][n-1] < m {
				k++
			}
			if k >= n || k > 8 {
				break
			}
			// The graph of the actual dictionary edges has no 4-cycle.
			for mu <= n/2 && (paintLoad(m, mu) > paintPairs(n-mu) ||
				paintLoad(m, n-mu) > paintPairs(mu) || m > mu*(n-mu)) {
				mu++
			}
			if mu > n/2 {
				break
			}
			left := n - max(mu, k)
			pairs := paintPairs(left) + paintPairs(max(1, mu-k+1))
			r := paintType{n, m, k, mu, left, pairs}
			a := types[n]
			if l := len(a); l > 0 && a[l-1].mu == mu && a[l-1].k == k {
				a[l-1] = r
			} else {
				a = append(a, r)
			}
			types[n] = a
		}
	}
	return types
}

// D counts uncolored rows against b arbitrary opposite words.
// Two different words in one image class have at most two shared
// neighbours, and none if their eight color bits differ.
func (r paintType) uncolored(b int) int {
	lo, hi := 0, b*r.largest
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if paintLoad(mid, b) <= 2*r.pairs {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// A star is a set of words at distance one, on a private bit,
// from a common centre. It contains at most one word in each image
// class. After the first star is removed, classes of sizes q_i can
// account for at most E[q_i] coloured edges each. Taking out j further
// stars leaves at least sum(max(q_i-j,0)) words.
const paintT = 238
const paintDepth = 6

type paintResidues [paintDepth + 1][paintT + 1]int

func paintAfterStars(e *paintRanks) *paintResidues {
	result := new(paintResidues)
	for j := 1; j <= paintDepth; j++ {
		// At most t words, at least m colours (counted with multiplicity).
		var cost [paintT + 1][paintM + 1]int
		for t := range cost {
			for m := 1; m <= paintM; m++ {
				cost[t][m] = paintMax + 1
			}
		}
		for q := 1; q <= paintT; q++ {
			for t := q; t <= paintT; t++ {
				for m := 1; m <= paintM; m++ {
					cost[t][m] = min(cost[t][m], cost[t-q][max(0, m-e[8][q])]+max(q-j, 0))
				}
			}
		}
		for t := range cost {
			result[j][t] = cost[t][paintM]
		}
	}
	return result
}

// Number of uncoloured edges on t vertices, largest star <=q.
// Count length-two paths according to whether the private supports
// of their two rows intersect. Solve the quadratic with integers.
func paintWalks(t, q int) int {
	if q < 2 || t < 2 {
		return 0
	}
	lo, hi := 0, t*t/4
	for lo < hi {
		v := (lo + hi + 1) / 2
		if 2*v*v <= t*(q-1)*v+t*(t-2) {
			lo = v
		} else {
			hi = v - 1
		}
	}
	return lo
}

// For each of the next six stars, its actual size cannot exceed
// that of its predecessor. Smaller stars are allowed at every step.
func paintSmall(s int, cost *paintResidues) int {
	n := paintT - s
	if paintWalks(paintT, s) < 3000 {
		return paintWalks(paintT, s)
	}
	// Keep only states reachable from this n. Zero legal non-trivial
	// stars implies zero edges as the endpoints of any edge form a star.
	type state struct{ t, p, j int }
	memo := map[state]int{}
	var remove func(int, int, int) int
	remove = func(t, p, j int) int {
		if j > paintDepth {
			return paintWalks(t, p)
		}
		p = min(p, t-cost[j][n])
		if p < 2 {
			return 0
		}
		k := state{t, p, j}
		if z, ok := memo[k]; ok {
			return z
		}
		best := 0
		for q := p; q >= 2; q-- {
			cap := paintWalks(t, q)
			if cap <= best {
				break
			}
			inc := q*q/4 + 2*(t-q)
			if inc+paintWalks(t-q, q) > best {
				best = max(best, min(cap, inc+remove(t-q, q, j+1)))
			}
		}
		memo[k] = best
		return best
	}
	// The eight unit colour differences need at least eight words
	// outside this star that have a different colour response.
	return min(paintWalks(paintT, s), s*s/4+2*(n-8)+remove(n, s, 1))
}

type paintBudget struct{ edges, plus int }

// For 95 <= s <= 115. Give the q words of each residual image class
// ONE extra word back for free when bounding their coloured edges.
// A covers edges within t residual words and to the star. B covers the
// same plus d times the number of classes, d=120-s. No edge with both
// labels already in the star need be assigned outside the star.
func paintMiddle(s int, types *[paintMax + 1][]paintType, e *paintRanks) int {
	n, d := paintT-s, 120-s
	dp := make([][paintM + 1]paintBudget, n+1)
	for t := 1; t <= n; t++ {
		for m := range dp[t] {
			dp[t][m] = paintBudget{-1000000, -1000000}
		}
	}
	for m := 1; m <= paintM; m++ {
		dp[0][m] = paintBudget{-1000000, -1000000}
	}
	for q := 1; q <= n; q++ {
		for t := q; t <= n; t++ {
			b := t - q
			from, to := paintM-e[8][n-t], e[8][t]
			if from > to {
				continue
			}
			for _, r := range types[q+1] {
				// Links to the star require the same eight colour bits.
				w := 2 * (q - max(r.mu, r.k))
				u := min(r.uncolored(b), d*b, q*b)
				// All remaining classes lie on two sides. Only one side
				// can have neighbours in the current class.
				parity := paintN
				if t == n {
					parity = 0
					for l := 0; l <= b; l++ {
						parity = max(parity, min(r.uncolored(l), l*d, l*q)+l*(b-l)+2*b)
					}
				}
				for m := from; m <= to; m++ {
					need := max(m-r.m, paintM-e[8][n-b])
					prev := dp[b][need]
					if prev.edges < 0 {
						continue
					}
					row := &dp[t][m]
					// At most d edges per pair of classes, since the assigned
					// rows are a matching meeting the d missing labels.
					bound := min(prev.edges+u, prev.plus, parity) + w
					row.edges = max(row.edges, min(bound, t*t/4+2*t))
					row.plus = max(row.plus, min(prev.plus+u+w, t*t/4+2*t+d*b)+d)
				}
			}
		}
	}
	inside := s * s / 4
	if s > 112 {
		inside = 56 * (s - 56)
	}
	return inside + dp[n][paintM].edges
}

// For large s, two different labels z cannot both have the one
// exceptional displacement. For all others, at least 24 rows are
// missed even if every possible label is used as a star endpoint.
func paintLarge(t *testing.T, e *paintRanks) {
	g := newColorGraph(t)
	var best [2][2]int
	for diff := 1; diff <= 255; diff++ {
		for part := 0; part < 2; part++ {
			count := 0
			for i, x := range g.label {
				if i/64 != part {
					continue
				}
				for _, y := range g.label {
					if x^diff == y {
						count++
					}
				}
			}
			if part == 0 && diff == 255 {
				if count != 64 {
					t.Fatal(count)
				}
				continue
			}
			parity := bits.OnesCount(uint(diff)) % 2
			best[part][parity] = max(best[part][parity], count)
		}
	}
	if best != [2][2]int{{36, 32}, {30, 32}} {
		t.Fatal("ordinary label overlaps", best)
	}
	for _, label := range g.label[64:] {
		if bits.OnesCount(uint(label^255)) != 5 {
			t.Fatal(label)
		}
	}
	// Minimum largest rank under a budget of n words. A connected
	// cycle matroid handles d=1 without this relaxation.
	for d := 2; d <= 4; d++ {
		n := paintT - 120 + d
		var dp [paintT + 1]int
		p := 0
		for dp[n] < paintM && p < n {
			p++
			for j := p; j <= n; j++ {
				dp[j] = max(dp[j], e[8][p]+dp[j-p])
			}
		}
		b := n - p
		needed := 24*(d-1) - paintPairs(d-1)
		available := b*(d-1) + 2*b + b*b/4
		if p != 119-d || needed <= available {
			t.Fatal(d, p, needed, available)
		}
		t.Logf("missing=%d, largest rank >=%d, needed=%d, available <=%d", d, p, needed, available)
	}
}

func TestPaintBounds(t *testing.T) {
	e := paintCeilings(t)
	types := paintTypes(e)
	paintLarge(t, e)
	cost := paintAfterStars(e)
	best, at := 0, 0
	for s := 2; s <= 94; s++ {
		got := paintSmall(s, cost)
		if got > best {
			best, at = got, s
		}
	}
	if best != 3577 || at != 31 {
		t.Fatal("small", at, best)
	}
	t.Logf("s=2..94, uncoloured upper bound %d at %d", best, at)
	best = 0
	for s := 95; s <= 115; s++ {
		got := paintMiddle(s, &types, e)
		t.Logf("s=%d bound %d", s, got)
		if got <= 0 || got >= paintN {
			t.Fatal("middle", s, got)
		}
		if got > best {
			best, at = got, s
		}
	}
	t.Logf("s=95..115, uncoloured upper bound %d at %d", best, at)
}
