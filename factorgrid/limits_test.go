package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// No test that uses just the two complete projective distance
// matrices can tell these apart. The altered center is never an
// extremizer for the ratios of two different rows (or columns).
func TestSameDistances(t *testing.T) {
	for s := range 2 {
		a := make([]int64, 81)
		for x := range 9 {
			for y := range 9 {
				h := 4 + 2*((x/3-1)*(y/3-1)+(x%3-1)*(y%3-1))
				if x == 4 && y == 4 {
					h += s
				}
				a[9*x+y] = 1 << h
			}
		}
		dist := func(i, j int) int {
			if i < j {
				return j - i
			}
			return i - j
		}
		for x := range 9 {
			for z := range x {
				lo, hi := 0, 0
				for y := range 9 {
					if a[9*x+y] != a[9*y+x] {
						t.Fatal("symmetry")
					}
					q := bits.Len64(uint64(a[x*9+y])) - bits.Len64(uint64(a[z*9+y]))
					lo, hi = min(lo, q), max(hi, q)
				}
				if hi-lo != 4*(dist(x/3, z/3)+dist(x%3, z%3)) {
					t.Fatal("metric", s, x, z)
				}
			}
		}
		rng := rand.New(rand.NewPCG(195, 1))
		for trial := range 50 {
			b := make([]int64, 81)
			rows, cols := rng.Perm(9), rng.Perm(9)
			for i, x := range rows {
				for j, y := range cols {
					b[i*9+j] = int64((i+1)*(j+1)) * a[x*9+y]
				}
			}
			d, err := Analyze(b, 9, 9)
			if err != nil || len(d.Axes) != 2-s {
				t.Fatal(trial, s, d, err)
			}
			checkRun(t, b, 9, 9, rng)
		}
	}
}

// Attain ceil(k/2) for the base-two logarithm of the largest
// coefficient with k nontrivial positive binary factors.
func extremal(k int) []int64 {
	n := 1 << k
	a := make([]int64, n*n)
	for i := range n {
		for j := range n {
			e := bits.OnesCount(uint(i))/2 + (bits.OnesCount(uint(j))+1)/2 - bits.OnesCount(uint(i&j))
			a[i*n+j] = 1 << e
		}
	}
	return a
}
func TestExtremal(t *testing.T) {
	for k := 1; k <= 8; k++ {
		n := 1 << k
		a := extremal(k)
		p, err := Compile(a, n, n)
		if err != nil || p.Stats().Factors != k || slices.Min(a) != 1 || slices.Max(a) != 1<<((k+1)/2) {
			t.Fatal(k, err)
		}
		checkPaths(t, a, n, n, p)
	}
}

func TestOrderByExhaustion(t *testing.T) {
	cost := func(g []Axis) int {
		live := 1
		for _, a := range g {
			live *= a.Cols
		}
		f := 0
		for _, a := range g {
			live = live / a.Cols * a.Rows
			f += live * (2*a.Cols - 1)
		}
		return f
	}
	rng := rand.New(rand.NewPCG(195, 2))
	for z := range 60 {
		a := make([]Axis, 2+z%6)
		for i := range a {
			a[i] = Axis{2 + rng.IntN(7), 2 + rng.IntN(7)}
		}
		slices.SortStableFunc(a, earlier)
		best := cost(a)
		var visit func(int)
		visit = func(k int) {
			if k == len(a) {
				if cost(a) < best {
					t.Fatal("order", a, best, cost(a))
				}
				return
			}
			for i := k; i < len(a); i++ {
				a[i], a[k] = a[k], a[i]
				visit(k + 1)
				a[i], a[k] = a[k], a[i]
			}
		}
		visit(0)
	}
}
