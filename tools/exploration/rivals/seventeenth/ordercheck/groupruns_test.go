package main

import (
	"math/bits"
	"os"
	"sort"
	"testing"
)

// The three checks use different descriptions of an admissible table:
// arbitrary cuts + four orientations of difference words (wordcover_test.go),
// explicit coefficient vectors, and a relaxation by group/strip incidence.
func grLengths(n, a int) []int {
	g := n - 2*a + 2
	out := make([]int, g+1) // groups start at 1
	out[1] = coverChoose(2*a-1, a)
	for i := 2; i <= g; i++ {
		out[i] = coverChoose(2*a+i-3, a-1)
	}
	return out
}

func grFormula(n, a, r int) (words, tail int) {
	length := grLengths(n, a)
	g := len(length) - 1
	h := g - r + 1
	if r < 1 || r > g || (a != 2 && a != 3) {
		panic("group run formula outside its domain")
	}
	prefix := make([]int, g+1)
	for i := 1; i <= g; i++ {
		prefix[i] = prefix[i-1] + length[i]
	}
	words = length[g] + prefix[h-1]
	if a == 3 {
		for t := 1; t < g; t++ {
			j, s := g-t, h+t*(t+1)/2
			if s > j {
				break
			}
			if v := length[j] + t + prefix[s-1]; v < words {
				words, tail = v, t
			}
		}
	}
	return
}

func TestGroupRunsAnyCuts(t *testing.T) {
	dp := make([]int, 32<<8)
	full := os.Getenv("FMATRIX_ORDER") == "full"
	count, partitions := 0, 0
	for _, a := range []int{2, 3} {
		limit := 8
		if a == 2 && !full {
			limit = 7
		}
		for n := 2 * a; n <= limit; n++ {
			d := coverDifferences(n, a)
			for r := 1; r <= n-2*a+2; r++ {
				got, checks, _ := coverAnyCuts(d, r, dp)
				want, _ := grFormula(n, a, r)
				if got != want || checks != coverChoose(len(d[0]), r-1) {
					t.Fatalf("arbitrary cuts n=%d a=%d r=%d: got %d want %d, partitions %d", n, a, r, got, want, checks)
				}
				count++
				partitions += checks
			}
		}
	}
	t.Log("arbitrary cuts: cases, partitions", count, partitions)
}

// Store a sum as an actual vector, not an OR of bit masks. A constant
// carried over a table extension may hit a live bit, even twice.
type grVector [64]int8

func grValue(terms ...uint64) (out grVector) {
	for _, mask := range terms {
		for mask != 0 {
			out[bits.TrailingZeros64(mask)]++
			mask &= mask - 1
		}
	}
	return
}

// Increasing colex masks without scanning all 2^n addresses.
func grMasks(n, a int) []uint64 {
	if n < a || n >= 64 || a < 1 {
		panic("bad group mask width")
	}
	out := make([]uint64, 0, coverChoose(n, a))
	for x := uint64(1)<<a - 1; x < uint64(1)<<n; {
		out = append(out, x)
		low := x & -x
		up := x + low
		x = up | (((x ^ up) >> 2) / low)
	}
	return out
}

type grRead struct {
	start, length int
	reverse       bool // descending addresses and subtraction
}

func grVerify(t *testing.T, n, a int, table []grVector, plan []grRead) {
	t.Helper()
	rows := grMasks(n, a)
	pos := 0
	for run, op := range plan {
		if op.length < 1 || op.start < 0 || op.start+op.length > len(table) || pos+op.length > len(rows) {
			t.Fatalf("n=%d a=%d run %d: invalid read %+v at row %d, table %d", n, a, run, op, pos, len(table))
		}
		var constant grVector
		for offset := 0; offset < op.length; offset++ {
			addr, sign := op.start+offset, int8(1)
			if op.reverse {
				addr, sign = op.start+op.length-1-offset, -1
			}
			x := grValue(rows[pos])
			for i := range x {
				x[i] -= sign * table[addr][i]
			}
			if offset == 0 {
				constant = x
			} else if x != constant {
				t.Fatalf("n=%d a=%d run %d row %d address %d: changed constant %v, want %v", n, a, run, pos, addr, x, constant)
			}
			pos++
		}
	}
	if pos != len(rows) || pos != coverChoose(n, a) {
		t.Fatalf("n=%d a=%d: produced %d of %d rows", n, a, pos, len(rows))
	}
}

