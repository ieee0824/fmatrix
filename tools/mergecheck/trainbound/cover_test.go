package main

import (
	"math/bits"
	"testing"
)

// Cover checks use physical rows and sample lanes as bit positions.
// The parent representative is chosen before deciding whether a cut
// really has two structural children.
func TestCoverTwoMasks(t *testing.T) {
	const z int64 = -1 << 63
	a := [][]int64{
		{1, 0, -2, 0, 1, z}, {-1, 0, 2, 0, -1, z},
		{1, 0, -2, 0, 0, 1}, {0, 0, 0, 0, 1, z},
		{z, 0, z, 1, 0, 0}, {0, 0, 0, 0, 0, 0},
		{z, 0, z, -1, 0, 0}, {0, 1, 0, 1, 0, 1},
	}
	x := [][]int64{
		{1, 0, 1, 2, 1, 0}, {0, 0, 0, 0, 0, 0},
		{0, 1, 2, -1, 4, 1}, {2, 3, 1, z, 0, 1},
		{z, 3, z, -1, 2, 2}, {1, 2, -1, 3, -2, 0},
		{3, -1, 1, 1, -1, 0}, {z, 1, -1, z, 0, 1},
	}
	mask := func(l, r int) uint64 {
		var out uint64
		for i, row := range a {
			for j, v := range x {
				_, sum := part(row, v, l, r)
				if sum != 0 {
					out |= uint64(1) << (i*len(x) + j)
				}
			}
		}
		return out
	}
	for _, signed := range []bool{false, true} {
		for r := 2; r <= len(a[0]); r++ {
			for l := 0; l < r-1; l++ {
				var rep uint64
				seen := make(map[string]bool)
				for i, row := range a {
					name := key(row[l:r], signed)
					if !seen[name] {
						seen[name] = true
						rep |= uint64(255) << (i * len(x))
					}
				}
				parent := mask(l, r)
				for j := l + 1; j < r; j++ {
					var gates uint64
					for i, row := range a {
						left, _ := part(row, x[0], l, j)
						right, _ := part(row, x[0], j, r)
						if left && right {
							gates |= uint64(255) << (i * len(x))
						}
					}
					left, right := mask(l, j), mask(j, r)
					u := bits.OnesCount64(gates&rep&left) + bits.OnesCount64(gates&rep&right)
					c := bits.OnesCount64(gates & rep & parent)
					// No structural gate mask is used in the intersection terms.
					both := u + bits.OnesCount64(rep&left&right)
					viaLeft := 2*u - c - bits.OnesCount64((rep&left)&^parent)
					viaRight := 2*u - c - bits.OnesCount64((rep&right)&^parent)
					want := split(a, x, l, j, r, signed).trueCost
					if both != want || viaLeft != want || viaRight != want {
						t.Fatalf("cut %d/%d/%d signed=%t: got %d,%d,%d want %d",
							l, j, r, signed, both, viaLeft, viaRight, want)
					}
				}
			}
		}
	}
}

func coverDiagonal(i, j, n int) bool {
	return j-i >= 2 && j-i < n-1
}

// A page contains n-3 pairwise noncrossing diagonals, so is exactly a
// triangulation, i.e. an ordered binary tree. Polygon sides are free.
func TestCoverPages(t *testing.T) {
	for n := 3; n <= 64; n++ {
		pages := n / 2
		if n <= 4 {
			pages = 0
		} else if n == 6 {
			pages = 2
		}
		if n > 3 {
			need := n*(n-3)/2 - n/2
			if lower := (need + n - 4) / (n - 3); pages != lower {
				t.Fatalf("n=%d: pages=%d counting bound=%d", n, pages, lower)
			}
		}
		have := make([]bool, n*n)
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				have[i*n+j] = !coverDiagonal(i, j, n)
			}
		}
		for a := 0; a < pages; a++ {
			var diag [][2]int
			for i := 0; i < n; i++ {
				for j := i + 1; j < n; j++ {
					if !coverDiagonal(i, j, n) {
						continue
					}
					v := (i + j) % n
					take := v == 2*a || v == 2*a+1
					if n == 6 {
						take = i%2 == a && j%2 == a
					}
					if !take {
						continue
					}
					for _, e := range diag {
						if e[0] < i && i < e[1] && e[1] < j {
							t.Fatalf("n=%d page=%d crossing %v and %d,%d", n, a, e, i, j)
						}
					}
					have[i*n+j] = true
					diag = append(diag, [2]int{i, j})
				}
			}
			if len(diag) != n-3 {
				t.Fatalf("n=%d page=%d diagonals=%d", n, a, len(diag))
			}
		}
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				for k := j + 1; k < n; k++ {
					if bit(have[i*n+j])+bit(have[i*n+k])+bit(have[j*n+k]) < 2 {
						t.Fatalf("n=%d uncovered %d,%d,%d", n, i, j, k)
					}
				}
			}
		}
	}
}

