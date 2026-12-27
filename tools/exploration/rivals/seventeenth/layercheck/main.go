package main

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
)

type tally struct {
	pairs, matches, layers, shorter, states int
}

// q can be k itself (zero leaves) or a separate initial core.
func (a *tally) compare(g, k, q profile, leaves []int) {
	if !compatible(g, k) {
		panic("need hypothesis 28")
	}
	byLayers, size := zeta(g, k)
	if byLayers != subsets(g, k) || byLayers != linear(g, q, leaves) {
		panic("different answers for 29, 30 and zeta")
	}
	a.pairs++
	a.states += size
	if injection(g, k) {
		if !byLayers {
			panic("injection violates 29")
		}
		a.matches++
	}
	if byLayers {
		if k.depth > g.depth {
			panic("transfer raised distance")
		}
		a.layers++
	}
	if k.depth <= g.depth {
		a.shorter++
	}
}

func (a tally) print(name string, r, n, graphs, profiles int) {
	fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
		name, r, n, graphs, profiles, a.pairs, a.matches, a.layers, a.shorter, a.states)
}

// All labelled connected graphs of the chosen order. No quotient by
// permutations of the red vertices, only by equality of distance data.
func exhaustive(r, n int) tally {
	list := []profile{}
	found := make(map[[maxNodes]vector]int)
	graphs := 0
	for mask := 0; mask < 1<<(n*(n-1)/2); mask++ {
		if bits.OnesCount(uint(mask)) < n-1 {
			continue
		}
		g := graph{r: r, n: n}
		e := 0
		for i := range n {
			for j := 0; j < i; j++ {
				if mask>>e&1 != 0 {
					g.connect(i, j)
				}
				e++
			}
		}
		p, ok := g.profile()
		if !ok {
			continue
		}
		graphs++
		key := p.key()
		if d, ok := found[key]; ok {
			if d != p.depth {
				panic("profile lost a distance")
			}
		} else {
			found[key] = p.depth
			list = append(list, p)
		}
	}
	var a tally
	for _, g := range list {
		for _, k := range list {
			if compatible(g, k) {
				a.compare(g, k, k, make([]int, n))
			}
		}
	}
	a.print("labelled", r, n, graphs, len(list))
	return a
}

func strict() {
	g := graph{r: 2, n: 4}
	g.connect(0, 1)
	g.connect(0, 2)
	g.connect(1, 2)
	g.connect(2, 3)
	q := graph{r: 2, n: 2}
	q.connect(0, 1)
	k := q.attach([]int{1, 1})
	old, newer := g.must(), k.must()
	var a, b tally
	a.compare(old, newer, q.must(), []int{1, 1})
	b.compare(newer, old, old, make([]int, 4))
	if a.layers != 1 || a.matches != 0 || b.layers != 0 ||
		above(newer.blue, vector{2, 2}) != 0 || above(old.blue, vector{2, 2}) != 1 {
		panic("strict example changed")
	}
}

// A common random tree guarantees connectivity. Adding edges to Q can
// only decrease red distances; old and new leaves need not correspond.
func randomLeaves(r int, rng *rand.Rand) {
	var a tally
	for trial := 0; trial < 500; trial++ {
		n := r + rng.IntN(9-r)
		g := graph{r: r, n: n}
		for i := 1; i < n; i++ {
			g.connect(i, rng.IntN(i))
		}
		q := g
		for range rng.IntN(n + 1) {
			x := 1 + rng.IntN(n-1)
			q.connect(x, rng.IntN(x))
		}
		slots := func() []int {
			c := make([]int, n)
			for range rng.IntN(11 - n) {
				c[rng.IntN(n)]++
			}
			return c
		}
		old, newer := slots(), slots()
		a.compare(g.attach(old).must(), q.attach(newer).must(), q.must(), newer)
	}
	a.print("leaf-pairs", r, 0, 0, 0)
}

// Check the two largest example boxes without enumerating nearby subsets.
// Red distances are genuine path and star metrics. The test vectors are
// synthetic integer points in the ambient box, including non-Lipschitz ones.
func large(rng *rand.Rand) {
	const r = 8
	var cap vector
	sample := make([]vector, 128)
	for x := range r {
		cap[x] = 14
		for i := range sample {
			sample[i][x] = uint8(1 + rng.IntN(14))
		}
	}
	for _, name := range []string{"star", "path"} {
		q := graph{r: r, n: r}
		if name == "star" {
			q.n++
			for x := range r {
				q.connect(x, r)
			}
		} else {
			for x := 1; x < r; x++ {
				q.connect(x, x-1)
			}
		}
		l := makeLattice(q.must().red, cap)
		n := len(l.states)
		if name == "star" && n != 75916 || name == "path" && n > 30618 {
			panic("bad lattice size")
		}
		l.sum(sample)
		high := make([]vector, len(sample))
		for i := range high {
			high[i] = l.states[rng.IntN(n)]
		}
		l.sum(high)
		tally{states: n}.print(name, r, q.n, 0, 0)
	}
}

func main() {
	strict()
	fmt.Println("family,red,n,graphs,profiles,pairs,injection,layer,distance,states")
	rng := rand.New(rand.NewPCG(715, 20261227))
	for r := 2; r <= 4; r++ {
		for n := r + 1; n <= 5; n++ {
			exhaustive(r, n)
		}
	}
	for r := 2; r <= 8; r++ {
		randomLeaves(r, rng)
	}
	large(rng)
}
