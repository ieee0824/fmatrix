//go:build exhaustive

package productgrid

import (
	"math/bits"
	"testing"
)

// Exact rank for a binary 2 x 2 x 2 cube kernel by fraction-free
// elimination. All minors are at most 5^12 by Hadamard, so even a
// difference of products in elimination fits a signed 64-bit integer.
func cubeRank(r, c int) int {
	var b [8][8]int64
	m, n := 0, bits.OnesCount(uint(c))
	for i := range 8 {
		if r>>i&1 == 0 {
			continue
		}
		q := 0
		for j := range 8 {
			if c>>j&1 == 0 {
				continue
			}
			b[m][q] = 1 << (3 - bits.OnesCount(uint(i^j)))
			q++
		}
		m++
	}
	k := 0
	prev := int64(1)
	for j := 0; j < n && k < m; j++ {
		i := k
		for i < m && b[i][j] == 0 {
			i++
		}
		if i == m {
			continue
		}
		b[i], b[k] = b[k], b[i]
		piv := b[k][j]
		for l := k + 1; l < m; l++ {
			for q := j + 1; q < n; q++ {
				x := b[l][q]*piv - b[l][j]*b[k][q]
				if x%prev != 0 {
					panic("non-exact elimination")
				}
				b[l][q] = x / prev
			}
		}
		prev = piv
		k++
	}
	return k
}

func TestCubeCuts(t *testing.T) {
	const all = 65535
	rank := make([]int, all+1)
	for z := range rank {
		rank[z] = cubeRank(z&255, 255^(z>>8))
	}
	minRank := [9]int{0, 9, 9, 9, 9, 9, 9, 9, 9}
	cuts := 0
	for z, in := range rank {
		tot := bits.OnesCount(uint(z))
		if tot == 0 || tot > 8 {
			continue
		}
		cuts++
		r, c := z&255, z>>8
		u, v := bits.OnesCount(uint(r)), bits.OnesCount(uint(c))
		for h := range 3 {
			proj := 0
			for x := range 8 {
				if r>>x&1 != 0 {
					proj |= 1 << (x &^ (1 << h))
				}
			}
			if 2*in < 2*bits.OnesCount(uint(proj))-v {
				t.Fatal("projection", r, c, h)
			}
		}
		if u < v {
			u, v = v, u
		}
		w := max(in, rank[z^all])
		q := 2*w + v
		if q*q*q < 8*u*u {
			t.Fatal("product bound", r, c, w)
		}
		minRank[tot] = min(minRank[tot], w)
	}
	t.Log("cuts", cuts, "minima", minRank[1:])
	if cuts != 39202 || minRank != [9]int{0, 1, 1, 2, 2, 3, 3, 3, 2} {
		t.Fatal("cut count or minimum")
	}
	// Each leaf holds exactly one input and one output. Allow arbitrary
	// pairings. Minimize total slots and maximum directional rank
	// independently over all non-plane full binary trees.
	for _, fixed := range []bool{false, true} {
		type cost struct{ slots, width int }
		dp := make([]cost, len(rank))
		states, partitions := 0, 0
		for z := 1; z <= all; z++ {
			n := bits.OnesCount(uint(z & 255))
			if n != bits.OnesCount(uint(z>>8)) || fixed && z&255 != z>>8 {
				continue
			}
			states++
			i, o := rank[z], rank[z^all]
			if n == 1 {
				dp[z] = cost{1 + i + o, max(i, o)}
				continue
			}
			best := cost{1 << 30, 1 << 30}
			for a := (z - 1) & z; a != 0; a = (a - 1) & z {
				b := z ^ a
				if a < b || dp[a].slots == 0 || dp[b].slots == 0 {
					continue
				}
				partitions++
				ia, ib, oa, ob := rank[a], rank[b], rank[a^all], rank[b^all]
				f := i*(ia+ib) + o*(oa+ob) + ia*ob + ib*oa
				best.slots = min(best.slots, dp[a].slots+dp[b].slots+f)
				best.width = min(best.width, max(i, o, dp[a].width, dp[b].width))
			}
			dp[z] = best
		}
		t.Log("fixed", fixed, "states", states, "partitions", partitions, "optima", dp[all])
		if dp[all] != (cost{114, 2}) || !fixed && (states != 12869 || partitions != 1066010) {
			t.Fatal("tree count or optimum")
		}
	}
}
