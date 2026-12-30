package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"testing"
)

// Enumerate one of the two sources for each column instead of solving
// vertex cover. Keep a record of every chosen multiplier, including
// values absent from the coefficient list.
func directFactors(v, d []int64) int {
	best := len(v)
	for mask := range 1 << len(v) {
		seen := map[int64]bool{1: true}
		for i, z := range v {
			if mask>>i&1 != 0 && z%d[i] == 0 {
				z /= d[i]
			}
			seen[z] = true
		}
		best = min(best, len(seen)-1)
	}
	return best
}

func TestFactorCover(t *testing.T) {
	rng := rand.New(rand.NewPCG(135, 91))
	cases := 0
	for m := 3; m <= 10; m++ {
		for range 60 {
			v, d := make([]int64, m), make([]int64, m)
			for j, x := range rng.Perm(18)[:m] {
				v[j] = int64(x + 1)
				z := int64(1) + rng.Int64N(7)
				if rng.IntN(2) == 1 {
					z = gcd(z, v[j])
				}
				d[j] = z
			}
			got, ok := cover(v, d)
			want := directFactors(v, d)
			if !ok || len(got)-1 != want {
				t.Fatal(m, v, d, got, want)
			}
			for j, x := range v {
				if !got[x] && (x%d[j] != 0 || !got[x/d[j]]) {
					t.Fatal("uncovered", v, d, got, j)
				}
			}
			cases++
		}
	}
	t.Log("factor covers", cases)
}

func TestSharedProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(135, 17))
	for _, tc := range []struct {
		v, d []int64
		mul  int
	}{
		{[]int64{1, 5, 10, 15, 35}, []int64{2, 7, 2, 3, 7}, 6},
		{[]int64{1, 6, 10, 14}, []int64{2, 3, 5, 7}, 5},
		{[]int64{4, 6, 10, 14}, []int64{2, 3, 5, 7}, 5},
		{[]int64{1, 2, 3}, []int64{1, 2, 3}, 2},
	} {
		m := len(tc.v)
		b := 2 * m
		h := transfer{v: tc.v, unit: -1}
		for j, i := range rng.Perm(m) {
			if tc.v[j] == 1 {
				h.unit = j
			}
			h.corrections = append(h.corrections, correction{i, j, tc.d[j]})
		}
		r := h.fold()
		expected := 2*m - tc.mul
		if h.unit >= 0 {
			expected--
		}
		if r == nil || r.saved != expected {
			t.Fatal(tc, r, expected)
		}
		for k := range 50 {
			x, mid := make([]int64, b), make([]int64, b*m)
			q := k % b
			var sum, dot int64
			for j, v := range tc.v {
				x[j] = int64(rng.Uint64())
				sum += x[j]
				dot += v * x[j]
			}
			r.forward(mid, x, b, q)
			for j, s := range h.corrections {
				if mid[s.i*b+q] != dot+s.z*x[j] {
					t.Fatal("forward", k, j)
				}
			}
			for i := range m {
				mid[i*b+q] = x[i]
			}
			y := make([]int64, m)
			r.backward(y, mid, b, q, sum)
			for j, s := range h.corrections {
				if y[j] != sum*h.v[j]+s.z*x[s.i] {
					t.Fatal("transpose", k, j)
				}
			}
		}
	}
}

func TestReuseCorrections(t *testing.T) {
	if testing.Short() {
		t.Skip("large positive hierarchy")
	}
	a := sumcases.HiddenHierarchy(6)
	p, err := CompileWith(a, 1296, Options{Search: Minors})
	if err != nil {
		t.Fatal(err)
	}
	original := p.Stats()
	q := p.ReuseCorrections()
	s := q.Stats()
	if p.Stats() != original || s.Multiplies != 44064 || s.SavedMultiplies != 720 || s.SharedTransfers != 144 || s.Additions != 43488 || q.WorkLen() != p.WorkLen() || q.ExpandTransfers().Stats() != p.ExpandTransfers().Stats() {
		t.Fatal(original, s)
	}
	check(t, a, q, 4, true)
	check(t, a, q.ExpandTransfers(), 1, false)
	check(t, a, p, 1, false)
}
