package factorgrid

import (
	"math/bits"
	"testing"
)

// The independent oracle uses bit masks for sets. Test every interval,
// all possible held sources, and all possible sequences of hand-offs.
func carryOracle(masks []int, width int) carryCost {
	var walk func([]int, int) bool
	walk = func(a []int, prev int) bool {
		if len(a) == 1 {
			return true
		}
		for b := a[0] & a[1] &^ prev; b != 0; b &= b - 1 {
			if walk(a[1:], b&-b) {
				return true
			}
		}
		return false
	}
	dp := make([]carryCost, len(masks)+1)
	for i := 1; i <= len(masks); i++ {
		k := bits.OnesCount(uint(masks[i-1]))
		common := masks[i-1]
		for j := i - 1; j >= 0; j-- {
			if bits.OnesCount(uint(masks[j])) != k {
				break
			}
			common &= masks[j]
			t := i - j
			offer := func(indices, reads int) {
				w := carryCost{bits: dp[j].bits + 64 + int64(width*indices+reads), reads: dp[j].reads + reads}
				if dp[i].bits == 0 || w.better(dp[i]) {
					dp[i] = w
				}
			}
			offer(k*t, k*t)
			if t < 2 || k == 0 {
				continue
			}
			held := k*t - t + 1
			if common != 0 || k >= 2 && walk(masks[j:i], 0) {
				offer(held, held)
			}
			shift := func(skip int) bool {
				up, down := true, true
				for v := j + 1; v < i; v++ {
					a, b := masks[v-1]&^skip, masks[v]&^skip
					up = up && a<<1 == b
					down = down && b<<1 == a
				}
				return up || down
			}
			if shift(0) {
				if masks[j]&(masks[j]<<1) != 0 {
					offer(k, held)
				} else {
					offer(k, k*t)
				}
			}
			for u := common; k >= 2 && u != 0; u &= u - 1 {
				if shift(u & -u) {
					offer(k, held)
				}
			}
		}
	}
	return dp[len(masks)]
}

func TestMergeCarryAllFourByFour(t *testing.T) {
	// All row orders matter. Repeated rows and zeros are included.
	for z := 0; z < 1<<16; z++ {
		var masks [4]int
		var offset [5]int
		var refs [16]uint32
		n := 0
		for i := range masks {
			masks[i] = z >> (4 * i) & 15
			for j := range 4 {
				if masks[i]>>j&1 != 0 {
					refs[n] = uint32(j + 1)
					n++
				}
			}
			offset[i+1] = n
		}
		a := carryInput{base: 5, offset: offset[:], refs: refs[:n]}
		width := 16
		if z%2 != 0 {
			width = 32
		}
		_, got := a.optimize(width)
		if want := carryOracle(masks[:], width); got != want {
			t.Fatal(masks, got, want)
		}
	}
}

func TestMergeCarryNoLocalGreed(t *testing.T) {
	// The shared term in the first two rows saves two bytes. Splitting
	// off those rows costs eight bytes. All four stay in one raw run.
	a := carryInput{base: 17, offset: []int{0, 2, 4, 6, 8},
		refs: []uint32{1, 7, 1, 13, 3, 10, 5, 16}}
	trace, z := a.optimize(16)
	if trace[3].run != makeCarryRun(carryPlain, 4, 2) || z.bits != 64+8*17 {
		t.Fatal(trace, z)
	}
}
