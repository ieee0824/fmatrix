package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// A second, additive solver. It enumerates global stream states,
// charges row headers by forced original vectors and prices each
// directed edge separately. Exhaustive rooted trees replace Edmonds
// on these tiny instances so that no graph library is needed.
type spaceLayout struct {
	q, id int
	rows  bool
}

func spaceLayouts(m, n int) []spaceLayout {
	out := []spaceLayout{{}}
	if m != 0 {
		for _, q := range []int{1, 2, 4, 8} {
			out = append(out, spaceLayout{q, spaceID(m), false}, spaceLayout{q, spaceID(n), true})
		}
	}
	return out
}

func (z spaceLayout) item(v int64) int {
	if v == 0 {
		return 0
	}
	if z.q == 0 {
		return spaceInf
	}
	if v == 1 || v == -1 {
		return z.id
	}
	if z.q != 8 {
		half := int64(1) << (8*z.q - 1)
		if v < -half || v >= half {
			return spaceInf
		}
	}
	return z.id + z.q
}

func spaceBill(d []int64, b int64, x, y spaceLayout) int {
	c := y.item(b)
	for _, v := range d {
		if c >= spaceInf {
			return spaceInf
		}
		c += x.item(v - b)
	}
	return min(c, spaceInf)
}

// The signed range of a feasible nonunit is a circular interval.
// If there is any feasible point away from all special points, and
// the common intersection is not the whole circle, a component begins
// at the start of one of the allowed arcs. Try every such start here.
func spaceLocal(d []int64, x, y spaceLayout) int {
	best := spaceBill(d, 0, x, y)
	if y.q == 0 {
		return best
	}
	if x.q == 0 {
		return spaceBill(d, d[0], x, y)
	}
	try := func(b int64) { best = min(best, spaceBill(d, b, x, y)) }
	try(1)
	try(-1)
	if y.q < 8 {
		try(-int64(1) << (8*y.q - 1))
	}
	for _, v := range d {
		try(v)
		try(v - 1)
		try(v + 1)
		if x.q < 8 {
			try(v - (int64(1) << (8*x.q - 1)) + 1)
		}
	}
	return best
}

type spaceChoice struct {
	row       []int64 // nil permits arbitrary offsets
	fee, rank int
}

func spaceChoices(rows [][]int64, n int, x, y spaceLayout) []spaceChoice {
	zero := make([]int64, n)
	if y.q == 0 {
		fee := 0
		if x.rows {
			for _, r := range rows {
				if !slices.Equal(r, zero) {
					fee += 16
				}
			}
		}
		return []spaceChoice{{zero, fee, 0}}
	}
	if x.q == 0 {
		// Zero residuals force the entire common vector. Reject
		// unequal rows later by the infeasible local edge prices.
		fee := 0
		if y.rows && !slices.Equal(rows[0], zero) {
			fee = 16
		}
		return []spaceChoice{{rows[0], fee, 0}}
	}
	var vectors [][]int64
	if x.rows {
		vectors = append(vectors, rows...)
	}
	if y.rows {
		vectors = append(vectors, zero)
	}
	slices.SortFunc(vectors, func(a, b []int64) int { return slices.Compare(a, b) })
	total := len(vectors)
	out := []spaceChoice{{nil, 16 * total, 0}}
	for len(vectors) > 0 {
		count := 1
		for count < len(vectors) && slices.Equal(vectors[0], vectors[count]) {
			count++
		}
		out = append(out, spaceChoice{vectors[0], 16 * (total - count), 0})
		vectors = vectors[count:]
	}
	slices.SortStableFunc(out[1:], func(a, b spaceChoice) int { return a.fee - b.fee })
	for i := range out {
		out[i].rank = i
	}
	return out
}

// Enumerate masks only for column layouts. As with the global width,
// paying for an unused column never improves the minimum.
func spacePriceEdge(p spaceInput, e spaceArc, x, y spaceLayout, chosen []spaceChoice) int {
	best := spaceInf
	for mask := 0; mask < 4; mask++ {
		a, b := x, y
		cost := 0
		if !x.rows && x.q != 0 {
			if mask&1 == 0 {
				a = spaceLayout{}
			} else {
				cost += 16
			}
		} else if mask&1 != 0 {
			continue
		}
		if !y.rows && y.q != 0 {
			if mask&2 == 0 {
				b = spaceLayout{}
			} else {
				cost += 16
			}
		} else if mask&2 != 0 {
			continue
		}
		if e.parent != 0 {
			cost += 8
		}
		for j, group := range p.groups {
			d := make([]int64, len(group))
			for i, row := range group {
				d[i] = e.diff(row)
			}
			if r := chosen[j].row; r == nil {
				cost += spaceLocal(d, a, b)
			} else {
				cost += spaceBill(d, e.diff(r), a, b)
			}
			if cost >= best {
				break
			}
		}
		best = min(best, cost)
	}
	return best
}

