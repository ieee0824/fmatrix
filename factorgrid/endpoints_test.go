package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Explicitly remove column gcds and then row gcds. Re-recognize
// this second matrix from scratch to obtain an independent control.
func columnControl(a []int64, m, n int) []int64 {
	b := slices.Clone(a)
	for j := range n {
		var g uint64
		for i := range m {
			g = gcd(g, abs(b[i*n+j]))
		}
		for i := range m {
			b[i*n+j] /= int64(g)
		}
	}
	for i := range m {
		t := b[i*n : (i+1)*n]
		var g uint64
		for _, x := range t {
			g = gcd(g, abs(x))
		}
		for j := range t {
			t[j] /= int64(g)
		}
	}
	return b
}
func billOf(p *Matrix) price {
	s := p.Stats()
	return price{s.Additions + s.Multiplies, uint64(8*s.Coefficients + s.IndexBytes), 0}
}

func TestEndpoints(t *testing.T) {
	rng := rand.New(rand.NewPCG(234, 73))
	runs, wins := 0, 0
	one := func(a []int64, m, n int, extra int) {
		b := columnControl(a, m, n)
		for _, goal := range []Objective{OperationsFirst, StorageFirst} {
			base, err := CompileJoint(a, m, n, goal, extra)
			if err != nil {
				t.Fatal(err)
			}
			col, err := CompileJoint(b, m, n, goal, extra)
			if err != nil {
				t.Fatal(err)
			}
			p, err := CompileEndpoints(a, m, n, goal, extra)
			if err != nil {
				t.Fatal(err)
			}
			best := billOf(base)
			if y := billOf(col); y.before(best, goal) {
				best = y
				wins++
			}
			if billOf(p) != best {
				t.Fatal(goal, m, n, extra, best, billOf(p), p.Steps())
			}
			checkPaths(t, a, m, n, p)
			checkApplication(t, a, m, n, rng, p)
			runs++
		}
	}
	for z := range 32 {
		e := []int{0, 3, 15, math.MaxInt}[z%4]
		for _, axes := range [][]Axis{
			{{3, 5}, {3, 3}, {4, 3}},
			{{2, 3}, {4, 2}, {2, 2}},
			{{2, 2}, {2, 2}, {2, 2}, {2, 2}},
		} {
			a, m, n := measuredGrid(rng, axes)
			one(a, m, n, e)
			a, m, n = planted(rng, axes, z%5, z%3)
			one(a, m, n, e)
		}
	}
	a := mixedMatrix()
	one(a, 27, 27, 0)
	one(primitive27(a), 27, 27, 0)
	one([]int64{-1, math.MinInt64, math.MinInt64, -1}, 2, 2, 0)
	one([]int64{-1, 1, -1, 1}, 2, 2, math.MaxInt)
	t.Log("plans", runs, "column-first strictly better", wins)
	if wins < 2 {
		t.Fatal(wins)
	}
	for i, v := range [][]int64{a, primitive27(a)} {
		p, err := CompileEndpoints(v, 27, 27, StorageFirst, 0)
		if err != nil || billOf(p).bytes != []uint64{216, 1035}[i] {
			t.Fatal(i, err)
		}
	}
}
