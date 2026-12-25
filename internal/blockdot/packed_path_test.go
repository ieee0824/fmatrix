//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"testing"
)

// Each uint16 is an ordered coefficient pair. Only its equality to the
// other row matters. One segment, no dense interval or metadata.
type pathBytes struct{ fixed, packed, raw int }

func measurePath(a, b []uint16) pathBytes {
	n, groups := 0, 0
	var pending rightSlots
	for i := len(a) - 1; i >= 0; i-- {
		if a[i] != b[i] {
			n++
			if pending.take(uint32(i), nil) {
				groups++
			}
		}
	}
	return pathBytes{4 * (n - n/8), 4 * (n - n/8 - groups), 4 * (n - 2*groups)}
}

func TestPackedPathTight(t *testing.T) {
	x, y, z := make([]uint16, 263), make([]uint16, 263), make([]uint16, 263)
	for i := range 7 {
		x[i] = 1
	}
	x[255] = 1
	for i := range 8 {
		z[255+i] = 1
	}
	xy, yz, xz := measurePath(x, y), measurePath(y, z), measurePath(x, z)
	if xy != (pathBytes{28, 24, 24}) || yz != xy || xz != (pathBytes{52, 52, 56}) {
		t.Fatal(xy, yz, xz)
	}
}

// Find the metric closure by shortest paths on all 2^11 binary rows.
// Translation by XOR means that shortest paths from zero test every
// pair of endpoints, including the sharp example in TestPackedPathTight.
func TestPackedPathClosure(t *testing.T) {
	basis := [][]int{{0, 1}, {2, 3}, {4}, {5}, {6}, {255}, {256, 257}, {258, 259}, {260}, {261}, {262}}
	n := 1 << len(basis)
	edge := make([]pathBytes, n)
	zero := make([]uint16, 263)
	x := make([]uint16, len(zero))
	for mask := range n {
		for i, units := range basis {
			for _, u := range units {
				x[u] = uint16((mask >> i) & 1)
			}
		}
		b := measurePath(zero, x)
		if b.packed > b.fixed || 6*b.fixed > 7*b.packed {
			t.Fatal("sandwich", mask, b)
		}
		edge[mask] = b
	}
	for _, cost := range []struct {
		kind     func(pathBytes) int
		num, den int
	}{
		{func(b pathBytes) int { return b.fixed }, 1, 1},
		{func(b pathBytes) int { return b.packed }, 13, 12},
		{func(b pathBytes) int { return b.raw }, 7, 6},
	} {
		distance, weight := make([]int, n), make([]int, n)
		visited := make([]bool, n)
		for i, b := range edge {
			distance[i], weight[i] = cost.kind(b), cost.kind(b)
		}
		sharp := false
		for range n {
			best := -1
			for j, d := range distance {
				if !visited[j] && (best < 0 || d < distance[best]) {
					best = j
				}
			}
			visited[best] = true
			if cost.den*weight[best] > cost.num*distance[best] {
				t.Fatal(best, weight[best], distance[best])
			}
			if best != 0 && cost.den*weight[best] == cost.num*distance[best] {
				sharp = true
			}
			for j := range distance {
				distance[j] = min(distance[j], distance[best]+weight[j^best])
			}
		}
		if !sharp {
			t.Fatal("missing sharp endpoint", cost.num)
		}
	}
}

func TestPackedPathManyValues(t *testing.T) {
	rng := rand.New(rand.NewPCG(754, 87))
	for trial := range 4096 {
		n := 1 + rng.IntN(4096)
		x, y, z := make([]uint16, n), make([]uint16, n), make([]uint16, n)
		for i := range x {
			x[i] = uint16(rng.Uint32() & 0x7f7f)
		}
		copy(y, x)
		sum := pathBytes{}
		for step := 0; step < 2+trial%9; step++ {
			copy(z, y)
			edits := 1 + rng.IntN(64)
			for range edits {
				u := rng.IntN(n)
				if rng.IntN(3) == 0 {
					z[u] = x[u]
				} else {
					z[u] = uint16(rng.Uint32() & 0x7f7f)
				}
			}
			b := measurePath(y, z)
			sum.fixed += b.fixed
			sum.packed += b.packed
			sum.raw += b.raw
			y, z = z, y
		}
		direct := measurePath(x, y)
		if direct.fixed > sum.fixed || 12*direct.packed > 13*sum.packed || 6*direct.raw > 7*sum.raw ||
			6*direct.fixed > 7*direct.packed {
			t.Fatal(trial, direct, sum)
		}
		y[rng.IntN(n)] ^= 0x17
		updated := measurePath(x, y)
		if updated.packed > direct.packed+4 || direct.packed > updated.packed+4 ||
			updated.raw > direct.raw+4 || direct.raw > updated.raw+4 {
			t.Fatal("update", trial, direct, updated)
		}
	}
}

func TestPackedNestedOrder(t *testing.T) {
	for _, spread := range []bool{false, true} {
		a, b := make([]uint16, 4096), make([]uint16, 4096)
		total := pathBytes{}
		for g := range 128 {
			copy(b, a)
			for j := range 8 {
				u := 32*g + 4*j
				if spread {
					u = 512*j + 4*g
				}
				b[u] = 0x0101
			}
			step := measurePath(a, b)
			total.fixed += step.fixed
			total.packed += step.packed
			total.raw += step.raw
			a, b = b, a
		}
		expected := pathBytes{3584, 3072, 3072}
		if spread {
			expected = pathBytes{3584, 3584, 4096}
		}
		if total != expected {
			t.Fatal(spread, total, expected)
		}
	}
}
