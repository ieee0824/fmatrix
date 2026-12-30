package main

import (
	"math/bits"
	"testing"
)

// This verifier uses binary row supports directly. All sums are small
// nonnegative integers. No planner, sparse events or fitted prices are used.
func transferMatrix(k int) ([]uint64, [3]uint64) {
	d := 3*k + 1
	z := uint64(1) << (d - 1)
	a := make([]uint64, d)
	x := [3]uint64{0, z, z} // X_A, X_Z, X_B
	var shared uint64
	for i := range k {
		first := uint64(1) << (2 * i)
		second := first << 1
		a[i] = first | second | z
		a[2*k+i] = second
		shared |= second
		x[0] |= first
	}
	for j := range k {
		u := uint64(1) << (2*k + j)
		a[k+j] = shared | u | z
		if j < k-1 {
			x[2] |= u
		}
	}
	a[3*k] = z
	return a, x
}

// Exhibiting a column permutation to unit upper triangular form proves
// that the determinant is +/-1 over the integers, even before reduction.
func transferCheckMatrix(t *testing.T, k int, a []uint64, x [3]uint64) {
	t.Helper()
	d := 3*k + 1
	full := (uint64(1) << d) - 1
	if len(a) != d || bits.OnesCount64(x[0]) != k || bits.OnesCount64(x[2]) != k ||
		x[0]&x[2] != 0 || x[1] != uint64(1)<<(d-1) || (x[0]|x[2])&^full != 0 {
		t.Fatal("bad dimensions or RHS supports", k)
	}
	var pivots uint64
	for i, row := range a {
		col := d - 1
		switch {
		case i < k:
			col = 2 * i
		case i < 2*k:
			col = 2*k + (i - k)
		case i < 3*k:
			col = 2*(i-2*k) + 1
		}
		bit := uint64(1) << col
		if row&bit == 0 || row&pivots != 0 || row&^full != 0 {
			t.Fatalf("k=%d row %d violates triangular form", k, i)
		}
		pivots |= bit
	}
	if pivots != full {
		t.Fatal("missing pivot", k)
	}
}

type transferBill struct {
	a, z, b int // actual prices on the three columns
	g       int // number of cuts after a_i on the rightmost path
}

func transferSplit(t *testing.T, rows []uint64, x [3]uint64, l, cut, r int) transferBill {
	low := func(i int) uint64 { return (uint64(1) << i) - 1 }
	left, right := low(cut)^low(l), low(r)^low(cut)
	seen := make(map[uint64]bool)
	var actual, proxy [3]int
	for _, row := range rows {
		u := row & (left | right)
		if seen[u] || u&left == 0 || u&right == 0 {
			continue
		}
		seen[u] = true
		for j, input := range x {
			p := bits.OnesCount64(u & left & input)
			q := bits.OnesCount64(u & right & input)
			if p != 0 {
				actual[j]++
				proxy[j] += 9
			}
			if q != 0 {
				actual[j]++
				proxy[j] += 9
			}
			if p != 0 && q != 0 {
				actual[j]++
			}
			if p+q != 0 {
				proxy[j] -= 3
			}
		}
	}
	g, separated := 0, 0
	if right&x[1] != 0 {
		// Each active u_j is separated from z at exactly one split.
		separated = bits.OnesCount64(left & x[2])
		if cut < 2*((len(rows)-1)/3) && cut%2 == 1 {
			g = 1
		}
	}
	if proxy[0] != 6*actual[0] || proxy[1] != 6*actual[1] || proxy[2] != 6*actual[2]-3*separated {
		t.Fatalf("proxy identity failed on [%d,%d,%d)", l, cut, r)
	}
	return transferBill{actual[0], actual[1], actual[2], g}
}

// Keep every attainable joint cost vector and its multiplicity. In
// particular we never combine separate minima on incompatible trees.
func transferTrees(t *testing.T, rows []uint64, x [3]uint64) map[transferBill]uint64 {
	d := len(rows)
	type cell map[transferBill]uint64
	dp := make([][]cell, d)
	for l := range d {
		dp[l] = make([]cell, d+1)
		dp[l][l+1] = cell{transferBill{}: 1}
	}
	for length := 2; length <= d; length++ {
		for l := 0; l+length <= d; l++ {
			r := l + length
			next := make(cell)
			for cut := l + 1; cut < r; cut++ {
				root := transferSplit(t, rows, x, l, cut, r)
				for p, m := range dp[l][cut] {
					for q, n := range dp[cut][r] {
						w := transferBill{
							p.a + q.a + root.a, p.z + q.z + root.z,
							p.b + q.b + root.b, p.g + q.g + root.g,
						}
						if n > (^uint64(0)-next[w])/m {
							t.Fatal("tree multiplicity overflow")
						}
						next[w] += m * n
					}
				}
			}
			dp[l][r] = next
		}
	}
	return dp[0][d]
}

