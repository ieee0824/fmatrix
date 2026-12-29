package rowsum

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/sumcases"
)

func solveLibrary(t *testing.T, a relation, p Prices) (counts, bitWork) {
	t.Helper()
	r, x, rev, _, _ := adjacent(a, 1<<40)
	if rev {
		r, x = x, r
	}
	left := int64(1 << 28)
	b, ok := collectWords(r, x, p, &left)
	if !ok {
		t.Fatal("candidates", a, p)
	}
	var w bitWork
	value, selected, ok := b.selectWords(r, p, &left, &w)
	if !ok {
		t.Fatal("bit budget", a, p, w)
	}
	c := b.build(r, a.cols, selected)
	if z := tally(c); z != value {
		t.Fatal("pricing", a, p, value, z)
	}
	if a.cols < 31 {
		checkCircuit(t, c, a.cols, masksOf(a), value.adds)
	}
	return value, w
}

func TestDictionarySelection(t *testing.T) {
	lib := dictionaries4()
	prices := []Prices{{1, 0}, {3, 1}, {2, 1}, {1, 1}, {2, 3}, {1, 2}, {1, 4}}
	var rows [4]int
	count := 0
	var rec func(int, int)
	rec = func(i, lo int) {
		if i < 4 {
			for j := lo; j < 16; j++ {
				rows[i] = j
				rec(i+1, j)
			}
			return
		}
		tab := frontier4(lib, rows[:])
		for _, p := range prices {
			want := minimum4(tab, p)
			v, _ := solveLibrary(t, fromMasks(rows[:], 4), p)
			if want != v {
				t.Fatal("minimum", rows, p, want, v)
			}
			count++
		}
	}
	rec(0, 0)
	t.Log("all small dictionaries", count)
	rng := rand.New(rand.NewPCG(8901, 20261229))
	for trial := range 1200 {
		k, m := 5+rng.IntN(7), 3+rng.IntN(8)
		rows := make([]int, m)
		for i := range rows {
			for j := rng.IntN(5); j > 0; j-- {
				rows[i] |= 1 << rng.IntN(k)
			}
		}
		p := prices[trial%len(prices)]
		a := fromMasks(rows, k)
		r, x, rev, _, _ := adjacent(a, 1<<30)
		if rev {
			r = x
		}
		left := int64(1 << 20)
		d, ok := demandSets(r, k, &left)
		if !ok {
			t.Fatal("sets", rows)
		}
		ref, _, ok := d.minimize(p, &left, &demandWork{})
		if ok {
			want, _ := solveLibrary(t, a, p)
			if ref != want {
				t.Fatal(trial, p, ref, want, rows)
			}
		}
	}
}

func TestLibraryHandlesLongSupports(t *testing.T) {
	// Each long output shares only a pair with all other outputs.
	a := relation{rows: 7, cols: 2 + 7*500}
	for y := range a.rows {
		a.edges = append(a.edges, edge{y, 0}, edge{y, 1})
		for x := range 500 {
			a.edges = append(a.edges, edge{y, 2 + y*500 + x})
		}
	}
	value, w := solveLibrary(t, a, Prices{1, 1})
	if value != (counts{3501, 1}) || w.width != 1 {
		t.Fatal(value, w)
	}
	for _, n := range []int{3, 100, 1000} {
		g := sumcases.Cycle(n, 2, 1)
		a := relation{rows: g.Rows(), cols: g.K}
		for y := range a.rows {
			for _, x := range g.Row(y) {
				a.edges = append(a.edges, edge{y, x})
			}
		}
		v, w := solveLibrary(t, a, Prices{1, 1})
		if v != (counts{8 * n, n}) || w.width > 4 {
			t.Fatal(n, v, w)
		}
		t.Log("cycle", n, v, "live words", w.width, "states", w.states)
	}
}
