package residual

import (
	"math/rand/v2"
	"testing"
)

func interactionPair(step int, perturb bool) ([]float32, []float32, int) {
	// First coordinate in one word, cancelling terms in later words
	// when step is large. Remaining coordinates are all zero.
	k := 10*step + 1
	a, b := make([]float32, 2*k), make([]float32, 2*k)
	e, x, y, w := [2]float32{1, 1}, [2]float32{0, 1}, [2]float32{1, 0}, [2]float32{1, 2}
	i := 0
	add := func(left, right [2]float32) {
		a[i], a[k+i] = left[0], left[1]
		b[2*i], b[2*i+1] = right[0], right[1]
		i += step
	}
	for _, u := range [][2]float32{e, x, y} {
		for _, v := range [][2]float32{e, x, y} {
			add(u, v)
		}
	}
	add(e, w)
	add(w, e)
	if perturb {
		b[1] = 2
	}
	return a, b, k
}

func TestSeparationExample(t *testing.T) {
	for _, step := range []int{1, 9, 64, 69} {
		a, b, k := interactionPair(step, false)
		for _, budget := range []int{0, 3, 4} {
			p, c, err := Optimize(a, b, 2, k, 2, Search{ExactLimit: budget})
			if err != nil || c.Optimal != (budget == 4) || c.Score != 20 || c.WeightsTried != 0 ||
				c.LowerBound != int64(19+budget/4) {
				t.Fatal(step, budget, c, err)
			}
			checkPlan(t, p, a, b, true)
		}
		a, b, k = interactionPair(step, true)
		p, c, err := Optimize(a, b, 2, k, 2, Search{ExactLimit: 4})
		if err != nil || c.Optimal || c.LowerBound != 20 || c.Score != 21 {
			t.Fatal(step, c, err)
		}
		checkPlan(t, p, a, b, true)
	}
}

// This oracle enumerates all acyclic parent functions. It never uses
// edge masks or the feasibility of a single exchange with the star.
func checkSeparation(t *testing.T, a, b []float32, m, k, n int, s Search) bool {
	t.Helper()
	p := problem{a: makeGraph(a, m, k, false, s.Rows), b: makeGraph(b, n, k, true, s.Cols),
		value: int64(s.ValueCost), row: int64(n) * int64(s.RowAddCost), col: int64(m) * int64(s.ColAddCost)}
	x, y := enumerate(a, m, k, false, s.Rows), enumerate(b, n, k, true, s.Cols)
	score := func(l, r oracleTree) int64 {
		z := p.row*int64(l.links) + p.col*int64(r.links)
		for j, u := range l.counts {
			v := r.counts[j]
			z += int64(u*v) + p.value*int64(u+v)
		}
		return z
	}
	q := score(x[0], y[0])
	best, ok := q, true
	for _, l := range x {
		for _, r := range y {
			v := score(l, r)
			best = min(best, v)
			if v+q != score(l, y[0])+score(x[0], r) {
				ok = false
			}
		}
	}
	l, r, yes := p.separated(1 << 20)
	if ok != yes || yes && p.score(l, r) != best {
		t.Fatal("separation or optimum", a, b, s, ok, yes, best)
	}
	if yes {
		plan := encode(a, b, m, k, n, l.forest, r.forest)
		checkPlan(t, plan, a, b, true)
	}
	return ok
}

func TestSeparationBinary(t *testing.T) {
	count := 0
	for mask := range 1 << 12 {
		a, b := make([]float32, 6), make([]float32, 6)
		for j := range 6 {
			a[j] = float32(mask >> j & 1)
			b[j] = float32(mask >> (6 + j) & 1)
		}
		if checkSeparation(t, a, b, 2, 3, 2, Search{}) {
			count++
		}
	}
	if count != 379 {
		t.Fatal("separated binary pairs", count, "of", 1<<12)
	}
}

func TestSeparationRestricted(t *testing.T) {
	rng := rand.New(rand.NewPCG(439, 432))
	count := 0
	for trial := range 1024 {
		m, n, k := 1+rng.IntN(3), 1+rng.IntN(3), 1+rng.IntN(7)
		s := Search{Rows: Graph{Signed: trial%2 == 0, Span: trial % 4}, Cols: Graph{Signed: trial%3 == 0, Radius: trial % 2},
			RowAddCost: uint16(trial % 3), ColAddCost: uint16(trial % 5), ValueCost: uint16(trial % 7)}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, v := range [][]float32{a, b} {
			for i := range v {
				v[i] = float32(rng.IntN(5) - 2)
			}
		}
		if checkSeparation(t, a, b, m, k, n, s) {
			count++
		}
	}
	if count != 730 {
		t.Fatal("separated restricted pairs", count, "of", 1024)
	}
}