func grBuildThree(n, r, tail int) ([]grVector, []grRead) {
	g := n - 4
	j, s := g-tail, g-r+1+tail*(tail+1)/2
	if j < 2 || s > j {
		panic("bad layer split")
	}
	var table []grVector
	var plan []grRead
	var anchor uint64
	if s > 1 {
		for _, x := range grMasks(s+3, 3) {
			table = append(table, grValue(x))
		}
		anchor = uint64(1) << (s + 3)
	}
	start := len(table)
	pairs := grMasks(j+3, 2)
	for _, x := range pairs {
		table = append(table, grValue(x, anchor))
	}
	singles := len(table) - (j + 2)
	for i := j + 2; i < g+2; i++ {
		table = append(table, grValue(uint64(1)<<i, uint64(1)<<(j+2), anchor))
	}
	if s == 1 {
		plan = append(plan, grRead{0, 10, true})
	} else {
		plan = append(plan, grRead{0, start + coverChoose(s+3, 2), false})
	}
	for i := s + 1; i <= g; i++ {
		plan = append(plan, grRead{start, coverChoose(min(i, j)+3, 2), false})
		for p := j + 1; p <= i; p++ {
			plan = append(plan, grRead{singles, p + 2, false})
		}
	}
	return table, plan
}

// Independently optimize a relaxation of all the incidence graphs.
// price[i][d] bounds the capacity touched by group i, where d counts
// its excess parallel edges. There must be at least h+sum(d) distinct
// components. Pay for one group per component, including a group of
// largest price. Forget all other restrictions on who can share a strip.
//
// For a fixed upper price M, dp[b][k] minimizes the sum paid with
// balance = (#paid - sum(d)) = k-g and b saying that some paid group
// has price M. No assumption about which groups are cut or paid is made.
func grLower(price [][]int) []int {
	g := len(price) - 1
	const inf = 1 << 29
	values := make(map[int]bool)
	for i := 1; i <= g; i++ {
		for _, v := range price[i] {
			values[v] = true
		}
	}
	ans := make([]int, g+1)
	for h := 1; h <= g; h++ {
		ans[h] = inf
	}
	prev, next := make([][2]int, 2*g+1), make([][2]int, 2*g+1)
	for cap := range values {
		for k := range prev {
			prev[k] = [2]int{inf, inf}
		}
		prev[g][0] = 0
		for i := 1; i <= g; i++ {
			for k := range next {
				next[k] = [2]int{inf, inf}
			}
			for d, w := range price[i] {
				if w > cap {
					continue
				}
				for k := i + d; k < g+i; k++ {
					// Even if all remaining groups pay, balance
					// below 1-(g-i) cannot meet any h >= 1.
					for b, v := range prev[k] {
						if v == inf {
							continue
						}
						if k-d > i {
							next[k-d][b] = min(next[k-d][b], v)
						}
						mark := b
						if w == cap {
							mark = 1
						}
						next[k-d+1][mark] = min(next[k-d+1][mark], v+w)
					}
				}
			}
			prev, next = next, prev
		}
		best := inf
		for h := g; h >= 1; h-- {
			best = min(best, prev[g+h][1])
			ans[h] = min(ans[h], best)
		}
	}
	return ans
}

// A weight-three group is a weight-two layer, possibly reversed and
// complemented. With d excess visits, its one-use borders give the
// weight-two lower bound for d+1 reads, even with multiple strips.
// In the last case d+1=width-2 the empty sum matters.
func grThreePrices(n int) [][]int {
	g := n - 4
	p := make([][]int, g+1)
	for i := 1; i <= g; i++ {
		width := max(i+3, 5)
		for d := 0; d < g; d++ {
			v := (coverChoose(width, 2) + d) / (d + 1)
			if d+1 <= width-2 {
				v = width - 1
				for u := 1; u <= width-3-d; u++ {
					v += max(u+1, 3)
				}
			}
			p[i] = append(p[i], v)
		}
	}
	return p
}

func TestGroupRunsThree(t *testing.T) {
	// n=14 and n=30 exercise two different nonzero tail choices.
	widths := []int{6, 7, 8, 9, 10, 12, 13, 14, 16, 18, 22, 30}
	seen := make(map[int]bool)
	total := 0
	for _, n := range widths {
		g := n - 4
		lower := grLower(grThreePrices(n))
		for r := 1; r <= g; r++ {
			want, tail := grFormula(n, 3, r)
			h := g - r + 1
			if lower[h] != want {
				t.Fatalf("weight three n=%d r=%d: relaxation %d formula %d tail %d", n, r, lower[h], want, tail)
			}
			table, plan := grBuildThree(n, r, tail)
			if len(table) != want || len(plan) != r {
				t.Fatalf("weight three n=%d r=%d: plan has %d words and %d reads, want %d and %d", n, r, len(table), len(plan), want, r)
			}
			grVerify(t, n, 3, table, plan)
			seen[tail] = true
			total++
		}
	}
	for i := 0; i <= 2; i++ {
		if !seen[i] {
			t.Fatalf("tail width %d not exercised", i)
		}
	}
	t.Log("weight three: formula, lower bound, direct reconstruction", total)
}