// Each three-sample block makes every selected pair equal once.
// In the constant version all three equalities coincide. Otherwise
// they occur in different samples. The retained pair has the same
// three equality bits in both cases. Other positions are private.
func coverGadget(n int, tri [3]int, retained int, together bool) [3][]int {
	var x [3][]int
	for lane := range x {
		v := make([]int, n)
		for i := range v {
			v[i] = 3 + i
		}
		for i, at := range tri {
			if together {
				v[at] = i
				if lane == 0 {
					v[at] = 0
				}
			} else {
				// The positions other than the designated singleton agree.
				v[at] = bit(i == (retained+lane)%3)
			}
		}
		x[lane] = v
	}
	return x
}

func coverMask(g [3][]int, i, j int) int {
	return bit(g[0][i] != g[0][j]) | bit(g[1][i] != g[1][j])<<1 | bit(g[2][i] != g[2][j])<<2
}

func coverBill(g [3][]int, i, j, k int) int {
	u, v := coverMask(g, i, j), coverMask(g, j, k)
	return bits.OnesCount(uint(u)) + bits.OnesCount(uint(v)) + bits.OnesCount(uint(u&v))
}

func TestCoverMaskAmbiguity(t *testing.T) {
	const n = 7
	var triangles [][3]int
	for r := 2; r < n; r++ {
		for j := 1; j < r; j++ {
			for l := 0; l < j; l++ {
				triangles = append(triangles, [3]int{l, j, r})
			}
		}
	}
	base := make([]int, len(triangles))
	for _, target := range triangles {
		fixed := coverGadget(n, target, 0, true)
		separate := coverGadget(n, target, 0, false)
		for h, q := range triangles {
			base[h] += coverBill(fixed, q[0], q[1], q[2]) + coverBill(separate, q[0], q[1], q[2])
		}
		for s, at := range target {
			a, b := target[(s+1)%3], target[(s+2)%3]
			if !coverDiagonal(min(a, at), max(a, at), n) || !coverDiagonal(min(b, at), max(b, at), n) {
				continue
			}
			// The unchanged edge is a--b. Lowering the price changes
			// the fixed block, raising it changes the separate block.
			lower := coverGadget(n, target, s, false)
			higher := coverGadget(n, target, 0, true)
			for lane := range higher {
				higher[lane] = fixed[(lane+3-s)%3]
			}
			for i := 0; i < n; i++ {
				for j := i + 1; j < n; j++ {
					hidden := i == at && (j == a || j == b) || j == at && (i == a || i == b)
					for _, pair := range [][2][3][]int{{fixed, lower}, {separate, higher}} {
						u, v := coverMask(pair[0], i, j), coverMask(pair[1], i, j)
						if bits.OnesCount(uint(u)) != bits.OnesCount(uint(v)) || !hidden && u != v {
							t.Fatalf("target=%v singleton=%d mask %d,%d changed", target, s, i, j)
						}
					}
				}
			}
			for _, q := range triangles {
				i, j, k := q[0], q[1], q[2]
				if coverBill(fixed, i, j, k)-coverBill(lower, i, j, k) != bit(q == target) ||
					coverBill(higher, i, j, k)-coverBill(separate, i, j, k) != bit(q == target) {
					t.Fatalf("target=%v unexpected change at %v", target, q)
				}
			}
		}
	}
	for _, cost := range base {
		if cost != 18*len(triangles)-8*(n-2)+1 {
			t.Fatal("unequal base prices", base)
		}
	}
}

