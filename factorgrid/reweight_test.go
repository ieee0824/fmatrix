package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Each state gcd comes from an independent scan of every path.
// Then move actual integer factors over fully materialized tables
// and deduplicate them by comparing every entry.
func scanPrices(t *testing.T, d core, l Layout) ([]transitions, int) {
	p := Matrix{h: l.Height, w: l.Width, stages: make([]stage, len(l.Axes))}
	p.build(d, l.Axes, false)
	all := make([]transitions, len(p.stages))
	ops := 0
	for i, s := range p.stages {
		r, c := s.Rows, s.Cols
		count := s.prefix * s.suffix
		ops += count * r * (2*c - 1)
		left, right := make([]uint64, count*c), make([]uint64, count*r)
		for x := range l.Height {
			out := x / (l.Height / (s.prefix * r))
			for y := range l.Width {
				base := out/r*s.suffix + y%s.suffix
				u, v := base*c+y/s.suffix%c, base*r+out%r
				a := d.at(x, y)
				left[u] = gcd(left[u], a)
				right[v] = gcd(right[v], a)
			}
		}
		for a := range 2 {
			for b := range 2 {
				var unique [][]uint64
				valid := true
			table:
				for pos := range count {
					x := make([]uint64, r*c)
					for h := range r {
						for j := range c {
							val := uint64(s.coeff[(pos*r+h)*c+j])
							if b == 1 {
								val *= right[pos*r+h]
							}
							if a == 1 {
								div := left[pos*c+j]
								if val%div != 0 {
									valid = false
									break table
								}
								val /= div
							}
							x[h*c+j] = val
						}
					}
					for _, y := range unique {
						if slices.Equal(x, y) {
							continue table
						}
					}
					unique = append(unique, x)
				}
				if !valid {
					if a != 1 || b != 0 {
						t.Fatal("unexpected noninteger edge")
					}
					all[i][a][b] = forbidden
				} else {
					_, all[i][a][b] = layoutCost(r*c, count, len(unique))
				}
			}
		}
	}
	return all, ops
}

func scanBits(cost []transitions) (best uint64, ways int) {
	best = forbidden
	for mask := range 1 << max(0, len(cost)-1) {
		v := uint64(0)
		for i, c := range cost {
			x := c[(mask<<1)>>i&1][mask>>i&1]
			if x == forbidden {
				v = x
				break
			}
			v += x
		}
		best = min(best, v)
		if v != forbidden {
			ways++
		}
	}
	return
}

func measuredGrid(rng *rand.Rand, axes []Axis) ([]int64, int, int) {
	m, n := 1, 1
	for _, g := range axes {
		m *= g.Rows
		n *= g.Cols
	}
	a := make([]int64, m*n)
	rows, cols := rng.Perm(m), rng.Perm(n)
	for j, z := range cols {
		w := int64(1 + rng.IntN(8))
		if j%3 == 1 {
			w = -w
		}
		for i, x := range rows {
			h, u, v := 0, x, z
			for _, g := range axes {
				r, c := g.Rows-1, g.Cols-1
				div := int(gcd(uint64(r), uint64(c)))
				dist := int(abs(int64(u%g.Rows*c - v%g.Cols*r)))
				h += (r*c - dist) / div
				u /= g.Rows
				v /= g.Cols
			}
			t := int64(1 + i%3)
			if i%2 == 0 {
				t = -t
			}
			a[i*n+j] = (t * w) << h
		}
	}
	return a, m, n
}

func checkDirections(t *testing.T, rng *rand.Rand, a []int64, m, n int) (saved, blocked, switches int) {
	t.Helper()
	l, err := Analyze(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := source(a, m, n)
	_, d := strip(v, l)
	c := newCrossing(max(l.Height, l.Width))
	costs, _ := scanPrices(t, d, l)
	for i, w := range windows(l) {
		c.direct(d, w)
		got := c.prices()
		if got != costs[i] {
			t.Fatal("gcd prices", l.Axes, i, got, costs[i])
		}
		if got[1][0] == forbidden {
			blocked++
		}
	}
	path, best := directions(costs)
	want, _ := scanBits(costs)
	if best != want {
		t.Fatal("bit optimum", path, best, want)
	}
	plain, err := CompileShared(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	p, err := CompileReweighted(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	checkApplication(t, a, m, n, rng, p)
	checkPaths(t, a, m, n, p)
	f, g := plain.Stats(), p.Stats()
	if uint64(8*g.Coefficients+g.IndexBytes) != best || p.WorkLen() != plain.WorkLen() ||
		p.RetainedBytes() > plain.RetainedBytes() || f.Multiplies != g.Multiplies || f.Additions != g.Additions {
		t.Fatal("payload", l.Axes, path, best, f, g)
	}
	if p.RetainedBytes() < plain.RetainedBytes() {
		saved++
	}
	reverse := uint64(0)
	for _, c := range costs {
		reverse += c[1][1]
	}
	if best < reverse && saved != 0 {
		switches++
	}
	return
}

func TestDirections(t *testing.T) {
	rng := rand.New(rand.NewPCG(221, 1))
	saved, blocked, switches := 0, 0, 0
	for _, axes := range [][]Axis{
		{{3, 5}, {3, 3}, {4, 3}},
		{{3, 3}, {3, 3}, {3, 3}},
		{{5, 5}, {5, 5}},
		{{2, 4}, {2, 4}, {4, 2}, {4, 2}},
	} {
		for range 64 {
			a, m, n := measuredGrid(rng, axes)
			x, y, z := checkDirections(t, rng, a, m, n)
			saved += x
			blocked += y
			switches += z
		}
	}
	t.Log("256 frequency tables, saved, blocked edges, beating both directions", saved, blocked, switches)
	if min(saved, blocked, switches) == 0 {
		t.Fatal("missing cases")
	}
	for range 20 {
		a, m, n := planted(rng, []Axis{{3, 2}, {3, 4}, {2, 3}}, 3, 2)
		checkDirections(t, rng, a, m, n)
	}
	for _, a := range [][]int64{
		{math.MinInt64, -1, -3, -1, -1, -2, -3, -2, -1, -2, -3, -2, -2, -4, -6, -4},
		{1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4},
	} {
		checkDirections(t, rng, a, 4, 4)
	}
	if _, err := CompileReweighted([]int64{0}, 1, 1); err != ErrSign {
		t.Fatal(err)
	}
}
