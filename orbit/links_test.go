package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate every labeled tree by its Prüfer sequence. Allow
// negative abstract costs to test the graph lemma separately.
func linkOracle(n int, cost func(int, int) int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = 1 << 30
	}
	words := 1
	for j := 1; j < n; j++ {
		words *= n + 1
	}
	deg := make([]int, n+1)
	seq := make([]int, n-1)
	for word := range words {
		for j := range deg {
			deg[j] = 1
		}
		k := word
		for j := range seq {
			seq[j] = k % (n + 1)
			deg[seq[j]]++
			k /= n + 1
		}
		links := n - deg[0]
		total := 0
		for _, v := range seq {
			u := slices.Index(deg, 1)
			total += cost(u, v)
			deg[u]--
			deg[v]--
		}
		u := slices.Index(deg, 1)
		deg[u]--
		total += cost(u, slices.Index(deg, 1))
		out[links] = min(out[links], total)
	}
	return out
}

func checkLinkGraph(t *testing.T, n int, cost func(int, int) int) {
	t.Helper()
	want := linkOracle(n, cost)
	calls := 0
	p := linkCurve(n, func(u, v int) int { calls++; return cost(u, v) })
	if calls != n*(n+1)/2 || !slices.Equal(p.price, want) {
		t.Fatal(n, calls, p, want)
	}
	for k := range n {
		got, roots := 0, 0
		sets := linkSets(n)
		for _, e := range p.tree(k) {
			a, b := sets.root(e.u), sets.root(e.v)
			if a == b || e.cost != cost(e.u, e.v) {
				t.Fatal("edge", e)
			}
			sets.join(a, b)
			got += e.cost
			if e.u == 0 || e.v == 0 {
				roots++
			}
		}
		if got != want[k] || roots != n-k || sets[sets.root(0)] != -n-1 {
			t.Fatal(k, got, want, roots)
		}
	}
}

func TestAllLinkCounts(t *testing.T) {
	r := rand.New(rand.NewPCG(7559, 309))
	for n := 1; n <= 6; n++ {
		var d [7][7]int
		for trial := range 21 {
			for i := 1; i <= n; i++ {
				for j := 0; j < i; j++ {
					v := r.IntN(trial+1) - 3
					d[i][j], d[j][i] = v, v
				}
			}
			checkLinkGraph(t, n, func(i, j int) int { return d[i][j] })
		}
	}
	// Four vertices, three choices for each of the six edge prices.
	for word := range 729 {
		var d [4][4]int
		k := word
		for i := 1; i < 4; i++ {
			for j := 0; j < i; j++ {
				v := k % 3
				k /= 3
				d[i][j], d[j][i] = v, v
			}
		}
		checkLinkGraph(t, 3, func(i, j int) int { return d[i][j] })
	}
}

func TestCompileLinks(t *testing.T) {
	r := rand.New(rand.NewPCG(9113, 601))
	for trial := range 80 {
		m, n := 1+r.IntN(13), 1+r.IntN(5)
		a := make([]int64, m*n)
		for j := range a {
			a[j] = randomWord(r)
		}
		g := r.IntN(min(4, m) + 1)
		var labels []int
		if g > 1 {
			labels = r.Perm(m)
			for i := range labels {
				labels[i] %= g
			}
		}
		no := trial%2 == 0
		extended := append(slices.Clone(a), make([]int64, n*g)...)
		b := slices.Clone(labels)
		if g > 1 {
			for j := range g {
				b = append(b, j)
			}
		}
		costs := make([]int, (n+1)*(n+1))
		for i := range n + 1 {
			for j := 0; j < i; j++ {
				c := 2 * oracleCost(extended, n, b, g, i, j, no)
				if j != 0 {
					c++
				}
				costs[i*(n+1)+j], costs[j*(n+1)+i] = c, c
			}
		}
		want := linkOracle(n, func(i, j int) int { return costs[i*(n+1)+j] })
		x := make([]int64, 4*n)
		for j := range x {
			x[j] = randomWord(r)
		}
		y := oracleAx(a, x, m, n, 4)
		for k := -1; k < n; k++ {
			p, prices, e := CompileLinks(a, m, n, labels, g, k, no)
			j := k
			if k < 0 {
				j = slices.Index(want, slices.Min(want))
			}
			if e != nil || !slices.Equal(prices, want) || p.Stats().RootEdges != n-j ||
				p.Stats().Price != want[j] || p.Stats().Candidates != uint64(n*(n+1)/2) {
				t.Fatal(k, e, prices, want)
			}
			got := make([]int64, m*4)
			if e = p.Mul(got, x, 4, make([]int64, p.WorkLen(4))); e != nil || !slices.Equal(got, y) {
				t.Fatal(k, e)
			}
		}
	}
	for _, k := range []int{-2, 3} {
		if p, price, e := CompileLinks([]int64{1, 2, 3}, 1, 3, nil, 1, k, false); e != ErrShape || p != nil || price != nil {
			t.Fatal(k)
		}
	}
	if _, _, e := CompileLinks([]int64{1, 2, 3}, 1, 3, nil, 2, 1, false); e != ErrShape {
		t.Fatal(e)
	}
}
