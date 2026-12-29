package rowsum

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Original solver settings, shared with the independent oracles.
func solve(a relation, budget *int64, s *Stats) circuit {
	p := planner{Options{WedgeBudget: *budget}, s}
	c := p.solve(a, true)
	*budget = p.left.WedgeBudget
	return c
}

// Enumerate every family of gates on four inputs. Feasibility means
// each member is made of two available disjoint proper subsets. Check
// all supersets of the targets, without reductions or order constraints.
type enum4 struct {
	bit  [16]int
	best []int
}

func allFour() enum4 {
	var o enum4
	n := 1
	for x := 1; x < 16; x++ {
		if x&(x-1) != 0 {
			o.bit[x] = n
			n *= 2
		}
	}
	o.best = make([]int, n)
	for set := n - 1; set >= 0; set-- {
		feasible := true
		o.best[set] = 16
		for x, b := range o.bit {
			if b == 0 {
				continue
			}
			if set&b == 0 {
				o.best[set] = min(o.best[set], o.best[set|b])
				continue
			}
			found := false
			for l := (x - 1) & x; l > 0; l = (l - 1) & x {
				if (o.bit[l]|o.bit[x^l])&^set == 0 {
					found = true
					break
				}
			}
			feasible = feasible && found
		}
		if feasible {
			o.best[set] = bits.OnesCount(uint(set))
		}
	}
	return o
}
func (o enum4) cost(rows []int) int {
	set := 0
	for _, x := range rows {
		set |= o.bit[x]
	}
	return o.best[set]
}

func fromMasks(rows []int, k int) relation {
	a := relation{rows: len(rows), cols: k}
	for r, u := range rows {
		for j := range k {
			if u>>j&1 != 0 {
				a.edges = append(a.edges, edge{r, j})
			}
		}
	}
	return a
}

// Execute with formal inputs and reject a repeated atom at any gate.
func checkCircuit(t *testing.T, c circuit, k int, rows []int, want int) {
	t.Helper()
	if c.inputs != k || len(c.out) != len(rows) || c.lower < 0 || c.lower > want || len(c.sums) < want {
		t.Fatalf("bounds on %v k=%d: [%d,%d] excludes %d: %+v", rows, k, c.lower, len(c.sums), want, c)
	}
	refs := make([]int, 1+k+len(c.sums))
	live := make([]bool, len(refs))
	for j := range k {
		refs[j+1] = 1 << j
	}
	for i, e := range c.sums {
		pos := 1 + k + i
		if e.a == 0 || e.b == 0 || int(e.a) >= pos || int(e.b) >= pos || refs[e.a]&refs[e.b] != 0 {
			t.Fatal(rows, pos, e, c)
		}
		refs[pos] = refs[e.a] | refs[e.b]
		live[e.a], live[e.b] = true, true
	}
	for i, x := range c.out {
		if refs[x] != rows[i] {
			t.Fatal(rows, i, x, refs[x], c)
		}
		live[x] = true
	}
	for _, used := range live[k+1:] {
		if !used {
			t.Fatal("dead gate", c)
		}
	}
}

// Verify the rectangle formula even on unreduced inputs with twins,
// singleton edges and zero rows. Compute each part's true cost.
func checkSplit(t *testing.T, o enum4, a relation, want int) {
	t.Helper()
	var s Stats
	budget := int64(1 << 20)
	p := rectangles(a, &budget, &s)
	masks := make([]int, a.rows)
	total := 0
	used := make([]bool, a.rows)
	for root, n := range p.parent {
		if n >= 0 {
			continue
		}
		clear(masks)
		for i, e := range a.edges {
			if p.root(i) != root {
				continue
			}
			if masks[e.row] == 0 && used[e.row] {
				total++
			}
			used[e.row] = true
			masks[e.row] |= 1 << e.col
		}
		total += o.cost(masks)
	}
	if total != want {
		t.Fatal("rectangle identity", a, p, total, want)
	}
}
func TestAllFour(t *testing.T) {
	o := allFour()
	var hits, exact, parts int
	test := func(rows []int) {
		want := o.cost(rows)
		a := fromMasks(rows, 4)
		checkSplit(t, o, a, want)
		for _, budget := range []int64{0, 1 << 20} {
			var s Stats
			c := solve(a, &budget, &s)
			checkCircuit(t, c, 4, rows, want)
			if len(c.sums) != want || c.lower != want {
				t.Fatalf("small core failed: %v want %d got %+v", rows, want, c)
			}
			if budget > 0 {
				if len(c.sums) == want {
					hits++
				}
				if len(c.sums) == c.lower {
					exact++
				}
				if s.Parts > 1 {
					parts++
				}
			}
		}
	}
	for v := 0; v < 65536; v++ {
		test([]int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12 & 15})
	}
	t.Logf("4x4 optimal outputs %d, certified %d, split %d", hits, exact, parts)
	for set := range len(o.best) {
		var rows []int
		for mask, b := range o.bit {
			if set&b != 0 {
				rows = append(rows, mask)
			}
		}
		test(rows)
	}
}

func TestTwinsAndHashCollisions(t *testing.T) {
	o := allFour()
	rng := rand.New(rand.NewPCG(20261229, 831))
	for range 500 {
		r := make([]int, 1+rng.IntN(24))
		for j := range r {
			r[j] = rng.IntN(16)
		}
		a := fromMasks(r, 4)
		g := incidence(a)
		for i := range g.v {
			g.v[i].key = 0
			g.v[i].salt = 0
		}
		c := start(len(r), 4)
		undo := g.peel(&c, []id{1, 2, 3, 4}, &Stats{})
		for i, x := range g.v {
			if x.deg == 1 {
				t.Fatal("leaf left")
			}
			for j := 0; j < i; j++ {
				if x.deg != 0 && g.equal(uint32(i), uint32(j)) {
					t.Fatal("twin left")
				}
			}
		}
		if len(g.index) == 0 {
			restore(&c, undo)
			checkCircuit(t, c, 4, r, o.cost(r))
		}
	}
}
