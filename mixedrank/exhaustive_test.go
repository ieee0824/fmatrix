//go:build exhaustive

package mixedrank

import "testing"

func TestAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	need, changed := 0, 0
	var delta [9]int
	for i := 0; i < 1<<16; i++ {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		want := bruteSplit(a, d)
		s, w, err := Assign(a, d, Options{Mode: Exact})
		if err != nil {
			t.Fatal(i, err)
		}
		p, z, err := Compile(a, d, s)
		if err != nil || z.Rank != want.rank || !z.OptimalRank() || z.Lower > want.cost || w.RankCeiling != z.Rank {
			t.Fatal(i, z, w, want)
		}
		checkField(t, p, d, a)
		if w.Augments > 0 {
			need++
		}
		if z.Multiplies > want.cost {
			changed++
		}
		delta[w.Augments]++
	}
	t.Log("4x4 optima", 1<<16, "needing exchanges", need, delta, "nonminimal price", changed)
}

func TestPricesAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	tight, certified, improved, extra := 0, 0, 0, 0
	for i := 0; i < 1<<16; i++ {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		opt := bruteSplit(a, d)
		p := checkCost(t, a, d, Exact, 0)
		if p.Cost == opt.cost {
			tight++
		}
		if p.Optimal() {
			certified++
		}
		if p.Cost < p.StartCost {
			improved++
		}
		if p.Rank > opt.rank {
			extra++
		}
	}
	t.Log("price cases", 1<<16, "at minimum", tight, "certified", certified, "improved", improved, "raised rank", extra)
}
