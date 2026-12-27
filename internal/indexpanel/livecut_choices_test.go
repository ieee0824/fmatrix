//go:build !armprobe

package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// Independent small-instance oracle. Enumerate all subsets of gates,
// using only the decompositions, never the mandatory masks or search.
func allCutSubsets(t *testing.T, s *cutProblem) int {
	t.Helper()
	n := len(s.gates)
	if n > 17 {
		t.Fatal("too many subsets")
	}
	all := cutRequired{(1 << n) - 1}
	best := n + 1
	for k := 0; k < 1<<n; k++ {
		ok := func(g cutGoal) bool {
			for _, p := range s.pairs[g.first:g.end] {
				if (p.x < 256 || k>>(p.x-256)&1 != 0) && (p.y < 256 || k>>(p.y-256)&1 != 0) {
					return true
				}
			}
			return false
		}
		pass := true
		for i, g := range s.gates {
			if k>>i&1 != 0 && !ok(g) {
				pass = false
				break
			}
		}
		if !pass {
			continue
		}
		for _, g := range s.terminal {
			if !ok(g) {
				pass = false
				break
			}
		}
		if !pass {
			continue
		}
		// A fixed-target problem uses goal for its output words, but
		// the oracle here is for explicit two-operand terminal goals.
		m := cutRequired{uint64(k)}
		all[0] &= m[0]
		best = min(best, m.count())
	}
	if all != s.goal || best > n {
		t.Fatal("mandatory or infeasible", all, s.goal, best)
	}
	return best
}

func verifyChoices(t *testing.T, a []int8, p *LiveCutPlan, changeRows bool, limit int) (*LiveCutPlan, *cutProblem) {
	t.Helper()
	q := *p
	q.data = bytes.Clone(p.data)
	s := q.choose(changeRows, limit)
	if p.Rules() > 0 && s == nil {
		t.Fatal("could not construct choices", p.m, p.k, p.Rules())
	}
	if s != nil {
		if q.Rules() != s.upper || s.lower > s.upper || s.upper != s.best.count() {
			t.Fatal("bound mismatch")
		}
		if s.byRow != nil && len(s.gates) <= 13 && s.exact() && allCutSubsets(t, s) != s.upper {
			t.Fatal("subsets")
		}
	}
	if p.Bytes()-q.Bytes() != 3*(p.Rules()-q.Rules()) || q.Bytes() > p.Bytes() {
		t.Fatal("growth")
	}
	if p.Rules() == q.Rules() && !bytes.Equal(p.data, q.data) {
		t.Fatal("changed file at equal cost")
	}
	if p.Encoded() {
		start := p.start()
		if start != q.start() || !bytes.Equal(p.data[:9], q.data[:9]) || !bytes.Equal(p.data[11:start], q.data[11:start]) {
			t.Fatal("header changed")
		}
		before, after := p.data[start+3*p.Rules():], q.data[start+3*q.Rules():]
		if changeRows && p.Width() == 2 {
			for i := 0; i < len(before); i += 2 {
				if (before[i] < before[i+1]) != (after[i] < after[i+1]) {
					t.Fatal("constant changed")
				}
			}
		} else if !bytes.Equal(before, after) {
			t.Fatal("row IDs changed")
		}
		liveBasis(t, &q, a)
	}
	expectColumnProduct(t, &q, p.m, p.k, q.data, a)
	return &q, s
}

// A block with a unique column per long row and optional singleton
// padding to make distances to column zero strictly cheaper.
func cutBlocks(n, k, weight int, extra bool, patterns []string) ([]int8, int) {
	chunk := k
	if extra {
		chunk += len(patterns)
	}
	cols := 1 + n*chunk
	var a []int8
	for b := range n {
		off := 1 + b*chunk
		hit := make([]int, chunk)
		for i, str := range patterns {
			row := make([]int8, cols)
			for _, ch := range []byte(str) {
				j := int(ch - 'a')
				row[off+j] = 1
				hit[j]++
			}
			if extra {
				row[off+k+i] = 1
				hit[k+i]++
			}
			a = append(a, row...)
		}
		for j, c := range hit {
			for ; c < weight; c++ {
				row := make([]int8, cols)
				row[off+j] = 1
				a = append(a, row...)
			}
		}
	}
	return a, cols
}

