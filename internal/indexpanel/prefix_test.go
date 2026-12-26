package indexpanel

import (
	"math/rand/v2"
	"testing"
)

// Discrepancy never decreases at a cut of a minimum-slot partition.
// For regular rows, it must be zero at every cut.
func minimumSlots(a []int8, m, k int) (int, bool) {
	prefix := make([][]int, k+1)
	prefix[0] = make([]int, m)
	for j := 1; j <= k; j++ {
		prefix[j] = make([]int, m)
		for i := range m {
			prefix[j][i] = prefix[j-1][i] + int(a[i*k+j-1])
		}
	}
	h := 0
	for i := range m {
		if prefix[k][i] > prefix[k][h] {
			h = i
		}
	}
	reachable := make([]bool, k+1)
	reachable[0] = true
	for j := 1; j <= k; j++ {
		for i := max(0, j-16); i < j && !reachable[j]; i++ {
			if !reachable[i] {
				continue
			}
			ok := true
			for v := range m {
				left, right := prefix[i][h]-prefix[i][v], prefix[j][h]-prefix[j][v]
				if right < left || j-i == 16 && right != left {
					ok = false
					break
				}
			}
			reachable[j] = ok
		}
	}
	return prefix[k][h], reachable[k]
}

func TestSlotLowerBound(t *testing.T) {
	rng := rand.New(rand.NewPCG(1601, 20261226))
	seen := [2]int{}
	// For k<=40 the singleton-column partition uses at most 40
	// panels. Replicate the rows enough that even one extra slot is
	// more expensive than 40 full panel descriptors and right tables.
	// Test via an independent DP instead of allocating such replicas.
	for trial := 0; trial < 500; trial++ {
		k := 2 + rng.IntN(39)
		m := 2 + rng.IntN(4)
		a := make([]int8, m*k)
		degree := 1 + rng.IntN(k)
		for i := range m {
			if trial%2 == 0 {
				degree = 1 + rng.IntN(k)
			}
			for _, j := range rng.Perm(k)[:degree] {
				a[i*k+j] = 1
			}
		}
		limit, possible := minimumSlots(a, m, k)
		best := make([]int, k+1)
		for end := 1; end <= k; end++ {
			best[end] = k + 1
			for start := max(0, end-16); start < end; start++ {
				lo, hi := 17, 0
				for i := range m {
					n := 0
					for _, v := range a[i*k+start : i*k+end] {
						n += int(v)
					}
					lo, hi = min(lo, n), max(hi, n)
				}
				if end-start < 16 || lo == hi {
					best[end] = min(best[end], best[start]+hi)
				}
			}
		}
		if best[k] < limit || possible != (best[k] == limit) {
			t.Fatal("slot discrepancy", trial)
		}
		if trial%2 == 1 {
			last, regular := 0, true
			count := make([]int, m)
			for j := range k {
				ok := true
				for v := range m {
					count[v] += int(a[v*k+j])
					ok = ok && count[v] == count[0]
				}
				if ok {
					regular = regular && j+1-last <= 16
					last = j + 1
				}
			}
			if regular != possible || last != k {
				t.Fatal("prefix condition", trial)
			}
		}
		if possible {
			seen[1]++
		} else {
			seen[0]++
		}
	}
	if seen[0] == 0 || seen[1] == 0 {
		t.Fatal("missing cases")
	}
	t.Logf("minimum slots attained in %d, padding required in %d", seen[1], seen[0])
}

func TestSharp32(t *testing.T) {
	const m, k = 32, 893
	a := make([]int8, m*k)
	for i := range m {
		j := 7 // an empty first panel
		for v := 0; v < 30; v++ {
			for x := range 8 {
				a[i*k+j+8*(i%2)+x] = 1
			}
			j += 16
			if v == 29 {
				break
			}
			if i/2 == v%16 {
				for x := range 7 {
					a[i*k+j+7*(1-i%2)+x] = 1
				}
			}
			j += 14
		}
		if j != k {
			t.Fatal("width")
		}
	}
	b := make([]int8, k*4)
	for j := range b {
		b[j] = int8(47*j - 128)
	}
	want := reference(a, b, m, k)
	for _, x := range []struct {
		mode        Strategy
		slots, cost int
	}{{Minimum, 443, 11048}, {Longest, 886, 18136}} {
		p, err := Pack(a, m, k, x.mode)
		if err != nil || p.Slots() != x.slots || p.Bytes()+4*p.WorkLen4() != x.cost || p.Panels() != 60 || p.maxOnes != 254 {
			t.Fatal("wrong storage at sharp example", x, err)
		}
		check(t, p, b, want)
	}
}
