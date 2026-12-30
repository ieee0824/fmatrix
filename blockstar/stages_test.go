package blockstar

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func oneGrid(d []int, rows, cols int, edges []Block) Grid {
	h, w := d[len(d)-1], d[0]
	g := Grid{Rows: h * rows, Cols: w * cols, Height: h, Width: w, Patterns: make([]int64, h*w), Blocks: edges}
	g.Patterns[0] = 1
	return g
}

// This independent counter simulates arrivals at each receiving stage.
// Every stage's first contribution is free only if there was no
// preceding output of a row-side stage.
func stageBrute(g Grid, d []int, o StageOptions, pick []int) (uint64, uint64, uint64) {
	m, a := 0, 0
	last := make([]int, g.Cols/g.Width)
	for i, b := range g.Blocks {
		last[b.Col] = max(last[b.Col], pick[i])
		if b.Scale != 1 && b.Scale != -1 {
			m += d[pick[i]]
		}
	}
	for _, z := range last {
		for j := 0; j < z; j++ {
			m += d[j] * d[j+1]
			a += (d[j] - 1) * d[j+1]
		}
	}
	for row := range g.Rows / g.Height {
		has := false
		for j, w := range d {
			for i, b := range g.Blocks {
				if b.Row == row && pick[i] == j {
					if has {
						a += w
					}
					has = true
				}
			}
			if has && j+1 < len(d) {
				m += w * d[j+1]
				a += (w - 1) * d[j+1]
			}
		}
	}
	if o.Add == 0 && o.Multiply == 0 {
		o.Add, o.Multiply = 1, 1
	}
	return uint64(m)*uint64(o.Multiply) + uint64(a)*uint64(o.Add), uint64(m), uint64(a)
}

func TestStages(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 158))
	examined := 0
	for trial := range 900 {
		d := make([]int, 2+rng.IntN(4))
		for i := range d {
			d[i] = 1 + rng.IntN(6)
		}
		n, m := 1+rng.IntN(3), 1+rng.IntN(4)
		var e []Block
		for _, q := range rng.Perm(m * n)[:rng.IntN(min(6, m*n)+1)] {
			e = append(e, Block{Row: q / m, Col: q % m, Scale: []int64{1, -1, 3, math.MinInt64}[rng.IntN(4)]})
		}
		g := oneGrid(d, n, m, e)
		price := []StageOptions{{}, {Multiply: 1}, {Add: 1}, {Add: 5, Multiply: 2}, {Add: 2, Multiply: 5}}[trial%5]
		got, err := g.PlanStages([][]int{d}, price)
		if err != nil {
			t.Fatal(err)
		}
		c, x, y := stageBrute(g, d, price, got.Boundary)
		if got.Cost != c || got.Multiplies != x || got.Additions != y {
			t.Fatal("count", g, d, price, got, c, x, y)
		}
		pick := make([]int, len(e))
		var visit func(int)
		visit = func(i int) {
			if i == len(e) {
				examined++
				v, _, _ := stageBrute(g, d, price, pick)
				if v < got.Cost {
					t.Fatal("gap", g, d, price, got, pick, v)
				}
				return
			}
			for j := range d {
				pick[i] = j
				visit(i + 1)
			}
		}
		visit(0)
		if len(d) == 2 {
			_, s, err := g.Compile(Options{Multiply: price.Multiply, Add: price.Add})
			if err != nil || s.Cost != got.Cost {
				t.Fatal("one stage", got, s, err)
			}
		}
	}
	t.Log("plans", examined)
}
func TestStageTieAndWidth(t *testing.T) {
	d := []int{1, 1, 1, 3}
	g := oneGrid(d, 2, 2, []Block{{Scale: 1}, {Col: 1, Scale: 1}, {Row: 1, Scale: 1}})
	s, e := g.PlanStages([][]int{d}, StageOptions{})
	if e != nil || s.Cost != 11 || !slices.Equal(s.Boundary, []int{2, 2, 2}) {
		t.Fatal(s, e)
	}
	if _, e := g.PlanStages([][]int{d}, StageOptions{Boundary: []int{4, 0, 0}}); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := g.PlanStages([][]int{{1, math.MaxInt, 3}}, StageOptions{}); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := g.PlanStages([][]int{{1, math.MaxInt / 3, 3}}, StageOptions{Add: math.MaxUint32, Multiply: math.MaxUint32}); e != ErrCost {
		t.Fatal(e)
	}
}
