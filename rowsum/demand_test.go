package rowsum

import (
	"math/bits"
	"testing"
)

// Independent small oracle: choose any dictionary of nonsingletons.
// Each definition is a minimum-cardinality disjoint cover by smaller
// dictionary members or atoms. A requested dictionary member costs
// zero extra. Redundant definitions cannot lower the optimum.
type dictionary4 struct {
	setup counts
	extra [16]int
}

func dictionaries4() []dictionary4 {
	var bit [16]int
	n := 0
	for x := 1; x < 16; x++ {
		if x&(x-1) != 0 {
			bit[x] = 1 << n
			n++
		}
	}
	all := make([]dictionary4, 1<<n)
	for i := range all {
		d := &all[i]
		for x := 1; x < 16; x++ {
			k := bits.OnesCount(uint(x)) - 1
			for a := (x - 1) & x; a > x/2; a = (a - 1) & x {
				k = min(k, 1+d.extra[a]+d.extra[x^a])
			}
			if i&bit[x] != 0 {
				d.setup.adds += k
				d.setup.kept++
			} else {
				d.extra[x] = k
			}
		}
	}
	return all
}

func frontier4(all []dictionary4, rows []int) (best [12]int) {
	for j := range best {
		best[j] = int(^uint(0) >> 1)
	}
	for i := range all {
		def := &all[i]
		k := def.setup.adds
		for _, x := range rows {
			k += def.extra[x]
		}
		h := def.setup.kept
		best[h] = min(best[h], k)
	}
	return best
}

func minimum4(all [12]int, p Prices) counts {
	best := counts{adds: all[0]}
	for h, d := range all {
		c := counts{d, h}
		if p.less(c, best) {
			best = c
		}
	}
	return best
}

func testDemand(t *testing.T, all []dictionary4, rows []int, prices ...Prices) {
	t.Helper()
	a := fromMasks(rows, 4)
	v, u, rev, _, ok := adjacent(a, 1<<30)
	if !ok {
		t.Fatal("neighbours")
	}
	if rev {
		v = u
	}
	left := int64(1 << 27)
	d, ok := demandSets(v, 4, &left)
	if !ok {
		t.Fatal("sets")
	}
	best := frontier4(all, rows)
	for _, p := range prices {
		var w demandWork
		value, path, done := d.minimize(p, &left, &w)
		want := minimum4(best, p)
		if value != want || !done {
			t.Fatal("cost", rows, p, value, want, done, w)
		}
		c := d.build(path)
		checkCircuit(t, c, 4, rows, want.adds)
		if actual := tally(c); actual != want {
			t.Fatal("D,H", rows, p, actual, want)
		}
	}
}

func TestDemand4(t *testing.T) {
	all := dictionaries4()
	f := allFour()
	prices := []Prices{{1, 0}, {3, 1}, {2, 1}, {3, 2}, {1, 1}, {2, 3}, {1, 2}, {3, 7}, {1, 3}, {1, 4}, {1, 5}, {1, ^uint32(0)}}
	count := 0
	var rows [4]int
	var rec func(int, int)
	rec = func(i, low int) {
		if i < 4 {
			for x := low; x < 16; x++ {
				rows[i] = x
				rec(i+1, x)
			}
			return
		}
		count++
		testDemand(t, all, rows[:], prices...)
		v := frontier4(all, rows[:])
		best := minimum4(v, Prices{1, 0})
		few := minimum4(v, Prices{1, 1})
		if f.cost(rows[:]) != best.adds || best.adds+best.kept != few.adds+few.kept {
			t.Fatal(rows, best, few)
		}
	}
	rec(0, 0)
	if count != 3876 {
		t.Fatal(count)
	}
	t.Log(count, "nondecreasing row lists", len(prices), "prices", len(all), "dictionaries")
	for _, caseRows := range [][]int{{3, 3, 5, 10, 15}, {6, 7, 10, 11, 12, 13, 15}} {
		testDemand(t, all, caseRows, prices...)
		v := frontier4(all, caseRows)
		best := minimum4(v, Prices{1, 0})
		few := minimum4(v, Prices{1, 1})
		if best.adds+1 != few.adds || best.kept != few.kept+2 {
			t.Fatal(caseRows, best, few)
		}
		t.Log("incompatible optima", caseRows, best, few)
	}
}

func TestRootsSaturateFrontier(t *testing.T) {
	// Every proper non-singleton subset is already requested thrice.
	g := fromMasks([]int{7, 3, 3, 3, 5, 5, 5, 6, 6, 6}, 3)
	r, a, rev, _, _ := adjacent(g, 1<<30)
	if rev {
		r = a
	}
	left := int64(1 << 16)
	d, ok := demandSets(r, 3, &left)
	if !ok {
		t.Fatal("budget")
	}
	for _, p := range []Prices{{1, 0}, {2, 1}, {1, 1}, {1, 2}} {
		var w demandWork
		got, path, ok := d.minimize(p, &left, &w)
		if !ok || tally(d.build(path)) != got {
			t.Fatal(p, got, w)
		}
		if p.Shared <= p.Add && (w.width != 0 || w.peak != 1 || got != (counts{4, 3})) {
			t.Fatal("saturation", p, got, w)
		}
		if p.Shared > p.Add && (w.width == 0 || got != (counts{8, 1})) {
			t.Fatal("below saturation", p, got, w)
		}
	}
}