// Compare every empirical mixture on a finite grid, including both
// decision boundaries and the two distributions at beta=1/2.
func transferMixtures(t *testing.T, k int, states map[transferBill]uint64) {
	p := 2 * (k + 2)
	for b := 0; b <= p; b++ {
		var best int
		for w := range states {
			cost := (p-b)*w.a + b*w.b
			if best == 0 || cost < best {
				best = cost
			}
		}
		for w := range states {
			if (p-b)*w.a+b*w.b != best {
				continue
			}
			switch {
			case 2*b > p:
				if w.g != 0 {
					t.Fatal("expected g=0", k, b, w)
				}
			case 2*b == p:
				if w.g > 1 {
					t.Fatal("expected g in {0,1}", k, b, w)
				}
			case b*(k+2) > p:
				if w.g != 1 {
					t.Fatal("expected g=1", k, b, w)
				}
			case b*(k+2) == p:
				if w.g < 1 {
					t.Fatal("expected g>=1", k, b, w)
				}
			default:
				if w.g != k {
					t.Fatal("expected g=k", k, b, w)
				}
			}
		}
	}
}

func TestTransferEnvelope(t *testing.T) {
	// d<=37. Catalan(36) fits in uint64, Catalan(37) does not.
	for _, k := range []int{2, 3, 4, 5, 6, 8, 10, 12} {
		a, x := transferMatrix(k)
		transferCheckMatrix(t, k, a, x)
		states := transferTrees(t, a, x)
		hit := make([]bool, k+1)
		var trees uint64
		for w, n := range states {
			if w.g < 0 || w.g > k || w.a != 2*k-w.g {
				t.Fatal("first price", k, w)
			}
			z := k + w.g + k*max(1, w.g)
			b := z + 3*(k-1)
			if w.z < z || w.b < b {
				t.Fatal("below envelope", k, w)
			}
			if w.z == z && w.b == b {
				hit[w.g] = true
			}
			trees += n
		}
		for g, ok := range hit {
			if !ok {
				t.Fatal("missing simultaneous witness", k, g)
			}
		}
		catalan := make([]uint64, len(a))
		catalan[0] = 1
		for i := 1; i < len(a); i++ {
			for j := range i {
				catalan[i] += catalan[j] * catalan[i-1-j]
			}
		}
		if trees != catalan[len(a)-1] {
			t.Fatal("tree count", k, trees)
		}
		transferMixtures(t, k, states)
		t.Logf("k=%d d=%d trees=%d joint states=%d", k, len(a), trees, len(states))
	}
}

// For four leaves, maximize over every corner of a ten-split box.
// Split IDs follow the triples (left, cut, right) below:
// 012 123 234 013 023 124 134 014 024 034.
func TestTransferHoldout(t *testing.T) {
	trees := [][3]int{{7, 5, 2}, {7, 6, 1}, {8, 0, 2}, {9, 3, 1}, {9, 4, 0}}
	lower := [10]int{0, 1, 0, 2, 5, 1, 0, 3, 3, 0}
	upper := [10]int{2, 1, 7, 4, 8, 2, 1, 8, 4, 5}
	sum := func(x [10]int, tree [3]int) int { return x[tree[0]] + x[tree[1]] + x[tree[2]] }
	smallest := func(x [10]int) int {
		value := sum(x, trees[0])
		for _, tree := range trees[1:] {
			value = min(value, sum(x, tree))
		}
		return value
	}
	for _, h := range trees {
		for _, num := range []int{5, 6, 10} { // beta=num/5
			var w [10]int
			for i := range w {
				w[i] = num * lower[i]
			}
			for _, i := range h {
				w[i] = 5*upper[i] + (num-5)*lower[i]
			}
			bound := 5*sum(upper, h) - smallest(w)
			var worst int
			for mask := range 1 << len(w) {
				corner := lower
				for j := range w {
					if mask&(1<<j) != 0 {
						corner[j] = upper[j]
					}
				}
				gap := 5*sum(corner, h) - num*smallest(corner)
				if mask == 0 || gap > worst {
					worst = gap
				}
			}
			if bound != worst {
				t.Fatalf("h=%v beta=%d/5 got %d want %d", h, num, bound, worst)
			}
		}
	}
}
