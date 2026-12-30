package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestJohnsonProgram(t *testing.T) {
	rng := rand.New(rand.NewPCG(232, 59))
	count := 0
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for i, q := range []int64{2, 3, 4, 257} {
				a, x, y := plantedLayer(rng, k, r, q, i, i/2)
				m, n := len(x), len(y)
				raw := slices.Clone(a)
				p, err := CompileJohnson(raw, m, n)
				if err != nil || p.Base() != uint64(q) || p.Weight() != r || p.GroundSize() != k {
					t.Fatal(k, r, q, err)
				}
				clear(raw)
				checkArithmetic(t, a, m, n, rng, p)
				f, g := p.Stats(), p.TransposeStats()
				if f.Additions-g.Additions != n-m || f.Multiplies != g.Multiplies || p.RetainedBytes() == 0 {
					t.Fatal(f, g)
				}
				count++
			}
		}
	}
	t.Log("square and rectangular with copies", count)
	a := []int64{-1, math.MinInt64, math.MinInt64, -1}
	p, err := CompileJohnson(a, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	checkArithmetic(t, a, 2, 2, rng, p)
	if _, err := CompileJohnson(a, 3, 1); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := CompileJohnson([]int64{1, 0, 1, 1}, 2, 2); err != ErrSign {
		t.Fatal(err)
	}
	if _, err := CompileJohnson([]int64{1, 2, 3, 1}, 2, 2); err != ErrJohnson {
		t.Fatal(err)
	}
	if err := (*Johnson)(nil).Mul(nil, nil, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
}

func TestJohnsonCounts(t *testing.T) {
	rng := rand.New(rand.NewPCG(232, 19))
	for _, c := range []struct{ k, r, n, ops int }{
		{16, 2, 120, 510}, {10, 3, 120, 896}, {8, 4, 70, 930}, {6, 1, 6, 12},
	} {
		a, _, _ := plantedLayer(rng, c.k, c.r, 2, 0, 0)
		p, err := CompileJohnson(a, c.n, c.n)
		if err != nil {
			t.Fatal(err)
		}
		checkArithmetic(t, a, c.n, c.n, rng, p)
		s := p.Stats()
		if s.Additions+s.Multiplies-2*c.n != c.ops {
			t.Fatal(c, s)
		}
		x, y, w := make([]int64, c.n), make([]int64, c.n), make([]int64, p.WorkLen())
		if z := testing.AllocsPerRun(10, func() {
			if p.Mul(y, x, 1, w) != nil || p.MulTranspose(x, y, 1, w) != nil {
				panic("invalid")
			}
		}); z != 0 {
			t.Fatal(z)
		}
		t.Log(c.k, c.r, s, p.WorkLen(), p.RetainedBytes())
	}
}
