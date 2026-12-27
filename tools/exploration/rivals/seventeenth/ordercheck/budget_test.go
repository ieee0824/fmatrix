package main

import (
	"math/bits"
	"os"
	"testing"
)

// label represents the full integer-valued coefficient vector using
// two masks. At each set bit of fixed the child must keep its bit. The
// unique parent of child v is v XOR flip. We do not require consecutive
// parents in this relaxation.
type label struct {
	fixed, ones, flip int
}

func term(child, parent int, negative bool) label {
	flip := child ^ parent
	fixed := flip
	if negative {
		fixed = ^fixed
	}
	return label{fixed, child & fixed, flip}
}

func (k label) span(v []int) int {
	for j, x := range v {
		if x&k.fixed != k.ones || x^k.flip >= v[0] {
			return j
		}
	}
	return len(v)
}

// The cheapest block with exactly one new label (the one first
// encountered at the block boundary). Give it ALL old translations,
// even the ones never actually introduced. When the previous maximum
// was only charged as a sum no old difference can use that column.
type relaxCost struct {
	unlimited          int
	positive, negative [2]int
}

func block(m []int, first, end int) relaxCost {
	block := m[first:end]
	free := make([][2]int, len(block))
	previous := 1 << (bits.Len(uint(block[0])) - 2)
	any := make([]int, len(block))
	for i, x := range block {
		for s, y := range m[:first+i] {
			for _, minus := range []bool{false, true} {
				f := term(x, y, minus)
				l := f.span(block[i:])
				any[i] = max(any[i], l)
				if s < first || minus {
					continue
				}
				free[i][0] = max(free[i][0], l)
				if (x^y)&previous == 0 {
					free[i][1] = max(free[i][1], l)
				}
			}
		}
	}
	// All of the candidate families are hereditary under taking
	// substrings, including after fixing an arbitrary label. Longest
	// first therefore gives the exact interval count in the relaxation.
	var v relaxCost
	for j := 0; j < len(block); j += any[j] {
		v.unlimited++
	}
	for lost := range 2 {
		v.positive[lost], v.negative[lost] = len(block)+1, len(block)+1
		for _, parent := range m[:first] {
			for _, minus := range []bool{false, true} {
				k := term(block[0], parent, minus)
				cnt := 0
				for at := 0; at < len(block); {
					l := max(free[at][lost], k.span(block[at:]))
					if l == 0 {
						cnt = len(block) + 1
						break
					}
					at += l
					cnt++
				}
				if minus {
					v.negative[lost] = min(v.negative[lost], cnt)
				} else {
					v.positive[lost] = min(v.positive[lost], cnt)
				}
			}
		}
	}
	return v
}

func relaxed(n, a int, m []int) []int {
	const inf = 1 << 25
	// In layer 0 each pair of holes uniquely identifies a label.
	// Check that statement and the absence of longer intervals too.
	seen := map[label]bool{}
	for i := 1; i <= a; i++ {
		for j := 0; j < i; j++ {
			for _, minus := range []bool{false, true} {
				k := term(m[i], m[j], minus)
				if seen[k] || k.span(m[i:]) != 1 {
					panic("first block")
				}
				seen[k] = true
			}
		}
	}
	dp := make([][2]int, a+1)
	for c := range dp {
		dp[c] = [2]int{a, inf}
	}
	for first := a + 1; first < len(m); {
		end := first + 1
		for end < len(m) && bits.Len(uint(m[end])) == bits.Len(uint(m[first])) {
			end++
		}
		cost := block(m, first, end)
		// State 1 remembers that no old difference can mention
		// the newest column. A budget of at least two fresh labels
		// gives unlimited choices, deliberately optimistic.
		next := make([][2]int, len(dp))
		for c := range dp {
			next[c] = [2]int{inf, inf}
			for prev := range 2 {
				next[c][0] = min(next[c][0], dp[c][prev]+cost.positive[prev])
				next[c][1] = min(next[c][1], dp[c][prev]+cost.negative[prev])
				if c > 0 {
					next[c][0] = min(next[c][0], dp[c-1][prev]+cost.unlimited)
				}
			}
		}
		first = end
		dp = next
	}
	v := make([]int, len(dp))
	for c, r := range dp {
		v[c] = min(r[0], r[1])
	}
	return v
}

func chooseSmall(n, k int) int {
	v := 1
	for i := 1; i <= k; i++ {
		v = v * (n + 1 - i) / i
	}
	return v
}

// Upper bound by explicit sets of coefficients for adjacent parents.
// Verify each coefficient at every output, including negative tails.
func actualBudget(n, a, tails int, m []int) (int, int) {
	used := map[label]bool{}
	at, r := 1, 0
	for i := 0; i < n-a; i++ {
		for b := a + i - 1; b >= i; b-- {
			back := i >= min(a, n-a)-tails && i < a && b == 2*i
			l := chooseSmall(b, i)
			if back {
				l = chooseSmall(b+1, i)
			}
			var k label
			for j := 0; j < l; j++ {
				parent := at - l + j
				if back {
					parent = at - 1 - j
				}
				next := term(m[at+j], m[parent], back)
				if j != 0 && k != next {
					panic("varying constant")
				}
				k = next
			}
			used[k] = true
			r++
			at += l
			if back {
				break
			}
		}
	}
	if at != len(m) {
		panic("missing outputs")
	}
	return r, len(used)
}

func TestBudgetAllCuts(t *testing.T) {
	last := 11
	if os.Getenv("FMATRIX_ORDER") == "full" {
		last = 14
	}
	cases, shapes := 0, 0
	for n := 3; n <= last; n++ {
		for a := 2; a < n; a++ {
			m := masks(n, a)
			lo := relaxed(n, a, m)
			q := n - a
			maxTail := min(a, q) - 1
			bonus := 0
			if a == q {
				bonus = 1
			}
			for c := 0; c <= maxTail+1; c++ {
				j := min(maxTail, c+bonus)
				want := a*q - j*(2*maxTail-j+1)/2
				hi, types := actualBudget(n, a, j, m)
				if lo[c] != want || hi != want || types != n-1+j-bonus || types > n-1+c {
					t.Fatal(n, a, c, lo[c], want, hi, types)
				}
				cases++
			}
			shapes++
		}
	}
	t.Log("budget shapes, conditions", shapes, cases)
}
