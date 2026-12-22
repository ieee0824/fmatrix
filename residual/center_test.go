package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func constantCost(x []float32) int {
	best := len(x)
	for _, center := range x {
		c := 0
		if center != 0 {
			c++
		}
		for _, v := range x {
			if v != center {
				c++
			}
		}
		best = min(best, c)
	}
	return best
}

func TestCenterByEnumeration(t *testing.T) {
	var tested int
	for m, inputs := 1, 3; m <= 8; m, inputs = m+1, 3*inputs {
		x := make([]float32, m)
		for code := range inputs {
			z := code
			for i := range x {
				x[i] = float32(z % 3)
				z /= 3
			}
			p := must(t, x, x, m, 1, m, Options{})
			cost, path := constantCost(x), costDP(x)
			center, err := p.Center(int64(2 * cost))
			if err != nil || !center.ConstantRight() || center.ScratchWords() != 0 || center.Products() != int64(cost*cost) {
				t.Fatal(x, cost, err)
			}
			if cost > 0 {
				if _, err := p.Center(int64(2*cost - 1)); err != ErrBudget {
					t.Fatal(err, x)
				}
			}
			tie, err := p.PreferConstant()
			if err != nil || tie.Products() != int64(path*path) || tie.ConstantRight() != (cost == path) {
				t.Fatal(x, cost, path, err)
			}
			for _, q := range []*StateProduct{center, tie} {
				a, b := make([]float32, m), make([]float32, m)
				q.Unpack(a, b)
				if !slices.Equal(a, x) || !slices.Equal(b, x) || !q.PeakGrid().Exact() {
					t.Fatal(x, a, b)
				}
				dst := make([]float32, m*m)
				q.Mul(dst, make([]float32, q.WorkFloats()), make([]uint64, q.ScratchWords()))
				for h, v := range dst {
					if v != x[h/m]*x[h%m] {
						t.Fatal(x, h, v)
					}
				}
			}
			tested++
		}
	}
	t.Log("center, optimal ties and one-less budget", tested)
}

func TestCenterProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(1776, 1777))
	for trial := range 120 {
		m, k, n := 1+rng.IntN(29), 1+rng.IntN(24), 1+rng.IntN(77)
		a, b := make([]float32, m*k), make([]float32, k*n)
		var want int64
		for h := range k {
			col := make([]float32, m)
			for i := range m {
				if rng.IntN(3) > 0 {
					col[i] = 2
				} else {
					col[i] = float32(rng.IntN(7) - 3)
				}
				a[i*k+h] = col[i]
			}
			row := b[h*n : (h+1)*n]
			for j := range n {
				if rng.IntN(3) > 0 {
					row[j] = -2
				} else {
					row[j] = float32(rng.IntN(7) - 3)
				}
			}
			want += int64(constantCost(col) * constantCost(row))
		}
		p := must(t, a, b, m, k, n, Options{})
		q, err := p.Center(int64(len(a) + len(b)))
		if err != nil || q.Products() != want || q.FallbackColumns() != 0 || q.ScratchWords() != 0 || !q.ProductGrid().Exact() || !q.PeakGrid().Exact() {
			t.Fatal(trial, want, err)
		}
		mixed, err := p.PreferConstant()
		base := mustStates(t, p)
		if err != nil || mixed.Products() != base.Products() || mixed.Products() > want {
			t.Fatal(trial, want, err)
		}
		for _, plan := range []*StateProduct{q, mixed} {
			c, d := make([]float32, m*n), make([]float32, m*n)
			marks := make([]uint64, plan.ScratchWords())
			plan.Mul(c, make([]float32, plan.WorkFloats()), marks)
			plan.Left().Mul(d, b, make([]float32, n), n)
			if !slices.Equal(c, d) {
				t.Fatal("dense right disagrees")
			}
			plan.Visit(make([]float32, n), make([]float32, n), marks, func(i int, row []float32) bool {
				for j, x := range row {
					var sum float32
					for h := range k {
						sum += a[i*k+h] * b[h*n+j]
					}
					if x != sum || c[i*n+j] != sum {
						t.Fatal(trial, i, j, x, c[i*n+j], sum)
					}
				}
				return true
			})
		}
	}
}

func TestCenterBoundedExpansion(t *testing.T) {
	p, err := FromChanges(1, 1, 1<<20, nil, []Change{{1 << 19, 0, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Center(-1); err != ErrOptions {
		t.Fatal(err)
	}
	if _, err := p.Center(0); err != ErrBudget {
		t.Fatal(err)
	}
	// A nonzero mode and a tiny exception do not have an exact
	// difference. The old predecessor path is still representable.
	x := []float32{1, 1, 1, 0, 0x1p-30}
	a := must(t, x, x, 5, 1, 5, Options{})
	q, err := a.Center(10)
	if err != nil || q.FallbackColumns() != 2 || q.Products() != 16 {
		t.Fatal(err)
	}
	l, r := make([]float32, 5), make([]float32, 5)
	q.Unpack(l, r)
	if !slices.Equal(x, l) || !slices.Equal(x, r) {
		t.Fatal(l, r)
	}
}
