package main

import (
	"math/bits"
	"os"
	"slices"
	"testing"
)

type interval struct{ low, high int }

func (s interval) size() int { return max(0, s.high-s.low) }
func (s interval) common(u interval) interval {
	return interval{max(s.low, u.low), min(s.high, u.high)}
}

type readOrder struct {
	span interval
	back bool
}
type group struct {
	at, length int
	choices    []readOrder
}

// Use all optimal cuts from the unrestricted parent search. A positive
// translation preserves the order of the masks. Subtraction reverses it.
func historyGroups(m []int, n int) []group {
	r := allCuts(m, n, true, true, true)
	var groups []group
	for at := 1; at < len(m); {
		l := r.possible[at][0].count
		g := group{at: at, length: l}
		seen := map[readOrder]bool{}
		for _, c := range r.possible[at] {
			if c.count != l {
				panic("nonunique segmentation")
			}
			src := c.from
			for _, back := range []bool{false, true} {
				lo := src
				if back {
					lo = src - l + 1
				}
				if lo < 0 || lo+l > at || back && l == 1 {
					continue
				}
				k := term(m[at], m[src], back)
				ok := true
				for j := 0; j < l; j++ {
					p := src + j
					if back {
						p = src - j
					}
					if term(m[at+j], m[p], back) != k {
						ok = false
						break
					}
				}
				spec := readOrder{interval{lo, lo + l}, back}
				if ok && !seen[spec] {
					g.choices = append(g.choices, spec)
					seen[spec] = true
				}
			}
		}
		if len(g.choices) == 0 {
			panic("empty group")
		}
		groups = append(groups, g)
		at += l
	}
	return groups
}

// At any cut, after processing rows [0,t), consider each uncompleted
// group in isolation and each pair of them. Even if several groups
// could choose their parents inconsistently, the largest such minimum
// union of required indices is a lower bound for the real schedule.
func historyLower(groups []group, t, target int) int {
	var required [][]interval
	bound := 0
	for _, g := range groups {
		if t >= g.at+g.length {
			continue
		}
		var v []interval
		small := g.length
		used := max(0, t-g.at)
		for _, c := range g.choices {
			h := c.span
			if c.back {
				h.high -= used
			} else {
				h.low += used
			}
			h.high = min(h.high, t)
			small = min(small, h.size())
			if small == 0 {
				break
			}
			v = append(v, h)
		}
		if small == 0 {
			continue
		}
		bound = max(bound, small)
		if bound >= target {
			return bound
		}
		required = append(required, v)
	}
	for i, set := range required {
		for _, other := range required[:i] {
			count := t
			for _, v := range set {
				for _, w := range other {
					count = min(count, v.size()+w.size()-v.common(w).size())
					if count <= bound {
						break
					}
				}
				if count <= bound {
					break
				}
			}
			bound = max(bound, count)
			if bound >= target {
				return bound
			}
		}
	}
	return bound
}

func historyChecks(t *testing.T, n, a int) int {
	t.Helper()
	m := masks(n, a)
	gs := historyGroups(m, n)
	lowerAge := 0
	var chosen [2][]int
	for k := range chosen {
		chosen[k] = make([]int, len(m))
	}
	must := make([]bool, len(m))
	for _, g := range gs {
		x := bits.Len(uint(m[g.at])) - 1
		q, l := x-a, g.length
		all := interval{0, g.at}
		age := len(m)
		for _, c := range g.choices {
			all = all.common(c.span)
			v := g.at - c.span.low
			if c.back {
				v += l - 1
			}
			age = min(age, v)
		}
		lowerAge = max(lowerAge, age)
		for j := all.low; j < all.high; j++ {
			must[j] = true
		}
		// Two explicit constructions. The first reads recent parents.
		// The second reuses as few different parent rows as possible.
		for variant := range 2 {
			high := g.at
			if variant == 1 && a > 1 {
				isLast := x == n-1
				if q == a && (g.at == chooseSmall(x, a) || isLast) {
					high = l
				} else if isLast {
					high = chooseSmall(x, a)
				}
			}
			if variant == 1 && a == 1 {
				high = 1
			}
			found := false
			for _, c := range g.choices {
				if c.span.high != high {
					continue
				}
				for j := 0; j < l; j++ {
					v := c.span.low + j
					if c.back {
						v = c.span.high - 1 - j
					}
					chosen[variant][g.at+j] = v
				}
				found = true
				break
			}
			if !found {
				t.Fatal("unavailable construction", n, a, variant, g.at, l, high)
			}
		}
	}
	shared := 0
	for _, v := range must {
		if v {
			shared++
		}
	}
	q := n - a
	expectedPeak := chooseSmall(n-2, a-1)
	center := chooseSmall(2*a-1, a-1)
	if q == a {
		expectedPeak = center
	}
	expectedAge := chooseSmall(n-2, a-1)
	if i := min(q, a) - 1; i > 0 {
		expectedAge = max(expectedAge, 2*chooseSmall(2*i+1, i)-1)
	}
	expectedDistinct := len(m) - chooseSmall(n-1, a-1)
	if q > a && a > 1 {
		expectedDistinct -= center
	}
	if a == 1 {
		expectedDistinct = 1
	}
	if lowerAge != expectedAge || shared != expectedDistinct {
		t.Fatal("weak age or union certificate", n, a, lowerAge, expectedAge, shared, expectedDistinct)
	}
	var live [2][]int
	for variant, sources := range chosen {
		last := make([]int, len(m))
		age := 0
		for i := 1; i < len(m); i++ {
			last[sources[i]] = i
			age = max(age, i-sources[i])
		}
		active := make([]int, len(m)+1)
		unique := 0
		for i, u := range last {
			if u == 0 {
				continue
			}
			unique++
			active[i+1]++
			active[u+1]--
		}
		for i := 1; i <= len(m); i++ {
			active[i] += active[i-1]
		}
		live[variant] = active
		if slices.Max(active) != expectedPeak || variant == 0 && age != expectedAge || variant == 1 && unique != expectedDistinct {
			t.Fatal("history", n, a, variant, slices.Max(active), expectedPeak, age, expectedAge, unique, expectedDistinct)
		}
	}
	for i := 1; i < len(m); i++ {
		lo := historyLower(gs, i, live[0][i])
		if lo != live[0][i] || lo != live[1][i] {
			t.Fatal("cut", n, a, i, lo, live[0][i], live[1][i])
		}
	}
	return len(m) - 1
}

func TestHistoryAllCuts(t *testing.T) {
	last := 10
	if os.Getenv("FMATRIX_ORDER") == "full" {
		last = 12
	}
	shapes, cuts := 0, 0
	for n := 2; n <= last; n++ {
		for a := 1; a < n; a++ {
			cuts += historyChecks(t, n, a)
			shapes++
		}
	}
	t.Log("history shapes, cuts", shapes, cuts)
}
