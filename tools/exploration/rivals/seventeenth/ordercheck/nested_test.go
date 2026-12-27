package main

import (
	"math"
	"os"
	"testing"
)

// Widths w_i=n-i-t_i are chosen for weight a-i, 1<=i<=a-1.
// Nonincreasing t_i preserve each preceding layer's final sublist.
// The one-dimensional final list is always extended to n-a+1.
type nestedChoice struct {
	words int64
	k     int
	cut   []int
}

var nestedBinom = func() (c [64][64]int64) {
	c[0][0] = 1
	for i := 1; i < len(c); i++ {
		c[i][0] = 1
		for j := 1; j <= i; j++ {
			c[i][j] = c[i-1][j] + c[i-1][j-1]
		}
	}
	return
}()

func nestedPrice(n, a, r int, cut []int) nestedChoice {
	g := n - 2*a + 2
	h := g - r + 1
	if len(cut) != a-1 || cut[len(cut)-1] != 0 {
		panic("widths")
	}
	k := int64(h)
	w := int64(n - a + 1)
	for j, v := range cut[:a-2] {
		i := j + 1
		if v < cut[j+1] || v > g {
			panic("nonmonotone")
		}
		k += nestedBinom[v+i][i+1]
		w += nestedBinom[n-i-1-v][a-i]
	}
	if k+int64(cut[0]) > int64(g) {
		return nestedChoice{words: math.MaxInt64}
	}
	if k > 1 {
		w += nestedBinom[int(k)+2*a-3][a]
	}
	return nestedChoice{w, int(k), append([]int(nil), cut...)}
}

// Optimize only over this family of nested lists. The dynamic program
// does not assume every table or cut can be transformed into this form.
// State (depth, previous cut, remaining triangular budget) has an exact
// prescribed total budget. Its minimizing continuation can be reused
// for different head lengths and different numbers of output runs.
type nestedState struct{ depth, prev, budget int }
type nestedCell struct {
	cost int64
	step int
}

func nestedDP(n, a int) []nestedChoice {
	if n < 4 || n > 63 || a < 2 || 2*a > n {
		panic("bad shape")
	}
	g := n - 2*a + 2
	best := make([]nestedChoice, g+1)
	memo := map[nestedState]nestedCell{}
	var solve func(nestedState) nestedCell
	solve = func(s nestedState) nestedCell {
		if v, ok := memo[s]; ok {
			return v
		}
		win := nestedCell{math.MaxInt64, 0}
		i := s.depth
		if i >= a-1 {
			if s.budget == 0 {
				win.cost = int64(n - a + 1)
			}
		} else {
			for v := 0; v <= s.prev; v++ {
				spend := nestedBinom[i+v][i+1]
				if spend > int64(s.budget) {
					break
				}
				child := solve(nestedState{i + 1, v, s.budget - int(spend)})
				if child.cost != math.MaxInt64 {
					cost := nestedBinom[n-i-1-v][a-i] + child.cost
					if cost < win.cost {
						win = nestedCell{cost, v}
					}
				}
			}
		}
		memo[s] = win
		return win
	}
	for r := 1; r <= g; r++ {
		h := g - r + 1
		best[r].words = math.MaxInt64
		for k := h; k <= g; k++ {
			state := nestedState{1, g - k, k - h}
			v := solve(state)
			if v.cost == math.MaxInt64 {
				continue
			}
			w := v.cost
			if k > 1 {
				w += nestedBinom[k+2*a-3][a]
			}
			if w >= best[r].words {
				continue
			}
			cut := make([]int, a-1)
			for i := 1; i < a-1; i++ {
				j := solve(state).step
				cut[i-1] = j
				state = nestedState{i + 1, j, state.budget - int(nestedBinom[i+j][i+1])}
			}
			best[r] = nestedPrice(n, a, r, cut)
			if best[r].k != k || best[r].words != w {
				panic("reconstruction")
			}
		}
	}
	return best
}

