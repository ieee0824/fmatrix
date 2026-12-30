package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRadiusSweep(t *testing.T) {
	r := rand.New(rand.NewPCG(3483, 411))
	for trial := range 512 {
		n, m := 1+r.IntN(43), 1+r.IntN(31)
		s := newRadiusSweep(m, n)
		for turn := range 2 {
			s.reset()
			type source struct{ low, start, count int }
			entries := make([]source, m)
			for i := range entries {
				start := r.IntN(n + 1)
				if i == 0 {
					start = 0
				}
				entries[i] = source{r.IntN(start + 1), start, 1 + r.IntN(7)}
				z := entries[i]
				s.add(i, z.low, z.start, z.count)
			}
			start := r.IntN(n + 1)
			low, mult := r.IntN(start+1), 1+r.IntN(3)
			sum := make([]int64, n)
			fee := make([]int, n)
			s.accumulate(low, start, mult, sum, fee)
			var distance []int
			for k := range n {
				f := max(low, start-k)
				distance = distance[:0]
				for _, e := range entries {
					for range e.count {
						distance = append(distance, max(e.low, e.start-k))
					}
				}
				slices.Sort(distance)
				best, cost := int64(2*f)*radiusUnit, 2*f
				for j, d := range distance {
					cost += d
					best = min(best, int64(cost)*radiusUnit/int64(j+1))
				}
				if fee[k] != mult*f || sum[k] != int64(mult)*best {
					t.Fatal(trial, turn, k, entries, fee[k], sum[k], best)
				}
			}
		}
	}
}

func TestIdenticalLinks(t *testing.T) {
	for n := 1; n <= 25; n++ {
		const m = 7
		a := make([]int64, m*n)
		for j := range a {
			a[j] = 1
		}
		p, e := LinkBounds(a, m, n, false)
		if e != nil || len(p) != n {
			t.Fatal(n, e)
		}
		for k, v := range p {
			want := 2*n - k
			if v.Lower != want || v.RowLower != want || v.PlainTerms != (n-k)*m || v.EdgeTerms != n-k {
				t.Fatal(n, k, v, want)
			}
		}
	}
	if _, e := LinkBounds(nil, 1, 1, false); e != ErrShape {
		t.Fatal(e)
	}
}

// Compare every link budget against all partitions, with virtual
// observations represented explicitly and a Prüfer tree oracle.
func boundOracle(a []int64, m, n int, no bool) []int {
	ans := make([]int, n)
	for k := range ans {
		ans[k] = 2*m*n + n
	}
	labels := make([]int, m)
	var visit func(int, int)
	visit = func(i, g int) {
		if i != m {
			for j := 0; j <= g; j++ {
				labels[i] = j
				visit(i+1, max(g, j+1))
			}
			return
		}
		b := append(slices.Clone(a), make([]int64, n*g)...)
		lab := slices.Clone(labels)
		for j := range g {
			lab = append(lab, j)
		}
		size := n + 1
		cost := make([]int, size*size)
		for u := 1; u <= n; u++ {
			for v := 0; v < u; v++ {
				x := 2 * oracleCost(b, n, lab, g, u, v, no)
				if v > 0 {
					x++
				}
				cost[u*size+v], cost[v*size+u] = x, x
			}
		}
		best := linkOracle(n, func(u, v int) int { return cost[u*size+v] })
		for k, v := range best {
			ans[k] = min(ans[k], v)
		}
	}
	visit(0, 0)
	return ans
}

func TestLinkBounds(t *testing.T) {
	r := rand.New(rand.NewPCG(159, 18))
	tested := 0
	for trial := range 144 {
		m, n := 1+r.IntN(5), 1+r.IntN(4)
		a := make([]int64, m*n)
		for j := range a {
			a[j] = randomWord(r)
		}
		if trial%3 == 1 && m > 1 {
			copy(a[n:], a[:n])
		}
		for _, no := range []bool{false, true} {
			opt := boundOracle(a, m, n, no)
			v, e := LinkBounds(a, m, n, no)
			if e != nil {
				t.Fatal(e)
			}
			for k, p := range v {
				if p.Lower > opt[k] || p.Lower < 2*p.EdgeTerms+k || p.RowLower > p.Lower ||
					(p.Lower-k)%2 != 0 || p.PlainTerms*2+k < opt[k] {
					t.Fatal(trial, k, p, opt, a)
				}
				tested++
			}
		}
	}
	t.Log(tested)
}
