package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMinSymbols(t *testing.T) {
	r := rand.New(rand.NewPCG(543, 854))
	for trial := range 108 {
		n := 1 + r.IntN(33)
		a, b, x := make([]int64, n), make([]int64, n), make([]int64, n)
		for j := range a {
			a[j], b[j] = randomWord(r), randomWord(r)
		}
		a[0], b[0] = -1<<63, 0
		w := symbolCounter(n)
		for _, y := range [][]int64{nil, b} {
			for j, v := range a {
				if y != nil {
					v -= y[j]
				}
				x[j] = v
			}
			for _, no := range []bool{true, false} {
				h := oracleMST(x, n, nil, 0, no)
				if got := w.symbols(a, y, no); got != h {
					t.Fatal(trial, no, h, got)
				}
			}
		}
	}
}

func TestHiddenRows(t *testing.T) {
	const n = 32
	// Two mixed sets of low-change rows. The optional sign and
	// arbitrary column permutation are hidden from the algorithm.
	lab := []int{0, 1, 1, 0, 1, 0, 0}
	m := len(lab)
	perm := rand.New(rand.NewPCG(37, 81)).Perm(n)
	for _, no := range []bool{false, true} {
		a := make([]int64, m*n)
		for i, c := range lab {
			for j, col := range perm {
				sign := int64(1)
				if !no && j%2 == 0 {
					sign = -1
				}
				q := int64(10000*(j+1)*(1+c) + i)
				if i+j >= n {
					q += 2
				}
				a[i*n+col] = q * sign
			}
		}
		g, ok, e := Discover(a, m, n, no, 2)
		if e != nil || !ok || g.Groups != 2 || !slices.Equal(g.Labels, lab) {
			t.Fatal(no, g, ok, e)
		}
		gg, ok, e := Discover(a, m, n, no, 1)
		if e != nil || ok || gg.Groups != 1 || gg.Labels != nil {
			t.Fatal(no, gg, ok, e)
		}
		if _, e = CompileGroups(a, m, n, g.Labels, g.Groups, Options{Objective: Arithmetic, NoSigns: no}); e != nil {
			t.Fatal(e)
		}
		clear(a)
		zero, ok, e := Discover(a, m, n, no, 1)
		if e != nil || !ok || zero.Groups != 1 || zero.Labels != nil {
			t.Fatal(zero, ok, e)
		}
	}
}

func TestDiscoverShape(t *testing.T) {
	for _, p := range [][3]int{{1, 2, 0}, {-1, 2, 1}, {1, 1, 1}, {maxElements, 2, 3}} {
		if _, ok, e := Discover([]int64{0, 1}, p[0], p[1], true, p[2]); e != ErrShape || ok {
			t.Fatal(p)
		}
	}
}
