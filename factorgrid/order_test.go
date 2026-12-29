package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func exhaustivePrice(t *testing.T, d core, l Layout, goal Objective, capacity int) (price, int) {
	order := make([]int, len(l.Axes))
	for i := range order {
		order[i] = i
	}
	best := price{last: -1}
	n := 0
	var visit func(int, int)
	visit = func(pos, volume int) {
		if pos < len(order) {
			for i := pos; i < len(order); i++ {
				order[pos], order[i] = order[i], order[pos]
				g := l.Axes[order[pos]]
				v := volume / g.Cols * g.Rows
				if v <= capacity {
					visit(pos+1, v)
				}
				order[pos], order[i] = order[i], order[pos]
			}
			return
		}
		// Fully compile every legal permutation without sharing,
		// then compare whole tables. No first-row signatures here.
		r := permute(l, order)
		p, x := strip(d.src, r)
		p.build(x, r.Axes, false)
		v := price{last: order[len(order)-1]}
		for _, s := range p.stages {
			nm := s.prefix * s.suffix
			tile := s.Rows * s.Cols
			var unique [][]int64
		outer:
			for i := range nm {
				a := s.coeff[i*tile : (i+1)*tile]
				for _, b := range unique {
					if slices.Equal(a, b) {
						continue outer
					}
				}
				unique = append(unique, a)
			}
			bits := 0
			for limit := 1; limit < len(unique); limit *= 256 {
				bits++
			}
			if bits == 3 {
				bits = 4
			}
			v.bytes += uint64(min(8*len(s.coeff), 8*len(unique)*tile+bits*nm))
			v.ops += nm * s.Rows * (2*s.Cols - 1)
		}
		if v.before(best, goal) {
			best = v
		}
		n++
	}
	visit(0, l.Width)
	return best, n
}

func checkPlan(t *testing.T, a []int64, m, n int, rng *rand.Rand) int {
	t.Helper()
	l, err := Analyze(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := source(a, m, n)
	_, d := strip(v, l)
	count := 0
	for _, goal := range []Objective{OperationsFirst, StorageFirst} {
		want, k := exhaustivePrice(t, d, l, goal, max(l.Height, l.Width))
		p, err := CompilePlanned(a, m, n, goal)
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		if s.Additions+s.Multiplies-m-n-(n-p.w) != want.ops || uint64(s.Coefficients*8+s.IndexBytes) != want.bytes {
			t.Fatal("unexpected price", l.Axes, goal, want, s, p.Steps())
		}
		checkApplication(t, a, m, n, rng, p)
		checkPaths(t, a, m, n, p)
		count += k
	}
	return count
}

func TestPlanner(t *testing.T) {
	if _, err := CompilePlanned([]int64{1}, 1, 1, Objective(42)); err != ErrObjective {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(201, 47))
	cases := 0
	for z := range 8 {
		for _, g := range [][]Axis{
			{{3, 13}, {2, 4}},
			{{2, 3}, {5, 2}, {3, 7}, {2, 3}},
			{{3, 2}, {3, 2}, {2, 13}, {2, 3}},
			{{3, 5}, {5, 3}, {2, 2}},
		} {
			a, m, n := planted(rng, g, z%3, z%2)
			cases += checkPlan(t, a, m, n, rng)
		}
		f := rng.Perm(32)
		cases += checkPlan(t, gaugeCube(5, func(i int) int { return f[i] & 1 }), 32, 32, rng)
	}
	t.Log("feasible orders including both objectives", cases)
	p, err := CompilePlanned([]int64{4, 6, 8, 12}, 2, 2, OperationsFirst)
	if err != nil || len(p.Steps()) != 0 {
		t.Fatal("constant quotient")
	}
	checkApplication(t, []int64{4, 6, 8, 12}, 2, 2, rng, p)
}