// A second oracle sees no masks but does see the TrainRuns counters.
// Generate prefixes, not matrix products. The only left row consists
// of ones, and x[j] is the ordinary difference of adjacent prefixes.
const (
	coverBlocks = 5
	coverStride = 18
	coverD      = coverBlocks * coverStride
	coverP      = 81 // two base variables, two binary-code variables, all ternary
	coverCopies = 3*coverStride*coverP + 1
)

type coverStats struct{ pairs, triples, binary, outlier int }

type coverCell struct {
	left, right, result, seen, tail int
	real                            int
}

func coverPrefixes(target [3]int, lane int) []int {
	p := make([]int, coverD+1)
	if lane == coverP {
		for j := range p {
			if j%coverStride != 0 {
				p[j] = j
			}
		}
		return p
	}
	for j := range p {
		if j%coverStride != 0 {
			p[j] = (j%coverStride + 2) % 4
		}
	}
	a, b, g, h := lane%3, lane/3%3, lane/9%3, lane/27%3
	code := 0
	for i := 1; i <= coverBlocks; i++ {
		var v int
		switch i {
		case target[0]:
			v = a
		case target[1]:
			v = a + b
		case target[2]:
			v = a - b + 4
		default:
			code++
			v = a + (code&1)*g + ((code>>1)&1)*h
		}
		p[i*coverStride] = v % 3
	}
	return p
}

// Longest suffix with at most two values, or with at most three
// provided that one occurs just once. Every run here is a singleton.
func coverWindow(p []int, r int, allowThird bool) int {
	var count [coverD + 1]int
	var distinct, single int
	for i := r; i >= 0; i-- {
		x := p[i]
		count[x]++
		switch count[x] {
		case 1:
			distinct++
			single++
		case 2:
			single--
		}
		if distinct > 2 && !(allowThird && distinct == 3 && single != 0) {
			return i + 1
		}
	}
	return 0
}

func coverIndex(l, j, r int) int {
	return r*(r-1)*(r-2)/6 + j*(j-1)/2 + l
}

func coverTarget(q [3]int) int {
	return coverIndex(q[0]*coverStride, q[1]*coverStride, q[2]*coverStride)
}

// The last prior occurrence outside the window is already paid by
// the gap scan. Extra pairs of gaps and earlier runs are in bijection
// with equal triples whose left index is strictly before that site.
// The wide window also charges each three-distinct inner triple.
func coverTable(t *testing.T, target [3]int) ([]coverCell, []coverStats) {
	t.Helper()
	all := make([]coverCell, (coverD-1)*coverD*(coverD+1)/6)
	perLane := make([]coverStats, coverP+1)
	for lane := range perLane {
		p := coverPrefixes(target, lane)
		s := &perLane[lane]
		weight := 1
		if lane == coverP {
			weight = coverCopies
		}
		for i := 1; i <= coverD; i++ {
			if p[i] == p[i-1] {
				t.Fatalf("zero input at lane %d site %d", lane, i)
			}
		}
		var earlier [coverD]int
		for r := 2; r <= coverD; r++ {
			inner, wide := coverWindow(p, r, false), coverWindow(p, r, true)
			lastInner, lastWide := -1, -1
			for i := 0; i < r; i++ {
				if p[i] == p[r] {
					s.pairs += 2
					if i < inner {
						lastInner = i
					}
					if i < wide {
						lastWide = i
					}
				}
			}
			for j := 1; j < r; j++ {
				// Eligible earlier runs are strictly before both
				// the cut and the start of the binary suffix.
				n := 0
				for i := 0; i < min(j, inner); i++ {
					if p[i] == p[r] {
						earlier[n] = i
						n++
					}
				}
				for l := 0; l < j; l++ {
					x, y, z := p[l], p[j], p[r]
					if x == y && y == z {
						s.triples++
						s.binary += bit(l < lastInner)
						s.outlier += bit(l < lastWide)
					}
					if l >= wide && x != y && x != z && y != z {
						s.outlier++
					}
					left, right := bit(x != y), bit(y != z)
					cancel := bit(x == z && y != z)
					var seen, tail int
					if l >= inner {
						seen = cancel
					} else if right != 0 && n != 0 {
						if l == earlier[n-1] || n == 2 && l == earlier[0] {
							seen = 1
						} else if n > 2 && earlier[0] <= l && l <= earlier[n-2] {
							tail = 1
						}
					}
					if seen > cancel || cancel > seen+tail {
						t.Fatalf("bad local cover %d/%d/%d lane %d", l, j, r, lane)
					}
					q := &all[coverIndex(l, j, r)]
					q.left += weight * left
					q.right += weight * right
					q.result += weight * bit(x != z)
					q.real += weight * (left + right + left*right)
					q.seen += weight * seen
					q.tail += weight * tail
				}
			}
		}
	}
	return all, perLane
}

