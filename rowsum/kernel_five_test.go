//go:build exhaustive

package rowsum

import (
	"math/bits"
	"testing"
)

// Project onto all but one coordinate per nonempty row. This is
// injective on square vectors because their row sums vanish, even
// over GF(2). Five atoms have up to 75 nonzeros across the 26 possible
// nonsingleton sets, but only 49 independent row coordinates.
func projectedRank5(rows []int) int {
	var cells [26][5]uint64
	var basis [64]uint64
	var count, rank int
	for i, r := range rows {
		for rest := r & (r - 1); rest != 0; rest &= rest - 1 {
			if count >= 64 {
				panic("projected rank dimension")
			}
			cells[i][bits.TrailingZeros(uint(rest))] = 1 << count
			count++
		}
		for j := range i {
			overlap := r & rows[j]
			if overlap&(overlap-1) == 0 {
				continue
			}
			x := bits.TrailingZeros(uint(overlap))
			for rest := overlap & (overlap - 1); rest != 0; rest &= rest - 1 {
				y := bits.TrailingZeros(uint(rest))
				v := cells[i][x] ^ cells[i][y] ^ cells[j][x] ^ cells[j][y]
				for v != 0 {
					h := bits.TrailingZeros64(v)
					if basis[h] == 0 {
						basis[h] = v
						rank++
						break
					}
					v ^= basis[h]
				}
			}
		}
	}
	return rank
}

func sumGap5(rows []int, cost int) int {
	v := projectedRank5(rows) + cost
	for _, r := range rows {
		v -= max(0, bits.OnesCount(uint(r))-1)
	}
	return v
}

// This is a finite check, not a valid reduction for arbitrary sizes.
// TestUnsafeCellDeletion gives a counterexample with ten atoms.
func testCells5(t *testing.T, o *family5, rows []int, cost int) (int, bool) {
	t.Helper()
	b, _, d := affected(fromMasks(rows, 5))
	var shape uint32
	changed := false
	for i, r := range b {
		shape |= o.bit[r]
		changed = changed || rows[i] != r
	}
	f := sumGap5(rows, cost)
	g := sumGap5(b, int(o.cost[shape]))
	if f != g || f < 0 || (d == 0) != (f == 0) {
		t.Fatal("rank gap", rows, b, cost, d, f, g)
	}
	return f, changed
}

func checkSortedFive(t *testing.T, o *family5) {
	var rows [5]int
	var total, changed, zero int
	var walk func(int, int, uint32)
	walk = func(i, low int, target uint32) {
		if i == len(rows) {
			f, edits := testCells5(t, o, rows[:], int(o.cost[target]))
			total++
			if edits {
				changed++
			}
			if f == 0 {
				zero++
			}
			return
		}
		for r := low; r < 32; r++ {
			rows[i] = r
			walk(i+1, r, target|o.bit[r])
		}
	}
	walk(0, 0, 0)
	if total != 376992 {
		t.Fatal(total)
	}
	t.Log("row-sorted 5 by 5", total, "changed", changed, "gap zero", zero)
}
