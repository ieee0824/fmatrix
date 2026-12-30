package blockstar

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCompileStages(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 159))
	for trial := range 250 {
		h, w := 1+rng.IntN(5), 1+rng.IntN(5)
		g := Grid{Height: h, Width: w, Rows: 4 * h, Cols: 5 * w}
		var chains []Chain
		for k := range 2 {
			d := []int{w, rng.IntN(4) + 1, rng.IntN(5) + 1, h}
			if k == 0 {
				d = slices.Delete(d, 1, 2)
			}
			f := Chain{Widths: d}
			var v []int64
			for i := range len(d) - 1 {
				a := make([]int64, d[i]*d[i+1])
				for j := range a {
					a[j] = int64(rng.Uint64()) % 1267
				}
				f.Factors = append(f.Factors, a)
				if i == 0 {
					v = a
				} else {
					v = direct(a, v, d[i+1], d[i], w)
				}
			}
			chains = append(chains, f)
			g.Patterns = append(g.Patterns, v...)
		}
		for i := range h {
			g.Outputs = append(g.Outputs, -int32(h-i))
		}
		for j := range w {
			g.Inputs = append(g.Inputs, int32((j+1)%w+1))
		}
		var picks []int
		for _, q := range rng.Perm(20)[:trial%21] {
			b := Block{Row: q / 5, Col: q % 5, Kind: rng.IntN(2), Input: rng.IntN(2), Output: rng.IntN(2), Scale: []int64{1, -1, -2, 1 << 50}[rng.IntN(4)]}
			g.Blocks = append(g.Blocks, b)
			picks = append(picks, rng.IntN(len(chains[b.Kind].Widths)))
		}
		basis, _, err := g.Compile(Options{Rule: Separate})
		if err != nil {
			t.Fatal(err)
		}
		for _, pick := range [][]int{nil, picks} {
			p, _, e := g.CompileStages(chains, StageOptions{Boundary: pick})
			if e != nil || p.RetainedBytes() == 0 {
				t.Fatal(e)
			}
			for _, n := range []int{1, 2, 4, 7} {
				x := make([]int64, g.Cols*n)
				for j := range x {
					x[j] = int64(rng.Uint64())
				}
				want, got := make([]int64, g.Rows*n), make([]int64, g.Rows*n)
				if err := basis.Mul(want, x, n, make([]int64, basis.WorkLen(n))); err != nil {
					t.Fatal(err)
				}
				for _, k := range []int{1, 3, n} {
					work := make([]int64, p.WorkLen(k))
					for j := range work {
						work[j] = 77
					}
					for j := range got {
						got[j] = ^want[j]
					}
					if err := p.Mul(got, x, n, work); err != nil || !slices.Equal(got, want) {
						t.Fatalf("trial=%d n=%d k=%d pick=%v err=%v", trial, n, k, pick, err)
					}
				}
			}
		}
	}
}

func TestStageOwnsTables(t *testing.T) {
	d := []int{2, 1, 2}
	f := Chain{d, [][]int64{{1, 2}, {3, 4}}}
	g := oneGrid(d, 1, 1, []Block{{Scale: 3}})
	if _, _, e := g.CompileStages([]Chain{f}, StageOptions{}); e != ErrShape {
		t.Fatal("mismatched table")
	}
	g.Patterns = []int64{3, 6, 4, 8}
	p, _, e := g.CompileStages([]Chain{f}, StageOptions{})
	if e != nil {
		t.Fatal(e)
	}
	clear(g.Patterns)
	clear(d)
	clear(f.Factors[0])
	w := make([]int64, p.WorkLen(1))
	y, x := make([]int64, 2), []int64{2, 3}
	if p.Mul(y, x, 1, w[:len(w)-1]) != ErrWork || p.Mul(y, x, 2, w) != ErrShape {
		t.Fatal("contract")
	}
	if testing.AllocsPerRun(20, func() {
		if e := p.Mul(y, x, 1, w); e != nil {
			panic(e)
		}
	}) != 0 || !slices.Equal(y, []int64{72, 96}) {
		t.Fatal(y)
	}
}
