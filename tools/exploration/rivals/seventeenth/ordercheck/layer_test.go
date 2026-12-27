package main

import (
	"math/bits"
	"os"
	"testing"
)

// For a fixed family of direct edge lengths, compute distances from the
// last missing column in a block and then the longest actual dependency.
// The sets supplied to this check are only available edges. Unused edges
// will be detected by the lower bound when it is tight.
func physical(a, q int, S []int) int {
	n := a + q
	d := make([][]int, n)
	for i := range n {
		d[i] = make([]int, n)
		for j := i + 1; j < n; j++ {
			d[i][j] = n + 1
			for k := i; k < j; k++ {
				if j >= a && j-k <= a && S[j-k]>>(j-a)&1 != 0 {
					d[i][j] = min(d[i][j], d[i][k]+1)
				}
			}
		}
	}
	// A suffix state stores the longest path with the next hole b at
	// least its argument. Successive holes must be strictly increasing.
	next := make([]int, n+1)
	for i := q - 1; i >= 0; i-- {
		this := make([]int, n+1)
		for b := a + i - 1; b >= i; b-- {
			this[b] = max(this[b+1], next[b+1]+d[b][a+i])
		}
		next = this
	}
	return next[0]
}

// For each length choose K layers, forced to include every location
// missing a two-hop route. Longer edges can only move earlier, in order.
func place(a, q, K int) ([]int, int64) {
	var examined int64
	all := 1<<q - 1
	s := make([]int, a+1)
	s[1] = all
	start := 1<<K - 1
	// Enumerate every K-element subset of [0,q) containing zero.
	var choices []int
	for x := start; x <= all; {
		if x&1 == 1 {
			choices = append(choices, x)
		}
		tail := x & -x
		y := x + tail
		x = y | ((x^y)>>2)/tail
	}
	var search func(int) bool
	search = func(j int) bool {
		if j > a {
			return true
		}
		cover := 0
		for c := 1; c < j; c++ {
			cover |= s[c] & (s[j-c] << c)
		}
		must := all &^ cover
		if bits.OnesCount(uint(must)) > K {
			return false
		}
		for _, x := range choices {
			examined++
			if x&must != must {
				continue
			}
			if j >= 3 {
				l, r := x, s[j-1]
				for l != 0 && l&-l <= r&-r {
					l &= l - 1
					r &= r - 1
				}
				if l != 0 {
					continue
				}
			}
			s[j] = x
			if search(j + 1) {
				return true
			}
		}
		return false
	}
	if search(2) {
		return s, examined
	}
	return nil, examined
}

func TestEquality(t *testing.T) {
	// Each lower K is tried from scratch. The first feasible witness
	// is checked using actual column paths, independently of the tests
	// used to prune candidates.
	request := map[int]int{3: 7, 4: 7, 6: 7, 8: 6, 11: 5}
	for n := 4; n <= 22; n++ {
		for a := 3; a < n; a++ {
			q := n - a
			var explored int64
			for k := 1; k <= q; k++ {
				w, count := place(a, q, k)
				explored += count
				if w == nil {
					if k == q {
						t.Fatalf("no solution %d,%d", n, a)
					}
					continue
				}
				if got := physical(a, q, w); got != 2*q-k {
					t.Fatalf("n=%d a=%d k=%d longest=%d, %v", n, a, k, got, w)
				}
				if a <= 5 {
					if q > max(2*k, 3*k-a+2) || (k > 1 && q <= max(2*k-2, 3*(k-1)-a+2)) {
						t.Fatalf("a<=5 formula %d %d %d", q, a, k)
					}
				}
				if n == 22 {
					t.Logf("n=%d a=%d q=%d K=%d B=%d choices=%d witness=%v", n, a, q, k, q+(a-1)*k, explored, w[2:])
					if want, ok := request[a]; ok && want != k {
						t.Fatalf("n=%d a=%d min K=%d want %d", n, a, k, want)
					}
				}
				break
			}
		}
	}
}

// Confirm that a search over every single-column exchange budget also
// visits the unrestricted terminal shortcut case when the exchange
// bound is maxed out.
func TestPredictions(t *testing.T) {
	for _, tc := range [][5]int{{3, 52, 45, 42, 40}, {4, 62, 57, 54, 53}, {6, 72, 72, 71, 70}, {8, 68, 68, 68, 68}, {11, 45, 45, 45, 45}} {
		a := tc[0]
		q := 22 - a
		got := [5]int{a, gapJump(a, q), shortJump(a, q), maxBits(a, q, 2), maxBits(a, q, 3)}
		if got != tc || tc[4] != maxBits(a, q, a) {
			t.Fatalf("got %v want %v", got, tc)
		}
	}
}

func TestSmall(t *testing.T) {
	end := 8
	if os.Getenv("FMATRIX_ORDER") == "full" {
		end = 10
	}
	for n := 2; n <= end; n++ {
		for a := 1; a < n; a++ {
			scan(n, a, end)
		}
	}
}
