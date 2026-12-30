package orbit

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Enumerate all candidates where at least one row or shift has
// charge zero or one. All other centers cost twice the group size.
func directUnits(v []int64) (int64, int) {
	var best int64
	charge, terms := 2*len(v)+1, len(v)+1
	for _, a := range v {
		for _, c := range []int64{a - 1, a, a + 1} {
			total, count := 0, 0
			for _, x := range v {
				if x == c {
					continue
				}
				count++
				total++
				if x-c != 1 && x-c != -1 {
					total++
				}
			}
			if total < charge || total == charge && (count < terms || count == terms && uint64(c) < uint64(best)) {
				best, charge, terms = c, total, count
			}
		}
	}
	return best, charge
}

func TestUnitMode(t *testing.T) {
	w := compiler{modeIDs: make([]int, 128), keys: make([]uint64, 128), tmp: make([]int, 128)}
	check := func(v []int64) {
		for i, x := range v {
			w.keys[i] = uint64(x)
		}
		x, d := w.unitMode(len(v))
		y, e := directUnits(v)
		if x != y || d != e {
			t.Fatal(v, x, d, y, e)
		}
	}
	values := []int64{math.MinInt64, math.MinInt64 + 1, -2, -1, 0, 1, 2, 3, math.MaxInt64 - 1, math.MaxInt64}
	var gen func([]int64, int, int)
	gen = func(v []int64, j, left int) {
		check(v)
		if left == 0 {
			return
		}
		for k := j; k < len(values); k++ {
			gen(append(v, values[k]), k, left-1)
		}
	}
	gen([]int64{0}, 0, 6)
	rng := rand.New(rand.NewPCG(22, 46))
	for range 160 {
		v := make([]int64, 20+rng.IntN(100))
		for i := range v {
			v[i] = randomWord(rng)
		}
		check(v)
	}
}

func unitGraph(a []int64, m, n int, groups []int, g int, no bool) int {
	at := func(i, u int) int64 {
		if u == 0 {
			return 0
		}
		return a[i*n+u-1]
	}
	weight := make([][]int, n+1)
	for j := range weight {
		weight[j] = make([]int, n+1)
	}
	for u := 0; u < n; u++ {
		for v := u + 1; v <= n; v++ {
			best := 2*m + 2
			for _, sgn := range []int64{1, -1} {
				if sgn < 0 && (no || u == 0) {
					continue
				}
				d := make([][]int64, g)
				for i := range d {
					d[i] = []int64{0}
				}
				cost := 0
				for i := range m {
					z := at(i, v) - sgn*at(i, u)
					if g == 0 {
						if z != 0 {
							cost++
							if z != 1 && z != -1 {
								cost++
							}
						}
					} else {
						k := 0
						if g > 1 {
							k = groups[i]
						}
						d[k] = append(d[k], z)
					}
				}
				for _, z := range d {
					_, c := directUnits(z)
					cost += c
				}
				if u > 0 {
					cost++
				}
				best = min(best, cost)
			}
			weight[u][v], weight[v][u] = best, best
		}
	}
	out := 0
	for cutoff := 0; cutoff <= 2*m; cutoff++ {
		seen := make([]bool, n+1)
		var flood func(int)
		flood = func(i int) {
			seen[i] = true
			for j, z := range weight[i] {
				if !seen[j] && z <= cutoff {
					flood(j)
				}
			}
		}
		for v := range weight {
			if !seen[v] {
				if v != 0 {
					out++
				}
				flood(v)
			}
		}
	}
	return out
}

func TestUnitTrees(t *testing.T) {
	rng := rand.New(rand.NewPCG(31316, 19087))
	for z := range 84 {
		m, n := 1+rng.IntN(12), 1+rng.IntN(9)
		g := rng.IntN(min(m+1, 5))
		var lab []int
		if g > 1 {
			lab = rng.Perm(m)
			for i := range lab {
				lab[i] %= g
			}
		}
		a := make([]int64, m*n)
		star := 0
		for i := range a {
			a[i] = randomWord(rng)
			star += unitCost(a[i])
		}
		no := z%3 == 0
		best := unitGraph(a, m, n, lab, g, no)
		for _, search := range []Search{Exact, Refit, Neighbors, Complete} {
			p, e := CompileUnits(a, m, n, lab, g, UnitOptions{Search: search, Seed: uint64(z), NoSigns: no})
			if e != nil {
				t.Fatal(e)
			}
			mul, add := p.Operations()
			if v := mul + add; v < best || v > star || search == Exact && v != best {
				t.Fatal(z, search, v, best, star)
			}
			if z%8 == 0 || search == Exact {
				checkPackProduct(t, p, a, rng)
			}
		}
		r, e := CompileGroups(a, m, n, lab, g, Options{Search: Exact, NoSigns: no, Objective: Arithmetic})
		if e != nil {
			t.Fatal(e)
		}
		times, adds := r.Pack().Operations()
		if v := times + adds; v < best || v > 2*best {
			t.Fatal("inconsistent proxy", v, best)
		}
	}
	for _, o := range []UnitOptions{{Search: SparseExact}, {Search: Exact, Passes: 2}, {Passes: -1}} {
		p, e := CompileUnits([]int64{0}, 1, 1, nil, 0, o)
		if p != nil || e != ErrShape {
			t.Fatal(o)
		}
	}
}

func TestUnitStrictChoice(t *testing.T) {
	a := []int64{0, 0, 1, 1, 2, 2, 2}
	p, e := Compile(a, len(a), 1, Options{Search: Exact, Objective: Arithmetic})
	if e != nil {
		t.Fatal(e)
	}
	plain, adds := p.Pack().Operations()
	q, e := CompileUnits(a, len(a), 1, nil, 1, UnitOptions{Search: Exact})
	if e != nil {
		t.Fatal(e)
	}
	actual, cost := q.Operations()
	if plain+adds != 8 || actual != 0 || cost != 6 {
		t.Fatal(plain, adds, actual, cost)
	}
}