// Derive upper bounds for pairwise overlaps independently by scanning
// all repeated substrings in the actual layer, in both directions.
// Any overlap longer than "second" needs the unique pair of fragments
// occupying more than half of their respective high-bit classes. This
// rules out a second large overlap even if it shares just one fragment.
func grOverlapBounds(t *testing.T, width int) (first, second int) {
	t.Helper()
	// For weight 3, the only possible large overlaps must put the
	// highest two bits at 01 and 10. Verify the bound on actual words.
	second = coverChoose(width-3, 2)
	if width == 7 {
		// The one-large-pair bound is only used for width >= 8.
		second = coverChoose(width-2, 2)
	}
	type letter struct{ in, out uint64 }
	rows := grMasks(width, 3)
	diff := make([]letter, len(rows)-1)
	for i := range diff {
		diff[i] = letter{rows[i+1] &^ rows[i], rows[i] &^ rows[i+1]}
	}
	// For two disjoint occurrences [i,i+k),[j,j+k), match forward
	// from i,j or forward from i and backwards ending at j+k-1.
	// Rolling diagonals give every candidate in quadratic time.
	prev := make([]int, len(rows)+1)
	now := make([]int, len(rows)+1)
	for i := len(rows) - 1; i >= 0; i-- {
		for j := i + 1; j < len(rows); j++ {
			now[j] = 1
			if j+1 < len(rows) && diff[i] == diff[j] {
				now[j] += prev[j+1]
			}
			k := min(now[j], j-i)
			first = max(first, k)
			if k > second {
				top := width - 2
				if width < 8 || rows[i]>>top != 1 || rows[i+k-1]>>top != 1 ||
					rows[j]>>top != 2 || rows[j+k-1]>>top != 2 {
					t.Fatalf("unclassified overlap width=%d i=%d j=%d length=%d", width, i, j, k)
				}
			}
		}
		prev, now = now, prev
	}
	clear(prev)
	for i := len(rows) - 1; i >= 0; i-- {
		for end := i; end < len(rows); end++ {
			now[end] = 1
			if end > i+1 && diff[i] == diff[end-1] {
				now[end] += prev[end-1]
			}
			if k := min(now[end], (end-i+1)/2); k > second {
				t.Fatalf("unexpected reversed overlap width=%d i=%d end=%d length=%d", width, i, end, k)
			}
		}
		prev, now = now, prev
	}
	if first != coverChoose(width-2, 2) || 2*second < first {
		t.Fatalf("large overlap threshold width=%d first=%d second=%d", width, first, second)
	}
	return
}

// The first s groups share the start of the table. Group j has its
// full triple layer in the table. For the remaining groups, append
// just enough to extend its suffix of pairs to the largest pair layer.
func grBuildFour(n, s, j int) ([]grVector, []grRead) {
	var table []grVector
	var anchor uint64
	if s > 1 {
		for _, x := range grMasks(s+5, 4) {
			table = append(table, grValue(x))
		}
		anchor = uint64(1) << (s + 5)
	}
	xStart := len(table)
	width := j + 5
	for _, x := range grMasks(width, 3) {
		table = append(table, grValue(x, anchor))
	}
	overlap := coverChoose(width-1, 2)
	zStart := len(table) - overlap
	for _, x := range grMasks(n-2, 2)[overlap:] {
		table = append(table, grValue(x, anchor, 1<<(width-1)))
	}
	plan := []grRead{{0, coverChoose(s+6, 4), false}}
	if s == 1 {
		plan[0] = grRead{0, 35, true}
	}
	for high := s + 6; high < n; high++ {
		plan = append(plan, grRead{xStart, coverChoose(min(high, width), 3), false})
		for extra := width; extra < high; extra++ {
			plan = append(plan, grRead{zStart, coverChoose(extra, 2), false})
		}
	}
	return table, plan
}