func TestChoiceCutConstructions(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		blocks, k, weight, rows int
		extra                   bool
		mode                    RecutMode
		patterns                []string
		old, rot, fixed, free   int
	}{
		{"triple", 9, 6, 9, 102, true, RecutTwo, []string{"abc", "abc", "abd", "abd", "ace", "ace", "bdf", "bdf"}, 7, 6, 6, 6},
		{"quad", 7, 6, 9, 130, true, RecutTwo, []string{"abcd", "abcd", "abef", "abef", "ac", "ac", "ae", "ae", "bd", "bd", "bf", "bf"}, 9, 9, 6, 6},
		{"output", 21, 6, 5, 22, false, RecutTwo, []string{"abc", "abd", "ace", "bdf"}, 3, 3, 3, 2},
		{"cover", 18, 7, 0, 9, false, RecutUnitTwo, []string{"abd", "abd", "abe", "abe", "acd", "ace", "adf", "aeg", "bc"}, 4, 4, 4, 2},
		{"order", 1, 8, 24, 704, true, RecutTwo, []string{"abc", "abc", "abc", "abc", "abd", "abd", "abd", "abd", "ace", "ace", "acf", "acf", "adg", "adg", "adh", "adh", "ae", "ae", "af", "af", "ag", "ag", "ah", "ah"}, 13, -1, 11, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, n := range []int{1, tc.blocks} {
				a, k := cutBlocks(n, tc.k, tc.weight, tc.extra, tc.patterns)
				m := len(a) / k
				if m != tc.rows*n || k > 128 {
					t.Fatal("shape", m, k)
				}
				p, e := PackLiveCut(a, m, k, tc.mode, true)
				if e != nil || !p.Encoded() || p.Rules() != tc.old*n {
					t.Fatal("greedy", e, p.Rules())
				}
				liveBasis(t, p, a)
				rot, e := PackRotatedCut(a, m, k, tc.mode, true)
				if e != nil || tc.rot >= 0 && rot.Rules() != tc.rot*n {
					t.Fatal("rotation", rot.Rules(), e)
				}
				verifyRotation(t, p, rot, a)
				for _, change := range []bool{false, true} {
					q, s := verifyChoices(t, a, p, change, 4096)
					want := tc.fixed
					if change {
						want = tc.free
					}
					t.Log("blocks,reroute,rules,lower,exact,nodes,bytes", n, change, q.Rules(), s.lower, s.exact(), s.nodes, p.Bytes(), q.Bytes())
					if q.Rules() != want*n || !s.exact() {
						t.Fatal("choices", want*n)
					}
					z, cert, e := PackChoiceCut(a, m, k, tc.mode, true, change)
					if e != nil || !cert || !bytes.Equal(q.data, z.data) {
						t.Fatal("repeat")
					}
				}
			}
		})
	}
}

func TestChoiceCutRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(29044153, 7724))
	var exact, open int
	for i := range 360 {
		k := 3 + rng.IntN(12)
		m := 3 + rng.IntN(29)
		a := make([]int8, m*k)
		for j := range a {
			if rng.IntN(k) < 3 {
				a[j] = 1
			}
		}
		for _, mode := range []RecutMode{RecutTwo, RecutUnitTwo} {
			p, e := PackLiveCut(a, m, k, mode, i%2 == 0)
			if e != nil {
				t.Fatal(e)
			}
			_, s := verifyChoices(t, a, p, true, 4096)
			if s == nil {
				continue
			}
			if s.exact() {
				exact++
			}
			_, limited := verifyChoices(t, a, p, true, 0)
			if !limited.exact() {
				open++
			}
		}
	}
	if exact == 0 || open == 0 {
		t.Fatal(exact, open)
	}
	t.Log("exact with search, open at zero nodes", exact, open)
}

