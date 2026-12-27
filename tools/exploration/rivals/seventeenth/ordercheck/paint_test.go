// The two-read dictionary of graph/PARTIAL.md, with arbitrary word
// addresses, counted at full price. one/REVIEW.md gives the incidence
// and common-neighbour bounds. This check relaxes the colored components
// as independent, and ignores conflicts between different image classes.
// Passing the relaxation is not a construction.
package main

import (
	"math/bits"
	"os"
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

// For 238 words, the two colour-parity
// parts must support the C4-free graph on 256 edges. Each has >=8 words.
// For <=50 words in the largest star, only their separate sizes matter.
const paintT = 238

// Uncoloured edges on t vertices with maximum star at most q.
// Count length-two paths according to whether the private supports
// of their two rows intersect. Keep the t^2 factor after clearing
// both denominators. These products fit a signed 32-bit int.
func paintWalks(t, q int) int {
	if q < 2 || t < 2 {
		return 0
	}
	lo, hi := 0, t*t/4
	for lo < hi {
		v := (lo + hi + 1) / 2
		if 4*v*v <= 2*t*(q-1)*v+t*t*(t-2) {
			lo = v
		} else {
			hi = v - 1
		}
	}
	return lo
}

// A cycle whose six edge labels are all distinct. Its six words
// have maximum star two. A missing factor t/2 gave a false upper
// bound of five here in the first algebraic translation.
func TestPaintSixCycle(t *testing.T) {
	var x int
	stars := map[int]int{}
	labels := map[int]bool{}
	for _, edge := range [][2]int{{0, 0}, {1, 1}, {0, 2}, {2, 1}, {1, 0}, {2, 2}} {
		for i := 0; i < 6; i++ {
			y := x ^ (1 << i)
			stars[y]++
			if stars[y] > 2 {
				t.Fatal("not a small star", y)
			}
		}
		r := 1<<edge[0] | 1<<(edge[1]+3)
		if labels[r] {
			t.Fatal("duplicate edge", edge)
		}
		labels[r] = true
		x ^= r
	}
	if x != 0 || paintWalks(6, 2) < 6 {
		t.Fatal(x, paintWalks(6, 2))
	}
}

// Exhaust the even component on five private coordinates. A pair may
// have many witnesses in the dictionary, but only one edge per label
// is counted. Check every star separately, not just a chosen maximum.
func TestPaintCube(t *testing.T) {
	var vertices []int
	for x := 0; x < 32; x++ {
		if bits.OnesCount(uint(x))%2 == 0 {
			vertices = append(vertices, x)
		}
	}
	var centers [32]uint16
	var adjacent [16]uint16
	var tags [16][16]uint32
	for i, x := range vertices {
		for v := 0; v < 5; v++ {
			centers[x^(1<<v)] |= 1 << i
		}
		for j, y := range vertices {
			if bits.OnesCount(uint(x^y)) == 2 && bits.OnesCount(uint((x^y)&3)) == 1 {
				adjacent[i] |= 1 << j
				tags[i][j] = 1 << (x ^ y)
			}
		}
	}
	f := paintStarEnvelope()
	for mask := 0; mask < 1<<len(vertices); mask++ {
		words := uint16(mask)
		q := 0
		for _, neighbors := range centers {
			star := neighbors & words
			if star == 0 {
				continue
			}
			q = max(q, bits.OnesCount16(star))
			for r := words &^ star; r != 0; r &= r - 1 {
				i := bits.TrailingZeros16(r)
				if bits.OnesCount16(adjacent[i]&star) > 2 {
					t.Fatal("too many neighbours into star", words, i, star)
				}
			}
		}
		var seen uint32
		for r := words; r != 0; r &= r - 1 {
			i := bits.TrailingZeros16(r)
			for z := r & adjacent[i]; z != 0; z &= z - 1 {
				seen |= tags[i][bits.TrailingZeros16(z)]
			}
		}
		n, m := bits.OnesCount16(words), bits.OnesCount32(seen)
		if m > paintWalks(n, q) || m > f[n][q] {
			t.Fatal("cube bound", n, q, m, words, paintWalks(n, q), f[n][q])
		}
	}
	t.Log("checked", 1<<len(vertices), "dictionaries on 2+3 private coordinates")
}

// Peel a maximum star and bound the rest at its actual size.
// Every edge is contained in at least one star of size >=2.
type paintStars [paintT + 1][paintT + 1]int

func paintStarEnvelope() *paintStars {
	f := new(paintStars)
	for t := 2; t <= paintT; t++ {
		for q := 2; q <= t; q++ {
			f[t][q] = max(f[t][q-1], min(paintWalks(t, q), q*q/4+2*(t-q)+f[t-q][q]))
		}
		for q := t + 1; q <= paintT; q++ {
			f[t][q] = f[t][t]
		}
	}
	return f
}

// In the n words after the first star, classes of sizes q_i can
// account for at most E[q_i] coloured edges each. Taking out j further
// stars leaves at least sum(max(q_i-j,0)) words. Lower-bound that
// sum using four different nonnegative penalties per class.
const paintDepth = 3

type paintResidues [paintDepth + 1][4][paintT + 1]int

func paintAfterStars(types *[paintMax + 1][]paintType) *paintResidues {
	const last = paintT - 51
	result := new(paintResidues)
	for j := 1; j <= paintDepth; j++ {
		for w := 0; w < 4; w++ {
			// At most t words, at least m coloured edges. Omitted zero-edge
			// classes cannot decrease a nonnegative cost.
			var cost [last + 1][paintM + 1]int
			for t := range cost {
				for m := 1; m <= paintM; m++ {
					cost[t][m] = 1000000
				}
			}
			for q := 1; q <= last; q++ {
				prev := -1
				for i := len(types[q+1]) - 1; i >= 0; i-- {
					r := types[q+1][i]
					penalty := [4]int{0, 3 * r.mu, 5 * r.mu, 3 * max(0, r.mu-1)}[w]
					// Same penalty, but an earlier type covers at least as many edges.
					if prev == penalty || r.m == 0 {
						continue
					}
					prev = penalty
					c := max(q-j, 0) + penalty
					for t := q; t <= last; t++ {
						for m := 1; m <= paintM; m++ {
							cost[t][m] = min(cost[t][m], cost[t-q][max(0, m-r.m)]+c)
						}
					}
				}
			}
			for t := range cost {
				result[j][w][t] = cost[t][paintM]
			}
		}
	}
	return result
}

// A second derivation uses one small unbounded knapsack and
// three integral ratio checks. It is independent of the coloured
// edge budget in paintAfterStars. A smaller entry is a valid, possibly
// weaker, lower bound. Use it for all decisions below.
func paintSimple(t *testing.T, e *paintRanks, types *[paintMax + 1][]paintType) *paintResidues {
	const last = paintT - 51
	res := new(paintResidues)
	for j := 1; j <= paintDepth; j++ {
		var gain [last + 1]int
		for q := 1; q <= last; q++ {
			for _, r := range types[q+1] {
				u := max(q-j, 0)
				if r.m > q && q <= j {
					t.Fatal("free excess", j, q, r)
				}
				for _, h := range []int{3, 5} {
					if 255*(u+h*r.mu) < (120-j+21*h)*r.m {
						t.Fatal("colour penalty", j, r, h)
					}
				}
				if 138*(u+3*max(0, r.mu-1)) < (181-j)*(r.m-q) {
					t.Fatal("residual penalty", j, r)
				}
			}
			if q <= j {
				continue
			}
			for i := q - j; i <= last; i++ {
				gain[i] = max(gain[i], gain[i-q+j]+e[8][q]-q)
			}
		}
		for n := paintT - 83; n <= last; n++ {
			i := 0
			for i <= last && gain[i] < paintM-n {
				i++
			}
			res[j][0][n] = i
			res[j][1][n] = (paintM*(120-j+21*3) + 254) / 255
			res[j][2][n] = (paintM*(120-j+21*5) + 254) / 255
			res[j][3][n] = ((181-j)*(paintM-n) + 137) / 138
		}
	}
	return res
}

func paintSmall(s, b int, cost *paintResidues, f *paintStars) int {
	a, n := paintT-b, paintT-s
	var least [paintDepth + 1]int
	for j := 1; j <= paintDepth; j++ {
		p := &cost[j]
		least[j] = max(p[0][n], p[1][n]-3*min(a, b), p[2][n]-5*min(a, b), p[3][n]-3*(a-s))
	}
	// Both parts see the same upper limit on star size. A star
	// belongs to only one part. At each step it may be either one.
	type state struct{ x, y, lim, j int }
	memo := map[state]int{}
	var remove func(int, int, int, int) int
	remove = func(x, y, lim, j int) int {
		if j > paintDepth {
			return f[x][lim] + f[y][lim]
		}
		lim = min(lim, x+y-least[j])
		if lim < 2 {
			return 0
		}
		key := state{x, y, lim, j}
		if z, ok := memo[key]; ok {
			return z
		}
		best := 0
		for q := lim; q >= 2; q-- {
			cap := f[x][q] + f[y][q]
			if cap <= best {
				break
			}
			if q <= x {
				inc := q*q/4 + 2*(x-q)
				if inc+f[x-q][q]+f[y][q] > best {
					best = max(best, min(cap, inc+remove(x-q, y, q, j+1)))
				}
			}
			if q <= y {
				inc := q*q/4 + 2*(y-q)
				if inc+f[x][q]+f[y-q][q] > best {
					best = max(best, min(cap, inc+remove(x, y-q, q, j+1)))
				}
			}
		}
		memo[key] = best
		return best
	}
	return min(f[a][s]+f[b][s], s*s/4+2*(a-s)+remove(a-s, b, s, 1))
}

type paintBudget struct{ edges, plus int }

// For 84 <= s <= 115. Give the q words of each residual image class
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
				parity := 0
				for l := 0; l <= b; l++ {
					parity = max(parity, min(r.uncolored(l), l*d, l*q)+l*(b-l)+2*b)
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
	f := paintStarEnvelope()
	// Both parity parts of the coloured graph have at least eight words.
	best, at := 0, 0
	for b := 1; b <= paintT/2; b++ {
		a := paintT - b
		if b < 8 {
			if paintLoad(paintM, a) <= paintPairs(b) {
				t.Fatal("small side", b)
			}
			continue
		}
		if z := f[a][50] + f[b][50]; z > best {
			best, at = z, b
		}
	}
	if best != 3581 || at != 8 {
		t.Fatal("tiny", best, at)
	}
	t.Logf("s=2..50, uncoloured upper bound %d with smaller part %d", best, at)
	cost := paintSimple(t, e, &types)
	if os.Getenv("FMATRIX_ORDER") == "full" {
		stronger := paintAfterStars(&types)
		checked := 0
		for j := 1; j <= paintDepth; j++ {
			for w := 0; w < 4; w++ {
				for n := paintT - 83; n <= paintT-51; n++ {
					if stronger[j][w][n] < cost[j][w][n] {
						t.Fatal("cost contradiction", n, j, w, stronger[j][w][n], cost[j][w][n])
					}
					checked++
				}
			}
		}
		t.Log("checked penalty bounds", checked)
	}
	best = 0
	var other int
	for s := 83; s >= 51; s-- {
		for b := 8; b <= paintT-s; b++ {
			a := paintT - b
			if f[a][s]+f[b][s] <= best {
				continue
			}
			z := paintSmall(s, b, cost, f)
			if z > best {
				best, at, other = z, s, b
			}
		}
	}
	if best != 3550 || at != 83 {
		t.Fatal("small", at, best, other)
	}
	t.Logf("s=51..83, uncoloured upper bound %d at %d with opposite size %d", best, at, other)
	best = 0
	for s := 84; s <= 115; s++ {
		got := paintMiddle(s, &types, e)
		t.Logf("s=%d bound %d", s, got)
		if got <= 0 || got >= paintN {
			t.Fatal("middle", s, got)
		}
		if got > best {
			best, at = got, s
		}
	}
	if best != 3550 || at != 84 {
		t.Fatal("middle maximum", best, at)
	}
	t.Logf("s=84..115, uncoloured upper bound %d at %d", best, at)
}
