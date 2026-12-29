package mixedrank

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkCost(t *testing.T, a []uint16, d Shape, mode Mode, depth int) PriceReport {
	t.Helper()
	want := bruteSplit(a, d)
	cut, p, err := Optimize(a, d, Options{Mode: mode, Depth: depth}, 5)
	if err != nil {
		t.Fatal(err, d, a)
	}
	m, z, err := Compile(a, d, cut)
	if err != nil || p.Lower > want.cost || p.Cost < want.cost || p.Cost > p.StartCost || p.Cost > p.FullUpper ||
		p.ComponentLower > want.cost || p.Cost != z.Multiplies || p.Rank != z.Rank || p.Rounds > 5 || p.Improvements > p.Rounds || p.Lower < z.Lower {
		t.Fatal("wrong price", err, d, mode, cut, p, z, want, a)
	}
	checkField(t, m, d, a)
	return p
}

func TestCertificates(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 1021))
	dims := []Shape{{4, 4, 2, 2}, {3, 6, 1, 2}, {9, 9, 3, 3}, {6, 8, 2, 4}, {10, 6, 5, 2}, {4, 6, 2, 3}}
	exact, improved, raised, tangent := 0, 0, 0, 0
	for rep := range 950 {
		d := dims[rep%len(dims)]
		a := make([]uint16, d.Rows*d.Cols)
		width := []int{1, 2, 3, 13, Prime}[rep%5]
		for i := range a {
			a[i] = uint16(rng.IntN(width))
		}
		for _, m := range []Mode{Greedy, Exact, RowsOnly} {
			p := checkCost(t, a, d, m, 0)
			if p.Optimal() {
				exact++
			}
			if p.Cost < p.StartCost {
				improved++
			}
			if p.Rank > p.StartRank {
				raised++
			}
			tangent += p.Improvements
		}
	}
	t.Log("plans", 950*3, "proved", exact, "improved", improved, "raised rank", raised, "tangent steps", tangent)
}

func TestRankTwoPrices(t *testing.T) {
	for _, b := range []int{7, 9, 11, 15, 23, 31} {
		a := sumcases.MixedRankTwo(b)
		n := b * b
		d := Shape{n, n, b, b}
		split, p, err := Optimize(Project(a), d, Options{Mode: Greedy}, 3)
		want := 2 * n * (3*b - 4)
		if err != nil || p.Cost != want || p.ComponentLower != want || !p.Optimal() || !slices.Equal(split.ByRow, sumcases.RankTwoMask(b)) {
			t.Fatal(b, err, p, want)
		}
		q, s, err := CompileLifted(a, d, split)
		if err != nil || s.Multiplies != want || s.Fallbacks != 0 || !s.OptimalRank() {
			t.Fatal(b, s, err)
		}
		x, y := make([]int64, n), make([]int64, n)
		for j := range x {
			x[j] = int64(j%7 - 3)
		}
		if err := q.Mul(y, x, 1, make([]int64, q.WorkLen())); err != nil {
			t.Fatal(err)
		}
		for i, z := range y {
			var expect int64
			for j, v := range x {
				expect += v * a[i*n+j]
			}
			if z != expect {
				t.Fatal(i, z, expect)
			}
		}
		t.Log("b", b, "cost", p, "field witnesses", s.RankLower)
	}
}

func TestLocalMajorization(t *testing.T) {
	// No assumption that masks have balanced sizes. Include loops,
	// proportional columns, and arbitrary incongruous placements.
	rng := rand.New(rand.NewPCG(1022, 20261229))
	trials := 0
	for range 130 {
		d := Shape{4, 6, 2, 2}
		a := make([]uint16, d.Rows*d.Cols)
		for i := range a {
			a[i] = uint16(rng.IntN(3))
		}
		g, _ := field(a, d)
		for current := 0; current < 64; current++ {
			mask := make([]bool, 6)
			for i := range mask {
				mask[i] = current>>i&1 != 0
			}
			_, actual := scores(a, d, mask)
			curve := newTariff(6)
			for _, row := range []bool{true, false} {
				g.side(row).tangent(&curve, mask)
			}
			chosen, value := curve.solve()
			_, next := scores(a, d, chosen)
			if next > value || value > actual {
				t.Fatal("minimized", mask, chosen, actual, value, next)
			}
			fixed := newTariff(6)
			for _, row := range []bool{true, false} {
				g.side(row).tangent(&fixed, mask)
			}
			for i, row := range mask {
				fixed.fixed(!row, i, 100000)
			}
			_, same := fixed.solve()
			if same != actual {
				t.Fatal("not touching", actual, same)
			}
			trials++
		}
	}
	t.Log("tight upper bounds", trials)
}
