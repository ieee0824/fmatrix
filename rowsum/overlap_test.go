package rowsum

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Compute the rank independently by binary Gaussian elimination.
// Check the forbidden induced pattern by trying each central row.
func squareRank4(rows []int) (rank int, domino bool) {
	var basis [16]uint16
	for i, r := range rows {
		for j, s := range rows {
			x := r & s
			if bits.OnesCount(uint(x)) < 2 {
				continue
			}
			if i != j {
				for h, t := range rows {
					y := r & t
					if h != i && h != j && x&y != 0 && x&^y != 0 && y&^x != 0 {
						domino = true
					}
				}
			}
			if i >= j {
				continue
			}
			for a := x; a != 0; a &= a - 1 {
				for b := a & (a - 1); b != 0; b &= b - 1 {
					p := uint16(a&-a | b&-b)
					v := p<<(4*i) | p<<(4*j)
					for v != 0 {
						k := bits.Len16(v) - 1
						if basis[k] == 0 {
							basis[k] = v
							rank++
							break
						}
						v ^= basis[k]
					}
				}
			}
		}
	}
	return
}

func TestRankAndIntersections(t *testing.T) {
	o := allFour()
	var gap [10]int
	var built, matched, certified int
	for v := range 1 << 16 {
		rows := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		want := o.cost(rows)
		direct := 0
		for _, r := range rows {
			direct += max(0, bits.OnesCount(uint(r))-1)
		}
		rank, domino := squareRank4(rows)
		diff := rank - (direct - want)
		if diff < 0 || (diff > 0) != domino {
			t.Fatalf("%v D=%d R=%d S=%d domino=%t", rows, want, rank, direct-want, domino)
		}
		gap[diff]++
		a := fromMasks(rows, 4)
		l, r, rev, _, ok := adjacent(a, 1000)
		if !ok {
			t.Fatal("wedge budget")
		}
		if rev {
			rows = []int{0, 0, 0, 0}
			for _, e := range a.edges {
				rows[e.col] |= 1 << e.row
			}
			want = o.cost(rows)
		}
		c, lam := sweep(l, r)
		checkCircuit(t, c, 4, rows, want)
		if lam == domino || lam && (len(c.sums) != want || c.lower != want) {
			t.Fatal(v, rows, lam, domino, c, want)
		}
		if len(c.sums) == want {
			built++
		}
		if c.lower == want {
			matched++
		}
		if len(c.sums) == c.lower {
			certified++
		}
	}
	t.Logf("rank gaps %v, optimal plans %d, tight lower %d, certified %d", gap, built, matched, certified)
}

// An independent subset partition DP for the sorted-capacity relaxation.
func TestBlockBound(t *testing.T) {
	var count int
	for d := 1; d <= 7; d++ {
		row := make([]int, d)
		for i := range row {
			row[i] = i
		}
		sizes := make([]int, d)
		hist := make([]int, d+1)
		dp := make([]int, 1<<d)
		var visit func(int, int)
		visit = func(i, lo int) {
			if i < d {
				for h := lo; h <= d; h++ {
					sizes[i] = h
					visit(i+1, h)
				}
				return
			}
			for set := 1; set < len(dp); set++ {
				dp[set] = d
				for x := set; x > 0; x = (x - 1) & set {
					if bits.OnesCount(uint(x)) <= sizes[bits.TrailingZeros(uint(x))] {
						dp[set] = min(dp[set], 1+dp[set^x])
					}
				}
			}
			if got := blockBound(row, sizes, hist); got != dp[len(dp)-1]-1 {
				t.Fatal(sizes, got, dp[len(dp)-1]-1)
			}
			count++
		}
		visit(0, 1)
	}
	t.Log("histograms checked", count)
}

func TestSweepOrderAndBudget(t *testing.T) {
	rng := rand.New(rand.NewPCG(85, 20261229))
	dp := make(requirements)
	for trial := 0; trial < 1200; trial++ {
		rows := make([]int, 1+rng.IntN(15))
		var targets uint32
		active, mask := 0, 0
		for i := range rows {
			rows[i] = rng.IntN(32)
			if rows[i] != 0 {
				active++
			}
			mask |= rows[i]
			targets |= need(rows[i])
		}
		a := fromMasks(rows, 5)
		rng.Shuffle(len(a.edges), func(i, j int) { a.edges[i], a.edges[j] = a.edges[j], a.edges[i] })
		l, r, rev, w, ok := adjacent(a, 1<<20)
		if !ok {
			t.Fatal("expected scan")
		}
		if _, _, _, _, ok := adjacent(a, w-1); ok {
			t.Fatal("over budget")
		}
		k := 5
		want := dp.cost(targets)
		if rev {
			k = len(rows)
			rows = make([]int, 5)
			for _, e := range a.edges {
				rows[e.col] |= 1 << e.row
			}
			want += active - bits.OnesCount(uint(mask))
		}
		for i := range rows {
			if !slices.IsSorted(l.at(i)) {
				t.Fatal("unordered view")
			}
		}
		c, lam := sweep(l, r)
		checkCircuit(t, c, k, rows, want)
		if lam && (len(c.sums) != want || c.lower != want) {
			t.Fatal(rows, c, want)
		}
	}
}
