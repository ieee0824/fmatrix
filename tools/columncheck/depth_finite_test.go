package main

import (
	"math/bits"
	"testing"
)

// FINITE_DEPTH.md. These fixed dimensions and all cross products below
// fit in int64. Keep the floors and the comparisons entirely integral.
const (
	finiteM int64 = 599
	finiteL int64 = 100
	finiteF       = 5 * finiteM * finiteL / 2
	finiteS       = finiteF - finiteM*finiteL
	finiteP       = finiteS / (finiteM + finiteL)
	finiteT int64 = 75
	finiteK int64 = 9632
)

func finiteBand(a, b int64) (h, q int64) {
	return (finiteF - (a+b)*finiteL) / (b + finiteL), finiteS / (finiteM - b + finiteL)
}

func finiteGCD(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Verify each construction, then take all sums with at most 75 calls.
func finiteTable(t *testing.T) [finiteT + 1]int64 {
	t.Helper()
	blocks := [][6]int64{
		// calls, first calls, first rows, p, q, depth
		{7, 3, 300, 299, 225, 897},
		{11, 5, 318, 282, 235, 1410},
		{12, 5, 291, 308, 220, 1540},
		{31, 13, 293, 306, 221, 3978},
		{68, 29, 298, 301, 224, 8729},
		{71, 31, 305, 294, 228, 9114},
		{75, 32, 298, 301, 224, 9632},
	}
	for _, z := range blocks {
		p, q := finiteBand(0, z[2])
		if p != z[3] || q != z[4] || min(z[1]*p, (z[0]-z[1])*q) != z[5] {
			t.Fatalf("bad block %v, capacities %d %d", z, p, q)
		}
	}
	var a [finiteT + 1]int64
	for n := int64(1); n <= finiteT; n++ {
		a[n] = a[n-1] + finiteP
		for _, z := range blocks {
			if n >= z[0] {
				a[n] = max(a[n], a[n-z[0]]+z[5])
			}
		}
	}
	if finiteP != 128 || a[finiteT] != finiteK {
		t.Fatalf("whole=%d last=%d", finiteP, a[finiteT])
	}
	for _, z := range blocks {
		i := z[0]
		if a[i] != z[5] {
			t.Fatalf("block %d does not attain %d", i, a[i])
		}
		for j := int64(1); j < i; j++ {
			if a[j]+a[i-j] >= a[i] {
				t.Fatalf("block %d can be split at %d", i, j)
			}
		}
	}
	return a
}

func TestDepthFinitePeriod(t *testing.T) {
	a := finiteTable(t)
	p, q := finiteBand(0, 298)
	g := finiteGCD(p, q)
	if finiteT*g != p+q || finiteK*g != p*q || finiteT*finiteP >= finiteK {
		t.Fatal("75/9632 must be attained and strictly improve on 1/P")
	}
	if finiteGCD(finiteT, finiteK) != 1 {
		t.Fatal("rate is not in lowest terms")
	}
	u := func(n int64) int64 { return n/finiteT*finiteK + a[n%finiteT] }
	for r := range finiteT {
		for s := range finiteT {
			if u(r+s) < u(r)+u(s) {
				t.Fatalf("not superadditive at %d+%d", r, s)
			}
		}
	}
	var profitable, longest int64
	for b := int64(1); b < finiteM; b++ {
		p, q := finiteBand(0, b)
		if (p+q)*finiteK < p*q*finiteT {
			t.Fatalf("cheaper rate at %d", b)
		}
		if p*q <= finiteP*(p+q) {
			continue
		}
		profitable++
		period := (p + q) / finiteGCD(p, q)
		longest = max(longest, period)
		for n := int64(1); n <= period; n++ {
			// Check every allocation, independently of the crossing formula.
			for j := int64(0); j <= n; j++ {
				if min(j*p, (n-j)*q) > u(n) {
					t.Fatalf("cut=%d calls=%d first=%d exceeds %d", b, n, j, u(n))
				}
			}
		}
	}
	if profitable != 76 || longest != 558 {
		t.Fatalf("profitable=%d longest=%d", profitable, longest)
	}
}

func TestDepthFiniteExclusion(t *testing.T) {
	a := finiteTable(t)
	// theta/finiteK bounds n-K*C if any schedule beats A(n).
	theta, at := int64(-finiteT), int64(0)
	for n := range finiteT {
		if v := n*finiteK - (a[n]+1)*finiteT; v > theta {
			theta, at = v, n
		}
	}
	if theta != 537 || at != 66 || a[at] != 8468 {
		t.Fatalf("theta numerator=%d at %d with depth %d", theta, at, a[at])
	}
	// DEPTH_BOUND sections 3 and 4 give E >= 2/5 in this range.
	if finiteM > 6*finiteL || 5*(finiteM+finiteL)+2*finiteL != 5*739 {
		t.Fatal("wrong geometric bound")
	}
	left, right := finiteP*(739*finiteK-finiteT*finiteS), theta*finiteS
	if theta >= finiteK || left <= right || left != 48550144 || right != 48249450 {
		t.Fatalf("insufficient margin %d vs %d", left, right)
	}
	margin := func(a, b int64) int64 {
		h, q := finiteBand(a, b)
		return (finiteK-theta)*q - h*(finiteT*q-finiteK)
	}
	first := finiteM
	for b := int64(1); b < finiteM; b++ {
		if margin(0, b) <= 0 {
			first = min(first, b)
		}
	}
	if first != 183 {
		t.Fatalf("first height=%d", first)
	}
	least := margin(first, 1)
	for b := int64(1); first+b < finiteM; b++ {
		least = min(least, margin(first, b))
	}
	if least != 187099 {
		t.Fatalf("minimum second margin=%d", least)
	}
}

func TestDepthFiniteCounts(t *testing.T) {
	a := finiteTable(t)
	var extra int64
	for k := int64(1); k <= finiteK; k++ {
		n := (k*finiteT + finiteK - 1) / finiteK
		if a[n-1] >= k {
			t.Fatalf("lower bound too large at %d", k)
		}
		if a[n] < k {
			if n == finiteT || a[n+1] < k {
				t.Fatalf("more than one extra call at %d", k)
			}
			extra++
		}
	}
	if extra != 284 {
		t.Fatalf("extra calls in the first period: %d", extra)
	}
	for _, row := range [][4]int64{
		// requested depth, lower bound, depth at that bound, minimum calls
		{385, 3, 384, 4},
		{1153, 9, 1153, 9},
		{6017, 47, 6030, 47},
		{8468, 66, 8468, 66},
		{8469, 66, 8468, 67},
	} {
		k, n, depth, calls := row[0], row[1], row[2], row[3]
		if (k*finiteT+finiteK-1)/finiteK != n || a[n] != depth || a[calls-1] >= k || a[calls] < k {
			t.Fatalf("invalid example %v", row)
		}
	}
	fixed := 9 * finiteP
	for b := int64(1); b < finiteM; b++ {
		p, q := finiteBand(0, b)
		for j := int64(1); j < 9; j++ {
			fixed = max(fixed, min(j*p, (9-j)*q))
		}
	}
	if fixed != 1152 {
		t.Fatalf("fixed nine-call depth=%d", fixed)
	}
}

// Exercise the unrestricted residue DP on 3 x 2. Each of the 21
// rectangles can use any nonempty row and column subsets.
func TestDepthFiniteOrders(t *testing.T) {
	const cells = 6
	type rect struct{ mask, edge int }
	var rects []rect
	for rows := 1; rows < 8; rows++ {
		for cols := 1; cols < 4; cols++ {
			mask := 0
			for i := range 3 {
				if rows>>i&1 != 0 {
					mask |= cols << (2 * i)
				}
			}
			rects = append(rects, rect{mask, bits.OnesCount(uint(rows)) + bits.OnesCount(uint(cols))})
		}
	}
	var covers [][]int
	var cover func(int, []int)
	cover = func(left int, path []int) {
		if left == 0 {
			covers = append(covers, append([]int(nil), path...))
			return
		}
		for i, r := range rects {
			if r.mask&left == r.mask && r.mask&(left&-left) != 0 {
				cover(left^r.mask, append(path, i))
			}
		}
	}
	cover(1<<cells-1, nil)
	if len(rects) != 21 || len(covers) != 48 {
		t.Fatalf("rectangles=%d covers=%d", len(rects), len(covers))
	}
	type state [21]byte
	var rank [cells]int
	orders, best := 0, 5 // five whole-board calls are feasible
	var visit func(int)
	visit = func(n int) {
		if n < cells {
			for j := range cells {
				if rank[j] == 0 {
					rank[j] = n + 1
					visit(n + 1)
					rank[j] = 0
				}
			}
			return
		}
		orders++
		var h state
		for i, r := range rects {
			last := 0
			for j := range cells {
				if r.mask>>j&1 != 0 {
					last = max(last, rank[j])
				}
			}
			h[i] = byte((15 - last) / r.edge)
		}
		dp := map[state]int{{}: 0}
		for range 5 {
			next := make(map[state]int)
			for s, cost := range dp {
				for _, d := range covers {
					u, c := s, cost
					for _, i := range d {
						if u[i] == 0 {
							c++
						}
						u[i] = (u[i] + 1) % h[i]
					}
					if c < best {
						if old, ok := next[u]; !ok || c < old {
							next[u] = c
						}
					}
				}
			}
			dp = next
		}
		for _, cost := range dp {
			best = min(best, cost)
		}
	}
	visit(0)
	if orders != 720 || best != 4 {
		t.Fatalf("orders=%d calls=%d", orders, best)
	}
}
