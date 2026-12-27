package main

import (
	"math/bits"
	"os"
	"slices"
	"testing"
)

// Search from the last interval back to the seed. Live means outputs
// still needed to evaluate the suffix. Each newly inserted live bit is
// one first save in forward order. It can be removed only when passing
// the row that produced it, after which no earlier group can need it.
type savedState struct {
	data  [4]uint64
	signs [4]uint64
}
type savedCost struct{ types, rows, slack int }

func (x savedCost) dominates(y savedCost) bool {
	return x.types <= y.types && x.rows <= y.rows && x.slack <= y.slack
}
func keepCost(set []savedCost, v savedCost) []savedCost {
	for _, c := range set {
		if c.dominates(v) {
			return set
		}
	}
	keep := set[:0]
	for _, c := range set {
		if !v.dominates(c) {
			keep = append(keep, c)
		}
	}
	return append(keep, v)
}

type savedOption struct{ source, step, id int }

func savedOptions(m []int, groups []group) ([][]savedOption, [][4]uint64) {
	type candidate struct {
		from, step int
		k          label
	}
	all := make([][]candidate, len(groups))
	first := map[label]int{}
	reuse := map[label]int{}
	for i, g := range groups {
		for _, c := range g.choices {
			p, step := c.span.low, 1
			if c.back {
				p = c.span.high - 1
				step = -1
			}
			for _, neg := range []bool{false, true} {
				if g.length > 1 && c.back != neg {
					continue
				}
				k := term(m[g.at], m[p], neg)
				if start, ok := first[k]; !ok {
					first[k] = i
				} else if start != i {
					if _, ok := reuse[k]; !ok {
						reuse[k] = len(reuse)
					}
				}
				all[i] = append(all[i], candidate{p, step, k})
			}
		}
	}
	if len(reuse) > 256 {
		panic("test bitset too small")
	}
	active := make([][4]uint64, len(groups))
	choices := make([][]savedOption, len(groups))
	var possible [4]uint64
	for i, rows := range all {
		active[i] = possible
		seen := map[savedOption]bool{}
		for _, c := range rows {
			v, ok := reuse[c.k]
			if !ok {
				v = -1
			} else {
				possible[v>>6] |= 1 << (v & 63)
			}
			o := savedOption{c.from, c.step, v}
			if !seen[o] {
				choices[i] = append(choices[i], o)
				seen[o] = true
			}
		}
	}
	return choices, active
}

func savedFrontier(m []int, n int) (set []savedCost, peak, visits int) {
	groups := historyGroups(m, n)
	choices, active := savedOptions(m, groups)
	bound := make([]int, len(m))
	for j := 1; j < len(m); j++ {
		bound[j] = historyLower(groups, j, len(m))
	}
	peak = slices.Max(bound)
	states := map[savedState][]savedCost{{}: {{}}}
	for gi := len(groups) - 1; gi >= 0; gi-- {
		g := groups[gi]
		before := make(map[savedState][]savedCost)
		for st, values := range states {
			live := 0
			for _, v := range st.data {
				live += bits.OnesCount64(v)
			}
		candidate:
			for _, op := range choices[gi] {
				visits++
				s := st
				extra := 1
				if id := op.id; id >= 0 {
					bit := uint64(1) << (id & 63)
					if s.signs[id>>6]&bit != 0 {
						extra = 0
					}
					s.signs[id>>6] |= bit
				}
				for j := range s.signs {
					s.signs[j] &= active[gi][j]
				}
				rows, slack, count := 0, 0, live
				for j := g.length - 1; j >= 0; j-- {
					u, v := g.at+j, op.source+j*op.step
					deleteBit := uint64(1) << (u & 63)
					insertBit := uint64(1) << (v & 63)
					if s.data[u>>6]&deleteBit != 0 {
						s.data[u>>6] &^= deleteBit
						count--
					}
					if s.data[v>>6]&insertBit == 0 {
						s.data[v>>6] |= insertBit
						count++
						rows++
					}
					if count > peak {
						continue candidate
					}
					slack = max(slack, count-bound[u])
				}
				cost := before[s]
				for _, old := range values {
					cost = keepCost(cost, savedCost{old.types + extra, old.rows + rows, max(old.slack, slack)})
				}
				before[s] = cost
			}
		}
		states = before
	}
	for st, vals := range states {
		if st != (savedState{data: [4]uint64{1}}) {
			panic("residual state")
		}
		for _, v := range vals {
			set = keepCost(set, v)
		}
	}
	return
}

func savedPrediction(n, a, h, z int) int {
	if a == 1 {
		return 1
	}
	c := func(n, k int) int {
		if n < k {
			return 0
		}
		return chooseSmall(n, k)
	}
	q, x := n-a-1, n-1
	base := c(n-1, a)
	center := c(2*a-1, a-1)
	minimum := base
	if q >= a {
		minimum -= center
	}
	switch {
	case q == 0 || q == a-1:
		return minimum
	case q == a:
		return minimum + c(2*a-2-h, a+1)
	case q < a-1:
		t := x - 2 - h
		cut := a
		if z == 0 {
			cut--
		}
		save := 0
		for b := 2*q + 1; b <= t; b++ {
			if b >= cut {
				save += c(b, q)
			} else {
				save = max(save, c(b, q))
			}
		}
		return minimum + save
	case a == 2 && z > 0:
		if q == 3 && h > 0 {
			return minimum
		}
		return minimum + max(0, 2-h)
	default:
		ans := c(n, a)
		for eta := 0; eta <= min(h, 1); eta++ {
			s := h
			if q >= a+2 {
				s -= eta
			}
			t, special := x-2-s, 2*a-2+eta
			cost := base - eta*center + c(t+1, q+1)
			if q <= special && special < t && z >= c(special, a+eta) {
				cost -= c(special, q)
			}
			ans = min(ans, cost)
		}
		return ans
	}
}

func TestSavedBudgets(t *testing.T) {
	last := 8
	if os.Getenv("FMATRIX_ORDER") == "full" {
		last = 10
	}
	shapes, cases, nodes := 0, 0, 0
	for n := 2; n <= last; n++ {
		for a := 1; a < n; a++ {
			m := masks(n, a)
			frontier, peak, s := savedFrontier(m, n)
			nodes += s
			types := n - 1 + min(n-a, a) - 1
			if n == 2*a && a > 1 {
				types--
			}
			for z := 0; z <= peak; z++ {
				for h := 0; h <= a+1; h++ {
					got := len(m) + 1
					for _, v := range frontier {
						if v.types <= types+h && v.slack <= z {
							got = min(got, v.rows)
						}
					}
					want := savedPrediction(n, a, h, z)
					if got != want {
						t.Fatalf("n=%d a=%d h=%d z=%d got %d want %d peak=%d frontier=%+v", n, a, h, z, got, want, peak, frontier)
					}
					cases++
				}
			}
			shapes++
		}
	}
	t.Log("saved shapes, budgets, transitions", shapes, cases, nodes)
}
