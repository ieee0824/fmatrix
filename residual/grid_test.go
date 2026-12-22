package residual

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestGrid(t *testing.T) {
	for _, v := range []struct {
		a, b float32
		ok   bool
	}{
		{1, 0, true}, {1.5, 0.25, true}, {math.MaxFloat32, 1, true},
		{math.MaxFloat32, 2, false}, {math.SmallestNonzeroFloat32, 0.5, false},
		{math.SmallestNonzeroFloat32, 1, true}, {1 + 0x1p-23, 1 + 0x1p-23, false},
		{0x1p-100, 0x1p-49, true}, {0x1p-100, 0x1p-50, false},
	} {
		g := must(t, []float32{v.a}, []float32{v.b}, 1, 1, 1, Options{}).ProductGrid()
		if g.Exact() != v.ok {
			t.Fatalf("%g * %g grid %+v", v.a, v.b, g)
		}
	}
	p := must(t, []float32{8388609, 8388610}, []float32{1.5}, 2, 1, 1, Options{})
	if p.ProductGrid().Exact() {
		t.Fatal("certified the rounding counterexample")
	}
	p = must(t, []float32{1, 0x1p-100, 0x1p-120}, []float32{1, 0x1p100, 0}, 1, 3, 1, Options{})
	if g := p.ProductGrid(); g != (Grid{0, 2}) {
		t.Fatal("should exploit distinct scales on different axes", g)
	}
	var g Grid
	g.term(1)
	g.term(0x1p-25)
	if g.Exact() || g.Units != over {
		t.Fatal(g)
	}
	var u Grid
	u.add(1, 5)
	u.add((1<<24)-1, 5)
	if !u.Exact() || u.Units != 1<<24 {
		t.Fatal(u)
	}
}

func TestCertifiedProductsAreExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(0, 7564))
	const m, k, n = 4, 6, 5
	passed, failed := 0, 0
	for trial := range 100 {
		a, b := make([]float32, m*k), make([]float32, k*n)
		for h := range k {
			e := rng.IntN(81) - 40
			f := -e + rng.IntN(4)
			if trial%3 == 0 {
				f = rng.IntN(81) - 40
			}
			for i := range m {
				a[i*k+h] = float32(math.Ldexp(float64(rng.IntN(15)-7), e))
			}
			for j := range n {
				b[h*n+j] = float32(math.Ldexp(float64(rng.IntN(15)-7), f))
			}
		}
		p := must(t, a, b, m, k, n, Options{})
		if trial%2 != 0 {
			var err error
			p, _, err = Optimize(a, b, m, k, n, Search{Rows: Graph{Signed: true}, Cols: Graph{Signed: true}, Sweeps: 2})
			if err != nil {
				t.Fatal(err)
			}
		}
		g := p.ProductGrid()
		if !g.Exact() {
			failed++
			continue
		}
		passed++
		c := make([]float32, m*n)
		p.MulRuns(c, make([]uint64, p.ScratchWords()))
		for i, v := range c {
			var sum, x, y big.Rat
			for h := range k {
				x.SetFloat64(float64(a[i/n*k+h]))
				y.SetFloat64(float64(b[h*n+i%n]))
				sum.Add(&sum, x.Mul(&x, &y))
			}
			if sum.Cmp(x.SetFloat64(float64(v))) != 0 {
				t.Fatal(trial, g, i, v, &sum)
			}
		}
	}
	if passed < 65 || failed < 20 {
		t.Fatalf("passed=%d failed=%d", passed, failed)
	}
}
