package cutplan

import (
	"math/rand/v2"
	"slices"
	"testing"
)

type edge struct{ i, j int }
type cluster struct {
	rows, cols []int
	weight     int
}
type tree struct {
	v []cluster
	e []edge
}

func initial(d int, labels []int, balanced bool) tree {
	g := tree{v: make([]cluster, 2*d)}
	for i, v := range labels {
		if v < d {
			g.v[i].rows = []int{v}
		} else {
			g.v[i].cols = []int{v - d}
		}
		g.v[i].weight = 1
	}
	var makeTree func(int, int) int
	makeTree = func(l, r int) int {
		if r == l+1 {
			return l
		}
		m := l + 1
		if balanced {
			m = (l + r) / 2
		}
		x, y := makeTree(l, m), makeTree(m, r)
		root := len(g.v)
		g.v = append(g.v, cluster{})
		g.e = append(g.e, edge{x, root}, edge{y, root})
		return root
	}
	makeTree(0, 2*d)
	return g
}
func outside(n int, inside []int) []int {
	out := make([]int, 0, n-len(inside))
	for j := range n {
		if !slices.Contains(inside, j) {
			out = append(out, j)
		}
	}
	return out
}
func (a matrix) gather(ii, jj []int) matrix {
	b := zeros(len(ii), len(jj))
	for i, r := range ii {
		for j, c := range jj {
			b.at(i, j).Set(a.at(r, c))
		}
	}
	return b
}
func (a matrix) scatter(ii, jj []int, b matrix) {
	if len(ii) != b.rows || len(jj) != b.cols {
		panic("scatter shape")
	}
	for i, r := range ii {
		for j, c := range jj {
			a.at(r, c).Set(b.at(i, j))
		}
	}
}
func (c cluster) parts(a matrix) (matrix, matrix, matrix) {
	return a.gather(c.rows, c.cols), a.gather(c.rows, outside(a.cols, c.cols)), a.gather(outside(a.rows, c.rows), c.cols)
}

// Measure both directions across each original edge independently.
func (g tree) width(t *testing.T, a matrix) int {
	width := 0
	var side func(int, int) cluster
	side = func(i, prev int) cluster {
		c := g.v[i]
		for _, e := range g.e {
			if e.i != i && e.j != i {
				continue
			}
			k := e.i + e.j - i
			if k == prev {
				continue
			}
			d := side(k, i)
			c.rows = append(c.rows, d.rows...)
			c.cols = append(c.cols, d.cols...)
		}
		return c
	}
	for _, e := range g.e {
		_, x, y := side(e.i, e.j).parts(a)
		width = max(width, checkRows(t, x)+checkRows(t, y))
	}
	return width
}
func (g tree) degrees(t *testing.T) []int {
	deg := make([]int, len(g.v))
	for _, e := range g.e {
		deg[e.i]++
		deg[e.j]++
	}
	if len(g.v) != len(g.e)+1 || slices.Max(deg) > 3 || len(g.v) > 1 && slices.Min(deg) == 0 {
		t.Fatal("bad tree")
	}
	return deg
}

// With a positive cap, merge a single legal edge. Without a cap,
// choose a maximal matching of legal edges.
func (g tree) contract(t *testing.T, cap int) tree {
	deg := g.degrees(t)
	parent := make([]int, len(g.v))
	for i := range parent {
		parent[i] = i
	}
	taken := make([]bool, len(g.v))
	for _, e := range g.e {
		if deg[e.i]+deg[e.j] > 5 || taken[e.i] || taken[e.j] {
			continue
		}
		if cap > 0 && g.v[e.i].weight+g.v[e.j].weight > cap {
			continue
		}
		parent[e.j] = e.i
		taken[e.i], taken[e.j] = true, true
		if cap > 0 {
			break
		}
	}
	h := tree{}
	id := make([]int, len(g.v))
	for i, k := range parent {
		if i == k {
			id[k] = len(h.v)
			h.v = append(h.v, cluster{})
		}
	}
	for i, q := range g.v {
		p := &h.v[id[parent[i]]]
		p.rows = append(p.rows, q.rows...)
		p.cols = append(p.cols, q.cols...)
		p.weight += q.weight
	}
	for _, e := range g.e {
		i, j := id[parent[e.i]], id[parent[e.j]]
		if i != j {
			h.e = append(h.e, edge{i, j})
		}
	}
	h.degrees(t)
	if cap == 0 && 8*len(h.v) > 7*len(g.v) {
		t.Fatal("slow contraction")
	}
	return h
}