// Materialize linear forms in coefficient space. If two anchors refer
// to the same coordinate, its multiplicity matters.
func nestedEmit(t *testing.T, n, a, r int, q nestedChoice) {
	t.Helper()
	p := q.k + 2*a - 2
	var table []grVector
	var read []grRead
	var anchors []uint64
	if q.k > 1 {
		for _, x := range grMasks(p-1, a) {
			table = append(table, grValue(x))
		}
		anchors = append(anchors, 1<<(p-1))
	}
	start, width := make([]int, a), make([]int, a)
	for i := 1; i < a; i++ {
		width[i] = n - i - q.cut[i-1]
		overlap := 0
		if i > 1 {
			overlap = coverChoose(width[i-1]-1, a-i)
			anchors = append(anchors, 1<<(width[i-1]-1))
		}
		start[i] = len(table) - overlap
		c := grValue(anchors...)
		for j, x := range grMasks(width[i], a-i) {
			v := grValue(x)
			for b := range v {
				v[b] += c[b]
			}
			if j < overlap {
				if table[start[i]+j] != v {
					t.Fatal("layer mismatch", n, a, r, i, j)
				}
			} else {
				table = append(table, v)
			}
		}
	}
	read = append(read, grRead{0, coverChoose(p, a), q.k == 1})
	var visit func(int, int)
	visit = func(i, w int) {
		limit := min(width[i], w)
		read = append(read, grRead{start[i], coverChoose(limit, a-i), false})
		for x := limit; x < w; x++ {
			visit(i+1, x)
		}
	}
	for x := p; x < n; x++ {
		visit(1, x)
	}
	if len(read) != r || int64(len(table)) != q.words {
		t.Fatal("nested cost", n, a, r, q, len(read), len(table))
	}
	grVerify(t, n, a, table, read)
}

func TestNestedCounterexample(t *testing.T) {
	for _, tc := range []struct {
		n, a, r   int
		one, want int64
	}{
		{20, 7, 8, 22660, 22556}, {22, 8, 8, 94894, 93450}, {23, 8, 8, 144654, 144466},
	} {
		n, a, r := tc.n, tc.a, tc.r
		single := int64(math.MaxInt64)
		for v := 0; v <= n-2*a+2; v++ {
			cut := make([]int, a-1)
			cut[0] = v
			single = min(single, nestedPrice(n, a, r, cut).words)
		}
		q := nestedDP(n, a)[r]
		if single != tc.one || q.words != tc.want || q.words >= single {
			t.Fatal(tc, q, single)
		}
		nestedEmit(t, n, a, r, q)
		t.Log("n, weight, runs, single, nested, widths, outputs", n, a, r, single, q.words, q.cut, coverChoose(n, a))
	}
}

func TestNestedAllCuts(t *testing.T) {
	// Exhaustively enumerate width tuples, not unrestricted tables.
	limit := 15
	if os.Getenv("FMATRIX_ORDER") == "full" {
		limit = 25
	}
	cases, materials, coeffs := 0, 0, 0
	for n := 4; n <= limit; n++ {
		for a := 2; 2*a <= n; a++ {
			best := nestedDP(n, a)
			g := len(best) - 1
			for r := 1; r <= g; r++ {
				h := g - r + 1
				q := best[r]
				least := int64(math.MaxInt64)
				cut := make([]int, a-1)
				var trial func(int, int, int)
				trial = func(i, last, spent int) {
					if i == a-1 {
						v := nestedPrice(n, a, r, cut)
						least = min(least, v.words)
						if n <= 12 && v.words != math.MaxInt64 {
							nestedEmit(t, n, a, r, v)
						}
						return
					}
					for j := 0; j <= last; j++ {
						cut[i-1] = j
						add := nestedBinom[i+j][i+1]
						if add > int64(g-h-spent) {
							break
						}
						trial(i+1, j, spent+int(add))
					}
				}
				trial(1, g, 0)
				if q.words != least {
					t.Fatal("DP", n, a, r, q, least)
				}
				if a <= 3 {
					w, _ := grFormula(n, a, r)
					if int64(w) != q.words {
						t.Fatal("small weights", n, a, r, q, w)
					}
				}
				cases++
				m := coverChoose(n, a)
				if m <= 200000 {
					nestedEmit(t, n, a, r, q)
					materials++
					coeffs += m
				}
			}
		}
	}
	t.Log("width optima, emitted plans, rows checked", cases, materials, coeffs)
}
