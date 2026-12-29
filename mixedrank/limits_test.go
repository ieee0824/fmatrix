package mixedrank

import (
	"math"
	"testing"
)

func TestSizeBudget(t *testing.T) {
	// Simulate the signed index limit of a 32-bit target, without
	// allocating a single giant slice on the test host.
	for _, s := range []Shape{{536870911, 1, 256999, 1}, {1, 402653184, 1, 1}} {
		if s.fits(s.Rows*s.Cols, math.MaxInt32) {
			t.Fatal("impossible buffer", s)
		}
	}
	if !(Shape{2304, 2304, 48, 48}).fits(2304*2304, math.MaxInt32) {
		t.Fatal("control")
	}
}

func TestProbeTrap(t *testing.T) {
	for _, b := range []int{2, 3, 4, 9, 16, 24} {
		n := b * b
		d := Shape{n, n, b, b}
		a := make([]uint16, n*n)
		for k := range a {
			i, j, p, q := k/n/b, (k%n)/b, (k/n)%b, k%b
			a[k] = 1
			if q == 0 && p == j || q > 0 && i == q {
				a[k]++
			}
		}
		o := Options{Mode: Probe}
		s, _, err := Assign(a, d, o)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range s.ByRow {
			if row {
				t.Fatal("probe orientation", b)
			}
		}

		_, z, err := Compile(a, d, s)
		h, cost := 2*n-b, 3*n*b-3*n+b
		if err != nil || z.Rank != n*b || z.Multiplies != n*n || z.RankLower != h || z.Lower != cost {
			t.Fatal(b, z, err)
		}
		best, stats, err := Optimize(a, d, o, 0)
		if err != nil || !stats.Optimal() || stats.Rank != h || stats.Cost != cost {
			t.Fatal(b, stats, err)
		}
		for _, row := range best.ByRow {
			if !row {
				t.Fatal("optimum", b)
			}
		}
	}
}