// Return the exact optimum, the optimum excluding the designated
// split, and the two independent optima with local price bounds.
func coverOptima(t *testing.T, q []coverCell, forbidden, samples int) [4]int {
	t.Helper()
	const inf = 1 << 27
	var f [coverD + 1][coverD + 1][4]int
	for r := 2; r <= coverD; r++ {
		for l := r - 2; l >= 0; l-- {
			f[l][r] = [4]int{inf, inf, inf, inf}
			for j := l + 1; j < r; j++ {
				id := coverIndex(l, j, r)
				e := q[id]
				u, c := e.left+e.right, e.result
				low := max(0, e.left-c, e.right-c, e.seen)
				high := min(e.left, e.right, (u-c)/2, samples-c, e.seen+e.tail)
				prices := [4]int{e.real, e.real, 2*u - c - high, 2*u - c - low}
				if prices[2] > e.real || e.real > prices[3] {
					t.Fatalf("bad split bounds at %d/%d/%d", l, j, r)
				}
				for k, w := range prices {
					if k == 1 && id == forbidden {
						continue
					}
					f[l][r][k] = min(f[l][r][k], f[l][j][k]+f[j][r][k]+w)
				}
			}
		}
	}
	return f[0][coverD]
}

func TestCoverPriceOracle(t *testing.T) {
	u, v := [3]int{1, 2, 3}, [3]int{1, 2, 4}
	a, x := coverTable(t, u)
	b, y := coverTable(t, v)
	first, second := coverTarget(u), coverTarget(v)
	var total coverStats
	for i, h := range x {
		if h != y[i] {
			t.Fatalf("lane %d has unequal costs %+v %+v", i, h, y[i])
		}
		w := 1
		if i == coverP {
			w = coverCopies
		}
		total.pairs += w * h.pairs
		total.triples += w * h.triples
		total.binary += w * h.binary
		total.outlier += w * h.outlier
	}
	if total != (coverStats{292440, 651431, 650864, 1048393}) {
		t.Fatal("run counts", total)
	}
	for i := range a {
		left, right := a[i], b[i]
		if i == first {
			left.real += coverP / 9
		}
		if i == second {
			right.real += coverP / 9
		}
		if left != right {
			t.Fatalf("cut %d: %+v vs %+v", i, a[i], b[i])
		}
	}
	if len(a) != 121485 || a[first].real != 135 || a[second].real != 144 {
		t.Fatal("unexpected designated costs", len(a), a[first], a[second])
	}
	want := [4]int{1132257, 1132266, 1132167, 1132338}
	if got := coverOptima(t, a, first, coverP+coverCopies); got != want {
		t.Fatal("first optima", got)
	}
	if got := coverOptima(t, b, second, coverP+coverCopies); got != want {
		t.Fatal("second optima", got)
	}
	// Concatenate two independent groups of examples. Repeating the
	// same target twice and using two incompatible targets have the
	// same initial statistics but different optimal numerical costs.
	for _, same := range []bool{true, false} {
		q := make([]coverCell, len(a))
		for i, u := range a {
			v := b[i]
			if same {
				v = u
			}
			q[i] = coverCell{
				left: u.left + v.left, right: u.right + v.right, result: u.result + v.result,
				seen: u.seen + v.seen, tail: u.tail + v.tail, real: u.real + v.real,
			}
		}
		value := coverOptima(t, q, -1, 2*(coverP+coverCopies))[0]
		if value != 2*want[0]+bit(!same)*(coverP/9) {
			t.Fatalf("same=%t optimum=%d", same, value)
		}
	}
	t.Logf("%d splits, per-sample run counts agree, only %d and %d change, optima %v",
		len(a), first, second, want)
}