// On both sides use the original physical slots. Retired slots
// remain untouched in all later rounds. A fresh local partial
// permutation occupies a disjoint set of rows and columns.
func verifyTree(t *testing.T, a matrix, g tree) (int, int) {
	n := a.rows
	r := g.width(t, a)
	if r < 1 || r > n {
		t.Fatal("width", r)
	}
	for {
		next := g.contract(t, r)
		if len(next.v) == len(g.v) {
			break
		}
		g = next
	}
	if len(g.v)*r > 32*n {
		t.Fatal("too many initial clusters")
	}
	left, d, right := eye(n), a, eye(n)
	for h := 0; ; h++ {
		p, b, c, q := eye(n), eye(n), eye(n), eye(n)
		var retired []cluster
		movedRows, movedCols := 0, 0
		for i, part := range g.v {
			rows, cols := part.rows, part.cols
			if h == 0 && part.weight > r || max(len(rows), len(cols)) > 6*r {
				t.Fatal("block size")
			}
			movedRows += len(rows)
			movedCols += len(cols)
			v, x, e := part.parts(d)
			z := checkShrink(t, v, x, e)
			if z.inRank+z.outRank > 3*r {
				t.Fatal("lost cut bound")
			}
			checkPairs(t, z.P)
			checkPairs(t, z.R)
			s, u := z.liveOut(), z.liveIn()
			p.scatter(rows, rows, z.P)
			q.scatter(cols, cols, z.R)
			b.scatter(rows, rows, zeros(len(rows), len(rows)))
			b.scatter(rows[:s], rows, z.F)
			c.scatter(cols, cols, zeros(len(cols), len(cols)))
			c.scatter(cols, cols[:u], z.V)
			nr := min(z.M.rows, z.M.cols)
			if !z.M.left(nr).top(nr).equal(eye(nr)) {
				t.Fatal("partial order")
			}
			retired = append(retired, cluster{rows: rows[s : s+nr], cols: cols[u : u+nr]})
			g.v[i].rows, g.v[i].cols = rows[:s], cols[:u]
		}
		if max(movedRows, movedCols) > min(n, 6*r*len(g.v)) {
			t.Fatal("participation")
		}
		d = b.mul(d).mul(c)
		for _, z := range retired {
			d.scatter(z.rows, z.cols, eye(len(z.rows)))
		}
		left, right = left.mul(p), q.mul(right)
		if !left.mul(d).mul(right).equal(a) {
			t.Fatal("lost equality", n, h)
		}
		if len(g.v) == 1 {
			if !isPartial(d) || len(g.v[0].rows)+len(g.v[0].cols) != 0 {
				t.Fatal("center")
			}
			return r, h + 1
		}
		g = g.contract(t, 0)
	}
}

func TestTrees(t *testing.T) {
	rng := rand.New(rand.NewPCG(183, 9))
	cases, levels := 0, 0
	for d := 1; d <= 12; d++ {
		ordered := make([]int, 0, 2*d)
		sum := zeros(d, d)
		for i := range d {
			ordered = append(ordered, i, d+i)
			for j := 0; j <= i; j++ {
				sum.at(i, j).SetInt64(1)
			}
		}
		// A caterpillar can cut between a row and its corresponding
		// column. For inclusive prefix sums put the column first.
		for i := range d {
			ordered[2*i], ordered[2*i+1] = d+i, i
		}
		r, h := verifyTree(t, sum, initial(d, ordered, false))
		if r != 1 {
			t.Fatal("prefix width", r)
		}
		cases++
		levels += h
		for z := range 10 {
			var a matrix
			switch z % 3 {
			case 0:
				a = eye(d)
			case 1:
				a = sample(rng, d, d)
			case 2:
				k := 1 + d/4
				a = sample(rng, d, k).mul(sample(rng, k, d))
			}
			if a.equal(zeros(d, d)) {
				a.at(0, 0).SetInt64(1)
			}
			g := initial(d, rng.Perm(2*d), z%2 == 0)
			rng.Shuffle(len(g.e), func(i, j int) { g.e[i], g.e[j] = g.e[j], g.e[i] })
			_, h := verifyTree(t, a, g)
			cases++
			levels += h
		}
	}
	t.Log("trees", cases, "levels", levels)
}
