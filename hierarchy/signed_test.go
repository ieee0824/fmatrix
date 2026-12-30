package hierarchy

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSignedHidden(t *testing.T) {
	rng := rand.New(rand.NewPCG(132, 483))
	count := 0
	for _, b := range []int{6, 8, 10, 12, 14, 16, 18} {
		m, n := b/2, b*b
		for h := 1; 2*h < m; h++ {
			for rep := range 3 {
				a := sampleWithSigns(b, h, rng, true)
				p, err := CompileWith(a, n, Options{Search: Minors})
				s := p.Stats()
				if err != nil || s.Levels != 1 || s.Multiplies != 2*b*b*b+4*b*(m-1+m*h) {
					t.Fatal(b, h, rep, s, err)
				}
				check(t, a, p, 2, false)
				if rep == 0 {
					check(t, a, p.ExpandTransfers(), 4, true)
					abs := slices.Clone(a)
					for i, x := range abs {
						abs[i] = magnitude(x)
					}
					q, err := CompileWith(abs, n, Options{Search: Votes})
					if err != nil || q.Stats() != s {
						t.Fatal(b, h, rep, s, q.Stats(), err)
					}
					reuse, err := q.Refit(a)
					if err != nil || reuse.Stats() != s {
						t.Fatal(b, rep, h, err)
					}
					check(t, a, reuse, 1, true)
				}
				count++
			}
		}
	}
	t.Log("signed transfer cases", count)
}

func TestSignedFit(t *testing.T) {
	// A 3-by-3 corrected diagonal leaves just one common witness per
	// pair of columns. Two corrupted signs defeat raw sign majority.
	data := []int64{-2, 3, 5, 1, -7, 5, 1, 3, -8}
	attempt := func(raw []int64) (transfer, []int64, bool) {
		m := make([]int64, len(raw))
		neg := make([]bool, len(raw))
		for i, x := range raw {
			m[i] = magnitude(x)
			neg[i] = x < 0
		}
		h, ok := fit(m, 3)
		if ok {
			ok = h.orient(m, neg)
		}
		return h, m, ok
	}
	h, r, ok := attempt(data)
	if !ok || !slices.Equal(r, data) || !slices.Equal(h.v, []int64{1, 3, 5}) || h.corrections[1].z != -10 {
		t.Fatal(h, r)
	}
	data[1] *= -1
	if _, _, ok := attempt(data); ok {
		t.Fatal("inconsistent sign cycle")
	}
	data[1] *= -1
	data[0] = -math.MaxInt64
	if _, _, ok := attempt(data); ok {
		t.Fatal("unrepresentable magnitude of correction")
	}
	if usable([]int64{0}) || usable([]int64{math.MinInt64}) || !usable([]int64{math.MaxInt64, -3}) {
		t.Fatal("input range")
	}
}

func TestSignedRejectAndFallback(t *testing.T) {
	rng := rand.New(rand.NewPCG(132, 47))
	a := sampleWithSigns(8, 1, rng, true)
	p, err := Compile(a, 64)
	if err != nil || p.Stats().Levels != 1 {
		t.Fatal(p.Stats(), err)
	}
	original := a[123]
	for _, x := range []int64{0, math.MinInt64, -original} {
		a[123] = x
		if _, err := p.Refit(a); err != ErrStructure {
			t.Fatal(err)
		}
		leaf, err := Compile(a, 64)
		if err != nil || leaf.Stats().Levels != 0 {
			t.Fatal(leaf.Stats(), err)
		}
		check(t, a, leaf, 2, false)
	}
}
