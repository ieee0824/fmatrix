package factorgrid

import (
	"math/rand/v2"
	"testing"
)

// Check all axes across each cut and both transfer directions.
// The oracle permutes the input, materializes the stages and scans
// every path. The examined method never permutes the matrix.
func checkCuts(t *testing.T, a []int64, m, n int) (int, int) {
	t.Helper()
	l, err := Analyze(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := source(a, m, n)
	_, d := strip(v, l)
	e, r := transposeCore(d, l)
	cap := 1
	for _, g := range l.Axes {
		cap *= max(g.Rows, g.Cols)
	}
	left, right := frontierSpace(d, l, cap), frontierSpace(e, r, cap)
	look := frontierSpace(e, r, cap)
	back := frontierSpace(d, l, cap)
	c := newCrossing(cap)
	full := 1<<len(l.Axes) - 1
	checks, blocked := 0, 0
	for mask := range full {
		size := left.state(mask)
		if right.frontier(full^mask, true) != size {
			t.Fatal("different volumes")
		}
		step := 1
		for i := len(l.Axes) - 1; i >= 0; i-- {
			g := l.Axes[i]
			bit := 1 << i
			if mask&bit != 0 {
				step *= g.Rows
				continue
			}
			var seq []int
			for j := range l.Axes {
				if mask>>j&1 != 0 {
					seq = append(seq, j)
				}
			}
			pos := len(seq)
			seq = append(seq, i)
			for j := range l.Axes {
				if mask>>j&1 == 0 && i != j {
					seq = append(seq, j)
				}
			}
			other := permute(l, seq)
			_, u := strip(v, other)
			cost, _ := scanPrices(t, u, other)
			want := cost[pos]
			if want[1][0] == forbidden {
				blocked++
			}
			after := look.frontier(full^mask^bit, true)
			if back.state(mask|bit) != after {
				t.Fatal("successor volume")
			}
			c.atCut(left, right, look, i, size, step)
			forward := c.prices()
			c.atCut(look, back, left, i, after, step)
			reverse := c.prices().reversed()
			if forward != want || reverse != want {
				t.Fatal(l.Axes, mask, i, step, "forward", forward, "reverse", reverse, "want", want)
			}
			checks++
			step *= g.Cols
		}
	}
	return checks, blocked
}

func TestBothFrontiers(t *testing.T) {
	rng := rand.New(rand.NewPCG(222, 2))
	edges, failed := 0, 0
	for _, axes := range [][]Axis{
		{{2, 4}, {2, 4}, {4, 2}, {4, 2}},
		{{3, 5}, {3, 3}, {4, 3}},
		{{2, 2}, {3, 2}, {2, 3}, {3, 3}},
		{{3, 3}, {3, 3}, {3, 3}, {2, 2}},
	} {
		for range 8 {
			a, m, n := measuredGrid(rng, axes)
			k, h := checkCuts(t, a, m, n)
			edges += k
			failed += h
			a, m, n = planted(rng, axes, 3, 5)
			k, h = checkCuts(t, a, m, n)
			edges += k
			failed += h
		}
	}
	if failed == 0 {
		t.Fatal("no inadmissible transitions")
	}
	t.Log("cut/axis combinations including transpose", edges, "blocked reversals", failed)
}
