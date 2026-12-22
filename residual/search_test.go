package residual

import (
	"math/rand/v2"
	"testing"
)

// Independent oracle. Try every parent function, reject cycles directly,
// and count nonzero differences from the original entries. No edge masks,
// MST, lower-bound routine or planner choices are shared with Optimize.
type oracleTree struct {
	counts []int
	links  int
}

func enumerate(x []float32, h, k int, cols bool, opt Graph) []oracleTree {
	var result []oracleTree
	parent := make([]int, h)
	get := func(i, t int) float32 {
		if cols {
			return x[t*h+i]
		}
		return x[i*k+t]
	}
	var assign func(int)
	assign = func(i int) {
		if i < h {
			parent[i] = 0
			assign(i + 1)
			for j := range h {
				if i == j || opt.Span > 0 && i/opt.Span != j/opt.Span || opt.Radius > 0 && max(i, j)-min(i, j) > opt.Radius {
					continue
				}
				parent[i] = j + 1
				assign(i + 1)
				if opt.Signed {
					parent[i] = -j - 1
					assign(i + 1)
				}
			}
			return
		}
		v := oracleTree{counts: make([]int, k)}
		for j, u := range parent {
			cur := j
			for steps := 0; parent[cur] != 0; steps++ {
				if steps >= h {
					return
				}
				r := parent[cur]
				cur = max(r, -r) - 1
			}
			if u != 0 {
				v.links++
			}
			for t := range k {
				val := get(j, t)
				if u > 0 {
					val -= get(u-1, t)
				} else if u < 0 {
					val += get(-u-1, t)
				}
				if val != 0 {
					v.counts[t]++
				}
			}
		}
		result = append(result, v)
	}
	assign(0)
	return result
}

func brute(a, b []float32, m, k, n int, s Search) (best int64, num int) {
	x, y := enumerate(a, m, k, false, s.Rows), enumerate(b, n, k, true, s.Cols)
	best = 1 << 62
	for _, l := range x {
		for _, r := range y {
			total := int64(l.links*n*int(s.RowAddCost) + r.links*m*int(s.ColAddCost))
			for t := range k {
				u, v := l.counts[t], r.counts[t]
				total += int64(u*v + (u+v)*int(s.ValueCost))
			}
			if total < best {
				best, num = total, 1
			} else if total == best {
				num++
			}
		}
	}
	return best, num
}

func TestExamples(t *testing.T) {
	for _, d := range []int{2, 3} {
		a, b := make([]float32, 4*d), make([]float32, d*4)
		for i := range 4 {
			for j := range d {
				x := float32(1 + 2*(i>>1))
				if j == d-1 {
					x = float32(1 + 2*(i&1))
				}
				a[i*d+j] = x
				b[4*j+i] = x
			}
		}
		if len(enumerate(a, 4, d, false, Graph{})) != 125 {
			t.Fatal("tree count")
		}
		s := Search{Sweeps: 3, ExactLimit: 200}
		best, num := brute(a, b, 4, d, 4, s)
		p, c, err := Optimize(a, b, 4, d, 4, s)
		if err != nil || !c.Optimal || c.Score != best || c.Score != p.Stats().Products {
			t.Fatal(c, best, num, err)
		}
		if d == 2 && (best != 12 || num != 128 || c.LowerBound != 12 || c.Independent != 13) {
			t.Fatal(c, best, num)
		}
		if d == 3 && (best != 17 || num != 64 || c.LowerBound != 16 || c.WeightsTried != 2 || c.OrderClasses != 2) {
			t.Fatal(c, best, num)
		}
		checkPlan(t, p, a, b, true)
		if d == 3 {
			s.ExactLimit = 1
			_, c, err = Optimize(a, b, 4, d, 4, s)
			if err != nil || c.Optimal || c.WeightsTried != 0 {
				t.Fatal(c, err)
			}
		}
	}
}

func TestWeightedCounterexample(t *testing.T) {
	a := []float32{1, 1, 1, 3, 0, 1, 1, 1, 0, 3}
	b := make([]float32, 5*8)
	for i := range b {
		if i%8 == 0 || i >= 24 {
			b[i] = 1
		}
	}
	p, c, err := Optimize(a, b, 2, 5, 8, Search{Cols: Graph{Span: 1}, Sweeps: 1})
	if err != nil || !c.Optimal || c.Independent != 27 || c.Score != 22 || p.Stats().RowLinks != 0 {
		t.Fatal(c, err)
	}
	checkPlan(t, p, a, b, true)
}

func TestExhaustiveOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 13))
	for trial := range 150 {
		m, k, n := 2+rng.IntN(2), 1+rng.IntN(5), 2+rng.IntN(2)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, x := range [][]float32{a, b} {
			for i := range x {
				x[i] = float32(rng.IntN(5) - 2)
			}
		}
		s := Search{Sweeps: rng.IntN(4), ExactLimit: 4096}
		s.Rows = Graph{Signed: trial&1 == 1, Span: rng.IntN(4), Radius: rng.IntN(3)}
		s.Cols = Graph{Signed: trial&2 == 2, Span: rng.IntN(4), Radius: rng.IntN(3)}
		if trial%3 == 0 {
			s.ValueCost = uint16(rng.IntN(4))
			s.RowAddCost = uint16(rng.IntN(5))
			s.ColAddCost = uint16(rng.IntN(5))
		}
		p, c, err := Optimize(a, b, m, k, n, s)
		if err != nil {
			t.Fatal(err)
		}
		best, _ := brute(a, b, m, k, n, s)
		z := p.Stats()
		actual := z.Products + int64(z.LeftNNZ+z.RightNNZ)*int64(s.ValueCost) + int64(z.RowLinks*n)*int64(s.RowAddCost) + int64(z.ColLinks*m)*int64(s.ColAddCost)
		if c.Score != actual || c.Score != best || c.LowerBound > best || !c.Optimal || c.Independent < best {
			t.Fatal(trial, s, c, z, best, actual)
		}
		checkPlan(t, p, a, b, true)
	}
}

func TestGraphExtreme(t *testing.T) {
	a := []float32{1, 0x1p-30, -1}
	b := []float32{1, 1, 0x1p-30}
	p, c, err := Optimize(a, b, 3, 1, 3, Search{Rows: Graph{Signed: true}})
	if err != nil || c.LeftEdges != 5 || c.RightEdges != 4 {
		t.Fatal(c, err)
	}
	checkPlan(t, p, a, b, false)
	if _, _, err := Optimize(a, b, 3, 1, 3, Search{Sweeps: -1}); err != ErrOptions {
		t.Fatal(err)
	}
	if _, _, err := Optimize(a, nil, 3, 1, 3, Search{}); err != ErrShape {
		t.Fatal(err)
	}
}

func TestMultiwordAndPermuted(t *testing.T) {
	m, k, n := 6, 133, 5
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i, h := range []int{6, 3, 1, 4, 2, 5} {
		for j := range k {
			if j%6 < h {
				a[i*k+j] = float32(j%3 + 1)
			}
		}
	}
	for j, h := range []int{3, 1, 4, 2, 5} {
		for i := range k {
			if i%5 < h {
				b[i*n+j] = float32(i%3 - 4)
			}
		}
	}
	p, c, err := Optimize(a, b, m, k, n, Search{Sweeps: 4})
	if err != nil || p.Stats().Products != c.Score || !c.Optimal || len(p.left.order) == 0 || len(p.right.order) == 0 {
		t.Fatal(c, err)
	}
	checkPlan(t, p, a, b, true)
}
