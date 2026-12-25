//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

var rightLimits = [8]uint32{0, 63, 127, 127, 255, 255, 255, 255}

func validRight(x [8]uint32) bool {
	for j, v := range x {
		if j > 0 && x[j-1] >= v || v-x[0] > rightLimits[j] {
			return false
		}
	}
	return true
}

func testRight(t *testing.T, x []uint32, want int) {
	var q, countOnly rightSlots
	var found [8]uint32
	got, used := 0, uint64(0)
	for j := len(x) - 1; j >= 0; j-- {
		take := q.take(x[j], &found)
		if countOnly.take(x[j], nil) != take || q != countOnly || q.n > 11 {
			t.Fatal("queue", x, j, q, countOnly)
		}
		if take {
			if !validRight(found) || found[0] != x[j] {
				t.Fatal("invalid", x, found)
			}
			for _, v := range found {
				k, ok := slices.BinarySearch(x, v)
				bit := uint64(1) << k
				if !ok || k < j || used&bit != 0 {
					t.Fatal("not an unused slot", v, x, found)
				}
				used |= bit
			}
			got++
		}
	}
	if got != want {
		t.Fatal("optimum", x, got, want)
	}
}

// For each universe, enumerate every legal set of size eight, every
// partition of a 16-subset into two eights, then take the maximum
// over submasks. No anchor or scan rule is involved.
func TestRightAllSubsets(t *testing.T) {
	for _, entire := range [][18]uint32{
		{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 198, 199, 200, 256, 257},
		{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 256, 257, 258, 259, 260},
		{0, 63, 64, 65, 66, 127, 128, 129, 190, 191, 192, 193, 254, 255, 256, 257, 318, 319},
		{3360, 3425, 3487, 3530, 3596, 3658, 3712, 3777, 3839, 3840, 3903, 3904, 3957, 3966, 3968, 4012, 4053, 4095},
	} {
		best := make([]uint8, 1<<len(entire))
		for mask := range best {
			switch bits.OnesCount(uint(mask)) {
			case 8:
				var x [8]uint32
				j := 0
				for m := mask; m != 0; m &= m - 1 {
					x[j] = entire[bits.TrailingZeros(uint(m))]
					j++
				}
				if validRight(x) {
					best[mask] = 1
				}
			case 16:
				rest := mask & (mask - 1)
				for part := rest; part != 0; part = (part - 1) & rest {
					if best[part] == 1 && best[mask^part] == 1 {
						best[mask] = 2
						break
					}
				}
			}
		}
		var subset [18]uint32
		for mask := range best {
			n := 0
			for m := mask; m != 0; m &= m - 1 {
				j := bits.TrailingZeros(uint(m))
				best[mask] = max(best[mask], best[mask^(1<<j)])
				subset[n] = entire[j]
				n++
			}
			testRight(t, subset[:n], int(best[mask]))
		}
	}
}

// Independently select a subset of leaders. Then match the seven
// requests for each one to distinct later positions by augmenting paths.
// Reordering requests of one leader never harms feasibility, since the
// distance limits are nondecreasing. Supports at most 63 positions.
func rightMatchingOracle(x []uint32) int {
	if len(x) > 63 {
		panic("small inputs only")
	}
	var edges [63][7]uint64
	for i, u := range x {
		for j := i + 1; j < len(x); j++ {
			for h, d := range rightLimits[1:] {
				if x[j]-u <= d {
					edges[i][h] |= uint64(1) << j
				}
			}
		}
	}
	var occupant [63]uint64
	var seen uint64
	var augment func(uint64) bool
	augment = func(legal uint64) bool {
		for left := legal &^ seen; left != 0; left &= left - 1 {
			bit := left & -left
			if seen&bit != 0 {
				continue
			}
			seen |= bit
			i := bits.TrailingZeros64(bit)
			if occupant[i] == 0 || augment(occupant[i]) {
				occupant[i] = legal
				return true
			}
		}
		return false
	}
	feasible := func(leaders uint64) bool {
		clear(occupant[:len(x)])
		for m := leaders; m != 0; m &= m - 1 {
			for _, allowed := range edges[bits.TrailingZeros64(m)] {
				seen = leaders
				if !augment(allowed) {
					return false
				}
			}
		}
		return true
	}
	var choose func(uint64, int, int) bool
	choose = func(leaders uint64, next, need int) bool {
		if need == 0 {
			return feasible(leaders)
		}
		for j := next; j <= len(x)-8*need; j++ {
			if choose(leaders|uint64(1)<<j, j+1, need-1) {
				return true
			}
		}
		return false
	}
	for n := len(x) / 8; n > 0; n-- {
		if choose(0, 0, n) {
			return n
		}
	}
	return 0
}

func TestRightMatching(t *testing.T) {
	rng := rand.New(rand.NewPCG(857, 91285))
	for trial := range 2400 {
		n := 16 + rng.IntN(19)
		span := []int{220, 310, 480, 640, 920, 1500, 4096}[trial%7]
		var x []uint32
		for len(x) < n {
			p := uint32(rng.IntN(span))
			if !slices.Contains(x, p) {
				x = append(x, p)
			}
		}
		slices.Sort(x)
		testRight(t, x, rightMatchingOracle(x))
	}
}

func TestRightTightQueue(t *testing.T) {
	var q rightSlots
	for _, p := range []uint32{199, 198, 197, 196, 195, 194, 193, 67, 66, 65, 1} {
		if q.take(p, nil) {
			t.Fatal("unexpected octet")
		}
	}
	if q.n != 11 || !q.take(0, nil) || q.n != 4 {
		t.Fatal(q)
	}
	// The nearest eight at the rightmost possible leader give one,
	// whereas selecting the furthest compatible positions gives two.
	x := []uint32{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 256, 257, 258}
	nearest := 0
	for n := len(x); n >= 8; {
		if validRight([8]uint32(x[n-8 : n])) {
			n -= 8
			nearest++
		} else {
			n--
		}
	}
	if nearest != 1 || rightMatchingOracle(x) != 2 {
		t.Fatal(nearest, x)
	}
	testRight(t, x, 2)
}
