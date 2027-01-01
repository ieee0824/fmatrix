package digitwork

import (
	"slices"
	"sort"
	"testing"
)

// For |x_i| <= s the contribution to W+|Z| is bounded by a_i times
// the place value. Clipping also uses the unconditional |x_i| <= W_i.
// The smallest odd radix strictly above a_i is beta_i = a_i+1+(a_i mod 2).
// A zero digit with a_i=0 is a no-op (formal radix 1).
func postOrderDigit(w, s int, clip bool) (a, beta int64) {
	if clip && s > w {
		s = w
	}
	a = int64(w) + int64(s)
	return a, a + 1 + (a & 1)
}

// Swapping adjacent i,j leaves the contribution of the suffix unchanged.
// The order i,j wins iff a_i+beta_i*a_j <= a_j+beta_j*a_i, i.e.
// (beta_i-1)*a_j <= (beta_j-1)*a_i. For positive a_i the sorting key
// (beta_i-1)/a_i is 1 for even a_i, and 1+1/a_i for odd a_i.
// This includes swaps with the last digit, whose radix is only formal.
func postOrderBest(w []int, s int, clip bool) []int {
	order := make([]int, len(w))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, _ := postOrderDigit(w[order[i]], s, clip)
		b, _ := postOrderDigit(w[order[j]], s, clip)
		if a&1 != b&1 {
			return a&1 == 0
		}
		return a&1 != 0 && a > b
	})
	return order
}

// Test ranges below keep all products and costs within int64.
func postOrderCost(w, order []int, s int, clip bool) int64 {
	var cost int64
	for i := len(order) - 1; i >= 0; i-- {
		a, beta := postOrderDigit(w[order[i]], s, clip)
		cost = a + beta*cost
	}
	return cost
}

// With prefix products B_i and P=product(beta_i) including the last
// radix, sum B_i*(beta_i-1) telescopes to P-1. Thus for ANY orders p,q,
//
//	C_p(s) = P(s)-1 - sum B_i*(a_i mod 2) <= P(s)-1 <= C_q(s+1).
//
// For the second inequality, a_i(s+1) >= beta_i(s)-1 and all prefix
// products for q are nondecreasing. If a_i increases it increases by 1.
// If it stays fixed then clipping is active at s >= W_i, so a_i=2W_i
// is even and a_i(s+1)=a_i(s)=beta_i(s)-1, including W_i=0.
//
// Consequently any two orders' maximum feasible integer s differ by at
// most one. Binary search for P(s)-1 <= limit, then sort only once for
// the next s. This uses O(d log(K+1) + d log d) comparisons and O(d)
// space. The sentinel -1 represents an empty feasible set in [0,K].
func postOrderMax(w []int, k int, limit int64, clip bool) int {
	firstFail := sort.Search(k+1, func(s int) bool {
		p := int64(1)
		for _, wi := range w {
			_, beta := postOrderDigit(wi, s, clip)
			p *= beta
		}
		return p-1 > limit
	})
	if firstFail <= k && postOrderCost(w, postOrderBest(w, firstFail, clip), firstFail, clip) <= limit {
		return firstFail
	}
	return firstFail - 1
}

// Enumerate every permutation of each support multiset, including ties.
// Evaluate the reference expression from low to high with explicit place
// values, independently of the sorting rule and Horner evaluation above.
func TestPostOrderAllPermutations(t *testing.T) {
	const k = 6
	check := func(w []int, clip bool) {
		var low, high [k + 1]int64
		for s := range low {
			low[s] = 1<<63 - 1
		}
		var permute func(int)
		permute = func(i int) {
			if i < len(w) {
				for j := i; j < len(w); j++ {
					w[i], w[j] = w[j], w[i]
					permute(i + 1)
					w[i], w[j] = w[j], w[i]
				}
				return
			}
			for s := range low {
				var c int64
				b := int64(1)
				for _, wi := range w {
					a := wi + s
					if clip {
						a = wi + min(wi, s)
					}
					c += b * int64(a)
					b *= int64(2*((a+1)/2) + 1)
				}
				low[s] = min(low[s], c)
				high[s] = max(high[s], c)
			}
		}
		permute(0)
		for s := range low {
			order := postOrderBest(w, s, clip)
			best := postOrderCost(w, order, s, clip)
			slices.Reverse(order)
			worst := postOrderCost(w, order, s, clip)
			if best != low[s] || worst != high[s] {
				t.Fatalf("w=%v s=%d clip=%v extrema [%d,%d], want [%d,%d]", w, s, clip, best, worst, low[s], high[s])
			}
			p := int64(1)
			for _, wi := range w {
				a, beta := postOrderDigit(wi, s, clip)
				next, _ := postOrderDigit(wi, s+1, clip)
				if next < beta-1 || (next == a && (!clip || wi > s || a&1 != 0 || a != beta-1)) {
					t.Fatalf("w=%d s=%d clip=%v a=%d beta=%d next=%d", wi, s, clip, a, beta, next)
				}
				p *= beta
			}
			if high[s] > p-1 || (s < k && p-1 > low[s+1]) {
				t.Fatalf("w=%v s=%d clip=%v P=%d low=%v high=%v", w, s, clip, p, low, high)
			}
			for _, limit := range []int64{best - 1, best, worst - 1, worst, p - 1} {
				if limit < 0 {
					continue
				}
				anyOrder, allOrders := -1, -1
				for u := range low {
					if low[u] <= limit {
						anyOrder = u
					}
					if high[u] <= limit {
						allOrders = u
					}
				}
				if got := postOrderMax(w, k, limit, clip); got != anyOrder || anyOrder-allOrders > 1 {
					t.Fatalf("w=%v limit=%d clip=%v got=%d any=%d all=%d", w, limit, clip, got, anyOrder, allOrders)
				}
			}
		}
	}
	var multisets func([]int, int, int)
	multisets = func(w []int, i, start int) {
		if i == len(w) {
			check(w, false)
			check(w, true)
			return
		}
		for wi := start; wi <= 4; wi++ {
			w[i] = wi
			multisets(w, i+1, wi)
		}
	}
	for d := 1; d <= 6; d++ {
		multisets(make([]int, d), 0, 0)
	}
}

func TestPostOrderGainOne(t *testing.T) {
	const k, limit = 384, 1 << 25
	w := []int{244, 257, 265}
	for _, clip := range []bool{false, true} {
		for _, tc := range []struct {
			s     int
			order []int
			cost  int64
		}{
			{65, []int{1, 2, 0}, 33_143_029},
			{66, []int{0, 2, 1}, 33_554_100},
			{67, []int{1, 2, 0}, 33_766_199},
		} {
			order := postOrderBest(w, tc.s, clip)
			if !slices.Equal(order, tc.order) || postOrderCost(w, order, tc.s, clip) != tc.cost {
				t.Fatalf("clip=%v s=%d order=%v cost=%d", clip, tc.s, order, postOrderCost(w, order, tc.s, clip))
			}
		}
		for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}} {
			if postOrderCost(w, order, 65, clip) > limit || postOrderCost(w, order, 66, clip) <= limit {
				t.Fatalf("clip=%v order=%v expected maximum s=65", clip, order)
			}
		}
		if got := postOrderMax(w, k, limit, clip); got != 66 {
			t.Fatalf("clip=%v maximum s=%d, want 66", clip, got)
		}
	}
}
