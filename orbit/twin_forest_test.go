package orbit

import (
	"math/rand/v2"
	"testing"
)

func TestTwinForestExhaustive(t *testing.T) {
	for _, tc := range []struct {
		m, n        int
		digits      []int64
		count, hits int
	}{
		{3, 3, []int64{0, 1}, 512, 416},
		{2, 3, []int64{0, 1, -1}, 729, 465},
		{2, 3, []int64{0, 1, 2}, 729, 235},
		{2, 3, []int64{0, 1 << 62, -1 << 62, -1 << 63}, 4096, 966},
		{3, 3, []int64{0, 1, -1}, 19683, 7659},
	} {
		m, n := tc.m, tc.n
		a := make([]int64, m*n)
		rs, cs := twinSmallTrees(m), twinSmallTrees(n)
		hits := 0
		for k := range tc.count {
			twinDigits(a, k, tc.digits)
			_, r, c := twinAxes(a, m, n)
			opt := twinSmallBest(a, m, n, rs, cs)
			eligible := len(r.rep) == len(c.rep) && twinConnected(a, n, &r, &c) == opt
			p, ok, err := RecognizeTwinForest(a, m, n)
			if err != nil || ok != (p != nil) || ok != eligible {
				t.Fatal(a, ok, eligible, err)
			}
			if ok {
				hits++
				twinSmallOutput(t, p, a, m, n, opt)
			}
		}
		if hits != tc.hits {
			t.Fatal(tc, hits)
		}
	}
}

// Every step attaches a new leaf to a previously constructed
// component. The new or the old endpoint can acquire a parent,
// and both colors may meet at a vertex.
func TestTwinForestRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(732131, 77413))
	for trial := range 150 {
		n := 1 + rng.IntN(80)
		d := make([]int64, n*n)
		parent := [2][]int{make([]int, n), make([]int, n)}
		k := 0
		for i := range n {
			d[i*n+i] = int64(1 + rng.IntN(4))
			if i%11 == 7 {
				d[i*n+i] = -1 << 63
			}
			if i == 0 || rng.IntN(7) == 0 {
				continue
			}
			axis := rng.IntN(2)
			a, b := i, rng.IntN(i)
			if rng.IntN(2) != 0 && parent[axis][b] == 0 {
				a, b = b, a
			}
			parent[axis][a] = b + 1
			k++
		}
		for axis := range 2 {
			buf := make([]int64, n*n)
			copy(buf, d)
			for i := range n {
				for u := parent[axis][i]; u > 0; u = parent[axis][u-1] {
					for j := range n {
						if axis == 0 {
							d[i*n+j] += buf[(u-1)*n+j]
						} else {
							d[j*n+i] += buf[j*n+u-1]
						}
					}
				}
			}
		}
		a := make([]int64, n*n)
		rows, cols := rng.Perm(n), rng.Perm(n)
		for i, x := range rows {
			for j, y := range cols {
				a[i*n+j] = d[x*n+y]
				if (i%3 == 1) != (j%2 == 0) {
					a[i*n+j] = -a[i*n+j]
				}
			}
		}
		p, ok, err := RecognizeTwinForest(a, n, n)
		if err != nil || !ok || p.Lower() != 2*n+k {
			t.Fatal(trial, n, k, ok, err)
		}
		checkTwin(t, p, a, n, n, true)
	}
}

func TestTwinForestAlternatives(t *testing.T) {
	a := []int64{1, 0, 0, 1, 1, 0, 1, 1, 1}
	if _, ok, _ := RecognizeTwin(a, 3, 3); ok {
		t.Fatal("repeated magnitude")
	}
	p, ok, err := RecognizeTwinForest(a, 3, 3)
	if err != nil || !ok || p.Lower() != 8 {
		t.Fatal(p, err)
	}
	b := []int64{1, 1, 1, 2}
	if _, ok, _ := RecognizeTwinForest(b, 2, 2); ok {
		t.Fatal("two matchings")
	}
	if _, ok, _ := RecognizeTwin(b, 2, 2); !ok {
		t.Fatal("missing two-sided path")
	}
	if _, ok, e := RecognizeTwinForest(b, 3, 2); e != ErrShape || ok {
		t.Fatal("shape")
	}
}