func TestGroupRunsFour1132(t *testing.T) {
	var first, second [22]int
	for width := 7; width <= 21; width++ {
		first[width], second[width] = grOverlapBounds(t, width)
	}
	cases := 0
	for n := 8; n <= 22; n++ {
		g := n - 6
		length := grLengths(n, 4)
		p := make([][]int, g+1)
		for i := 1; i <= g; i++ {
			width := max(7, i+5)
			for d := 0; d < g; d++ {
				v := length[i]
				if d > 0 {
					v -= first[width] + (d-1)*second[width]
				}
				p[i] = append(p[i], max(v, (length[i]+d)/(d+1)))
			}
			if !sort.IsSorted(sort.Reverse(sort.IntSlice(p[i]))) {
				t.Fatal("nonmonotone overlap prices", i, p[i])
			}
		}
		lower := grLower(p)
		if n == 22 {
			if lower[1] != 1132 || coverChoose(n, 4) != 7315 {
				t.Fatalf("22 choose 4, 16 intervals: lower %d, want 1132", lower[1])
			}
			t.Log("22 choose 4: 7315 rows, words for 16 down to 1 reads", lower[1:])
		}
		for h := 1; h <= g; h++ {
			r := g - h + 1
			want, s, j := coverChoose(n, 4)+1, 0, 0
			for tail := 0; tail <= 2; tail++ {
				prefix, base := h+tail*(tail+1)/2, g-tail
				if prefix > base {
					break
				}
				cost := length[base] + coverChoose(n-2, 2) - coverChoose(n-2-tail, 2)
				for i := 1; i < prefix; i++ {
					cost += length[i]
				}
				if cost < want {
					want, s, j = cost, prefix, base
				}
			}
			table, plan := grBuildFour(n, s, j)
			if lower[h] != want || len(table) != want || len(plan) != r {
				t.Fatalf("%d choose 4, r=%d: lower %d table %d reads %d, want %d words", n, r, lower[h], len(table), len(plan), want)
			}
			grVerify(t, n, 4, table, plan)
			cases++
		}
	}
	t.Log("weight four: optimal reconstructions", cases)
}

// For larger widths, the inner component count gives a stronger price
// than reusing the second-largest intersection for every extra visit.
// Try the possible number of inner components, discounting at most
// width-3 words per cycle. No optimal tail length is used here.
func grNestedPrices(n int) [][]int {
	g := n - 6
	out := make([][]int, g+1)
	for i := 1; i <= g; i++ {
		w := max(7, i+5)
		inner := grLengths(w, 3)
		last := len(inner) - 1
		for d := 0; d < g; d++ {
			v := (coverChoose(w, 3) + d) / (d + 1)
			if h := last - d; h > 0 {
				best, small := coverChoose(w, 3), 0
				for count := 1; count <= last; count++ {
					if count >= h {
						best = min(best, inner[last]+small-(count-h)*(w-3))
					}
					small += inner[count]
					if count == h {
						v = max(v, small)
					}
				}
				v = max(v, best)
			}
			out[i] = append(out[i], v)
		}
	}
	return out
}

// The threshold version of the incidence bound. This is separate from
// grLower's optimization over individual choices of paid groups.
func grThreshold(price [][]int, h int) int {
	g := len(price) - 1
	best := 1 << 29
	for _, levels := range price[1:] {
	nextLevel:
		for _, cap := range levels {
			extra := h - 1
			minima := make([]int, 0, g)
			for _, row := range price[1:] {
				d := 0
				for d < len(row) && row[d] > cap {
					d++
				}
				extra += d
				if d == len(row) || extra >= g {
					continue nextLevel
				}
				minima = append(minima, row[d])
			}
			sort.Ints(minima)
			cost := cap
			for _, v := range minima[:extra] {
				cost += v
			}
			best = min(best, cost)
		}
	}
	return best
}

func TestGroupRunsFourTail(t *testing.T) {
	// Both sides of the first strict improvements at t=3 and t=4.
	// Compare capacities without generating large target matrices.
	for _, test := range []struct{ n, tail int }{{32, 2}, {33, 3}, {57, 3}, {58, 4}} {
		n := test.n
		g := n - 6
		length := grLengths(n, 4)
		p := grNestedPrices(n)
		for h := 1; h <= g; h++ {
			want, chosen := coverChoose(n, 4)+1, -1
			for tail := 0; tail < g; tail++ {
				base, k := g-tail, h+tail*(tail+1)/2
				if k > base {
					break
				}
				cost := length[base] + coverChoose(n-2, 2) - coverChoose(n-tail-2, 2)
				for i := 1; i < k; i++ {
					cost += length[i]
				}
				if cost < want {
					want, chosen = cost, tail
				}
			}
			if got := grThreshold(p, h); got != want || (h == 1 && chosen != test.tail) {
				t.Fatalf("n=%d h=%d lower %d want %d tail %d", n, h, got, want, chosen)
			}
			if h == 1 {
				k := 1 + chosen*(chosen+1)/2
				table, plan := grBuildFour(n, k, g-chosen)
				if len(table) != want || len(plan) != g {
					t.Fatalf("n=%d: table %d plan %d want %d and %d", n, len(table), len(plan), want, g)
				}
				if n <= 33 || os.Getenv("FMATRIX_ORDER") == "full" {
					grVerify(t, n, 4, table, plan)
				}
				t.Log("weight four: n, last groups, words", n, chosen, want)
			}
		}
	}
}
