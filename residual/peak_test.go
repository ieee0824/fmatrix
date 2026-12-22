package residual

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Evaluate the two operator norms directly on dense originals and
// dense differences, independently of the compressed traversal.
func denseBound(a []float32, m, k int, cols bool, links []int32) (float64, float64) {
	value := func(i, t int) float64 {
		if cols {
			return float64(a[t*m+i])
		}
		return float64(a[i*k+t])
	}
	var total, high float64
	for i, link := range links {
		var row, delta float64
		for t := range k {
			x := value(i, t)
			e := x
			if link > 0 {
				e -= value(int(link)-1, t)
			}
			if link < 0 {
				e += value(-int(link)-1, t)
			}
			row += math.Abs(x)
			delta += math.Abs(e)
			high = max(high, math.Abs(x), math.Abs(e))
		}
		total = max(total, row, delta)
	}
	return total, high
}

func TestPairNorms(t *testing.T) {
	rng := rand.New(rand.NewPCG(87659, 782))
	tree := func(m int) forest {
		f := forest{parent: make([]int32, m)}
		for pos, i := range rng.Perm(m) {
			if pos > 0 && rng.IntN(5) != 0 {
				f.parent[i] = int32(f.order[rng.IntN(pos)]+1) * int32(rng.IntN(2)*2-1)
			}
			f.order = append(f.order, uint32(i))
		}
		return f
	}
	for trial := range 250 {
		m, k, n := 1+rng.IntN(47), 1+rng.IntN(26), 1+rng.IntN(49)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(rng.IntN(11)-5) / 8
		}
		for i := range b {
			b[i] = float32(rng.IntN(17)-8) / 2
		}
		f, g := tree(m), tree(n)
		if trial%2 == 0 {
			g = path(b, k, n, 0, true)
		}
		p := encode(a, b, m, k, n, f, g)
		got := p.PeakGrid()
		s, x := denseBound(a, m, k, false, f.parent)
		u, y := denseBound(b, n, k, true, g.parent)
		want := min(s*y, u*x)
		if p.stats.Products == 0 {
			want = 0
		}
		if !got.Exact() || math.Ldexp(float64(got.Units), got.Exponent) != want {
			t.Fatal(trial, got, want)
		}
		if trial%2 == 0 && p.stats.Products != 0 {
			bt, bh := p.transposedRight().rowBounds(true)
			at, ah := p.Left().rowBounds(true)
			if innerGrid(at, ah, bt, bh) != got {
				t.Fatal("path and transpose disagree")
			}
		}
	}
}

func TestPeakExtremes(t *testing.T) {
	// The two sufficient tests are incomparable.
	p := must(t, []float32{0x1p100, 0x1p-100}, []float32{0x1p-100, 0x1p100}, 1, 2, 1, Options{})
	q := mustStates(t, p)
	if !p.ProductGrid().Exact() || p.PeakGrid().Exact() || !q.ProductGrid().Exact() || q.PeakGrid().Exact() {
		t.Fatal("disjoint grids", p.PeakGrid(), q.PeakGrid())
	}
	const n = 5000
	a := make([]float32, n)
	for i := range a {
		a[i] = float32(1 - 2*(i%2))
	}
	p = must(t, a, a, n, 1, n, Options{})
	q = mustStates(t, p)
	if p.ProductGrid().Exact() || p.PeakGrid() != (Grid{0, 4}) || q.ProductGrid().Exact() || !q.PeakGrid().Exact() {
		t.Fatal("excess variation", p.PeakGrid(), q.PeakGrid())
	}
	q.Visit(make([]float32, n), make([]float32, n), make([]uint64, q.ScratchWords()), func(i int, row []float32) bool {
		for j, x := range row {
			if x != a[i]*a[j] {
				t.Fatal("inexact", i, j)
			}
		}
		return i != 9
	})
}

func TestPeakRationals(t *testing.T) {
	rng := rand.New(rand.NewPCG(761, 2627))
	exps := []int{-149, -135, -80, -28, -4, 0, 20, 71, 119, 124}
	draw := func(x []float32) {
		e := exps[rng.IntN(len(exps))]
		for i := range x {
			p := e
			if rng.IntN(17) == 0 {
				p = exps[rng.IntN(len(exps))]
			}
			x[i] = float32(math.Ldexp(float64(rng.IntN(15)-7), p))
		}
	}
	var paths, states int
	for trial := range 1200 {
		m, k, n := 1+rng.IntN(6), 1+rng.IntN(5), 1+rng.IntN(7)
		a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
		draw(a)
		draw(b)
		p := must(t, a, b, m, k, n, Options{})
		check := func() {
			for i, v := range c {
				var sum big.Rat
				for h := range k {
					var x, y big.Rat
					x.SetFloat64(float64(a[i/n*k+h]))
					y.SetFloat64(float64(b[h*n+i%n]))
					sum.Add(&sum, x.Mul(&x, &y))
				}
				got := new(big.Rat).SetFloat64(float64(v))
				if got == nil || sum.Cmp(got) != 0 {
					t.Fatal(trial, i, v, sum.String())
				}
			}
		}
		if p.PeakGrid().Exact() {
			paths++
			p.MulMerged(c, make([]uint64, p.MergeWords()))
			check()
		}
		if q, err := p.Separate(); err == nil && q.PeakGrid().Exact() {
			states++
			q.Mul(c, make([]float32, q.WorkFloats()), make([]uint64, q.ScratchWords()))
			check()
		}
	}
	if min(paths, states) < 120 {
		t.Fatal("too few certified cases", paths, states)
	}
	t.Log("exact paths", paths, "exact states", states)
}

func TestSelectPeak(t *testing.T) {
	// Large, exactly cancelling changes on one axis fail the mass
	// test. There is still no rounding in any actual partial sum.
	const m, k, n = 512, 256, 512
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		a[i*k+3] = float32(1-2*((i/4)%2)) * 31
	}
	for j := range n {
		b[3*n+j] = float32(2*((j/4)%2)-1) * 31
	}
	p, ok := TryExact(a, b, m, k, n)
	if !ok || !p.Both() || p.Plan().ProductGrid().Exact() || !p.Grid().Exact() {
		t.Fatal("expected a pair certified by the peak bound")
	}
	c := make([]float32, m*n)
	p.Mul(c, make([]uint64, p.ScratchWords()))
	for i, x := range c {
		if x != a[(i/n)*k+3]*b[3*n+i%n] {
			t.Fatal("invalid exact selection")
		}
	}
}