// Index 0 is exact. The others retain the first 1 or 2 most frequent
// anchors plus the free branch. Return branch upper bounds before
// repacking. Tied frequencies use lexicographic signed order.
func spaceAnchors(p spaceInput, model spaceModel) [3]int {
	m, n, g := p.dims()
	best := [3]int{spaceInf, spaceInf, spaceInf}
	trees := spaceTrees(n)
	for _, x := range spaceLayouts(m, n) {
		for _, y := range spaceLayouts(g, n) {
			base := model.base(m, n, g, x.q != 0, y.q != 0)
			choices := make([][]spaceChoice, len(p.groups))
			selected := make([]spaceChoice, len(p.groups))
			for j, r := range p.groups {
				choices[j] = spaceChoices(r, n, x, y)
			}
			var visit func(int, int, int)
			visit = func(at, fixed, rank int) {
				if fixed >= best[1] {
					return
				}
				if at < len(choices) {
					for _, pick := range choices[at] {
						selected[at] = pick
						visit(at+1, fixed+pick.fee, max(rank, pick.rank))
					}
					return
				}
				arcs := make(map[spaceArc]int)
				for _, tree := range trees {
					value := fixed
					for _, e := range tree {
						cost, ok := arcs[e]
						if !ok {
							cost = spacePriceEdge(p, e, x, y, selected)
							arcs[e] = cost
						}
						value += cost
						if value >= best[1] {
							break
						}
					}
					if value >= best[1] {
						continue
					}
					for r := range best {
						if r == 0 || g <= 1 || rank <= r {
							best[r] = min(best[r], value)
						}
					}
				}
			}
			visit(0, base, 0)
		}
	}
	return best
}

func TestPackSpaceLocal(t *testing.T) {
	one, wide := spaceLayout{1, 1, false}, spaceLayout{8, 1, false}
	if spaceLocal([]int64{0, 2}, wide, wide) != 3 || spaceLocal([]int64{254}, one, one) != 4 {
		t.Fatal("missing off-center or boundary choice")
	}
	g := rand.New(rand.NewPCG(8145, 291))
	pool := [...]int64{-1 << 63, 1<<63 - 1, -32768, -128, 0, 127, 32768}
	for _, a := range []int{0, 1, 2, 4, 8} {
		for _, b := range []int{0, 1} {
			for rep := range 80 {
				x, y := spaceLayout{a, 1 << g.IntN(3), false}, spaceLayout{b, 1 << g.IntN(3), false}
				d := make([]int64, 1+g.IntN(5))
				for j := range d {
					d[j] = int64(g.IntN(511) - 255)
					if rep%2 == 0 {
						d[j] += pool[g.IntN(len(pool))]
					}
				}
				want := spaceInf
				for c := int64(-128); c <= 127; c++ {
					want = min(want, spaceBill(d, c, x, y))
				}
				if got := spaceLocal(d, x, y); got != want {
					t.Fatal("offset minimum", d, x, y, got, want)
				}
			}
		}
	}
}

func spaceCompare(t *testing.T, p spaceInput, s spaceModel) [3]int {
	t.Helper()
	brute := spaceBrute(p, s)
	got := spaceAnchors(p, s)
	_, n, _ := p.dims()
	if got[0] != brute || got[0] > got[2] || got[2] > got[1] {
		t.Fatal("layout minimum", p, s, got, brute)
	}
	for r := 1; r <= 2; r++ {
		if (got[r]-brute)*r*(20+spaceID(n)) > 16*brute {
			t.Fatal("frequency bound", got)
		}
	}
	return got
}

func TestPackSpaceAllTiny(t *testing.T) {
	for bits := 0; bits < 16; bits++ {
		row := func(j int) []int64 { return []int64{int64((bits >> j) & 1), int64((bits >> (j + 1)) & 1)} }
		a, b := row(0), row(2)
		for _, p := range []spaceInput{
			{[][][]int64{{a, b}}, true},
			{[][][]int64{{a, b}}, false},
			{[][][]int64{{a}, {b}}, false},
		} {
			spaceCompare(t, p, spaceModel{})
		}
	}
	for _, p := range []spaceInput{
		{[][][]int64{{{-1 << 63, 1<<63 - 1}, {-128, 128}}, {{-1, 1}}}, false},
		{[][][]int64{{{1, 0, -2}, {-1, 0, 2}, {0, 0, 0}}}, false},
		{[][][]int64{{{0, 1}, {-129, 128}, {0, 1}}, {{32767, -32768}, {3, -5}}}, false},
		{[][][]int64{{{0, 128}, {0, 128}}}, true},
	} {
		for _, s := range []spaceModel{{}, {80, 0}, {80, 4}} {
			spaceCompare(t, p, s)
		}
	}
}

func TestPackSpaceRanking(t *testing.T) {
	large := []int64{20000000000, 5000000000, 200000000}
	p := spaceInput{groups: [][][]int64{
		{{80, -1, -128}, {-128, 1, 80}},
		{large, large, large, large, large},
	}}
	if got := spaceCompare(t, p, spaceModel{}); got != ([3]int{113, 129, 113}) {
		t.Fatal("pre-repacking bounds", got)
	}
}