func TestChoiceCutFixtures(t *testing.T) {
	var stats [2][2][6]int
	forRecutFixture(t, func(name string, a []int8, m, k int) {
		for _, mode := range liveModes {
			p, e := PackLiveCut(a, m, k, mode, true)
			if e != nil {
				t.Fatal(name, e)
			}
			for j, change := range []bool{false, true} {
				if change && p.Width() != 2 {
					continue
				}
				q, s := verifyChoices(t, a, p, change, 4096)
				group := 0
				if m == 4099 {
					group = 1
				}
				d := &stats[group][j]
				d[0]++
				if q.Rules() < p.Rules() {
					d[1]++
				}
				d[2] += p.Rules()
				d[3] += q.Rules()
				if s != nil {
					if !s.exact() {
						d[4]++
					}
					d[5] = max(d[5], s.nodes)
				}
			}
		}
	})
	t.Log("public and synthetic, fixed and width-2 reroute: cases, improved, old, new, unresolved, max nodes", stats)
}

// All labelled graphs through five vertices, including isolated
// vertices. The two arms per vertex make the learner keep both choices
// of each original edge in the physical slots of the final dictionary.
func TestChoiceCutVertexCover(t *testing.T) {
	total := 0
	for r := 1; r <= 5; r++ {
		for mask := 0; mask < 1<<(r*(r-1)/2); mask++ {
			k := 1 + 5*r
			var a []int8
			row := func(j, h int) {
				x := make([]int8, k)
				x[0], x[1+j], x[1+h] = 1, 1, 1
				a = append(a, x...)
			}
			var constraints []int
			pos := 0
			for i := range r {
				for j := 0; j < i; j++ {
					if mask>>pos&1 != 0 {
						constraints = append(constraints, 1<<j|1<<i)
						row(i, j)
					}
					pos++
				}
				for b := range 2 {
					w := r + 2*i + b
					row(i, w)
					row(w, w+2*r)
				}
			}
			for j := range k {
				x := make([]int8, k)
				x[j] = 1
				a = append(a, x...)
			}
			tau := r
			for subset := 0; subset < 1<<r; subset++ {
				cover := true
				for _, edge := range constraints {
					if subset&edge == 0 {
						cover = false
						break
					}
				}
				if cover {
					tau = min(tau, (cutRequired{uint64(subset)}).count())
				}
			}
			m := len(a) / k
			p, e := PackLiveCut(a, m, k, RecutUnitTwo, true)
			if e != nil || p.Rules() != 3*r {
				t.Fatal(r, mask, "greedy", e)
			}
			q, ok, e := PackChoiceCut(a, m, k, RecutUnitTwo, true, true)
			if e != nil || !ok || q.Rules() != 2*r+tau {
				t.Fatal(r, mask, tau, q.Rules(), ok, e)
			}
			liveBasis(t, q, a)
			total++
		}
	}
	if total != 1099 {
		t.Fatal(total)
	}
	t.Log("graphs", total)
}

// The same cover problem with final two-byte rows pinned. Two private
// extra columns per edge force every edge sum into the program.
func TestChoiceCutFixedCenter(t *testing.T) {
	const r = 8
	var patterns []string
	edge := func(i, j int) {
		triple := string([]byte{'a', byte('b' + i), byte('b' + j)})
		patterns = append(patterns, triple, triple)
	}
	for i := range r {
		if i != 0 {
			edge(0, i)
		}
		for b := range 2 {
			w := r + 2*i + b
			edge(i, w)
			edge(w, w+2*r)
		}
	}
	a, k := cutBlocks(1, 1+5*r, len(patterns)+1, true, patterns)
	if k != 120 || len(a) != 9167*k {
		t.Fatal("fixed star shape", len(a), k)
	}
	p, e := PackLiveCut(a, len(a)/k, k, RecutTwo, true)
	if e != nil || p.Rules() != 63 {
		t.Fatal("fixed star greedy", e)
	}
	rot, e := PackRotatedCut(a, p.m, k, RecutTwo, true)
	if e != nil || rot.Rules() != 62 {
		t.Fatal("fixed star rotations", rot.Rules())
	}
	verifyRotation(t, p, rot, a)
	q, s := verifyChoices(t, a, p, false, 4096)
	if q.Rules() != 56 || !s.exact() {
		t.Fatal("fixed star optimum", q.Rules(), s.lower, s.nodes)
	}
	t.Log("fixed star", p.Rules(), rot.Rules(), q.Rules(), s.lower, s.nodes)
}
