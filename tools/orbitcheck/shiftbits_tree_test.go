package main

import (
	"math/bits"
	"slices"
	"testing"
)

// Two groups of 5 and 4 rows. Include duplicates, signed opposites,
// constant offsets and a value equal to its own negation modulo 2^64.
type shiftBitsColumn [9]uint64

func shiftBitsVector(i int) shiftBitsColumn {
	val := [4]uint64{0, 1, ^uint64(0), 1 << 63}
	a, b := val[i&3], val[i>>2]
	return shiftBitsColumn{a, b, 0, 0, a + a, b, b, a + b, a - b}
}

// Independently try every potential shift, including zero. A single
// sign must be used for both groups. Do not charge the tree edge yet.
func shiftBitsDistance(x, y shiftBitsColumn, neg, arithmetic bool) int {
	sum := 0
	for _, span := range [][2]int{{0, 5}, {5, 9}} {
		var diff [6]uint64
		size := span[1] - span[0]
		for k := range size {
			i := span[0] + k
			diff[k] = y[i] - x[i]
			if neg {
				diff[k] = y[i] + x[i]
			}
		}
		best := size
		for _, offset := range diff[:size+1] {
			cost := 0
			for _, d := range diff[:size] {
				if d != offset {
					cost++
				}
			}
			if arithmetic && offset != 0 {
				cost++
			}
			best = min(best, cost)
		}
		sum += best
	}
	return sum
}

var shiftBitsEnds = [6][2]int{{0, 1}, {0, 2}, {0, 3}, {1, 2}, {1, 3}, {2, 3}}

// Brute-force every three-edge tree. Three distinct undirected edges
// on four vertices connect them iff no vertex is isolated.
func shiftBitsTree(allowed int, price [6]int) [3]int {
	best := [3]int{100, 100, 100}
	for mask := 1; mask < 64; mask++ {
		if mask&allowed != mask || bits.OnesCount(uint(mask)) != 3 {
			continue
		}
		vertices, k := 0, 0
		var cur [3]int
		for id, ends := range shiftBitsEnds {
			if mask>>id&1 != 0 {
				vertices |= 1<<ends[0] | 1<<ends[1]
				cur[k] = price[id]
				k++
			}
		}
		if vertices == 15 && cur[0]+cur[1]+cur[2] < best[0]+best[1]+best[2] {
			best = cur
		}
	}
	slices.Sort(best[:])
	return best
}

func TestShiftBitsSignedForest(t *testing.T) {
	count, suboptimal, rootNeeded, signImproves := 0, 0, 0, 0
	for code := range 1 << 12 {
		cols := [4]shiftBitsColumn{{}, shiftBitsVector(code & 15),
			shiftBitsVector(code >> 4 & 15), shiftBitsVector(code >> 8)}
		for _, arithmetic := range []bool{false, true} {
			var d [2][6]int
			for j, e := range shiftBitsEnds {
				for sign := range 2 {
					d[sign][j] = shiftBitsDistance(cols[e[0]], cols[e[1]], sign != 0, arithmetic)
				}
			}
			for signs := 1; signs <= 2; signs++ {
				var price [6]int
				for j, e := range shiftBitsEnds {
					price[j] = d[0][j]
					if signs == 2 && d[1][j] < price[j] {
						price[j] = d[1][j]
						signImproves++
					}
					if arithmetic {
						price[j] *= 2
						if e[0] != 0 {
							price[j]++
						}
					}
				}
				// Simulate a successful but adverse run with xi=1/2.
				// Keep all grey-zone pairs, worst distance first. Within
				// a distance, prefer nonroot edges before root edges.
				label := [4]int{0, 1, 2, 3}
				forest := 0
				last := 9
				if arithmetic {
					last = 11
				}
				for threshold := 0; ; threshold = min(last, 3*(threshold+1)/2) {
					for dist := threshold * 3 / 2; dist >= 0; dist-- {
						for sign := range signs {
							for j := 5; j >= 0; j-- {
								if d[sign][j] != dist {
									continue
								}
								e := shiftBitsEnds[j]
								x, y := label[e[0]], label[e[1]]
								if x == y {
									continue
								}
								forest |= 1 << j
								for i, v := range label {
									if v == x {
										label[i] = y
									}
								}
							}
						}
					}
					if threshold == last {
						break
					}
				}
				if bits.OnesCount(uint(forest)) != 3 {
					t.Fatal("incomplete", code, signs, arithmetic, forest)
				}
				want := shiftBitsTree(63, price)
				got := shiftBitsTree(forest|7, price)
				without := shiftBitsTree(forest, price)
				for j := range got {
					if got[j] < want[j] || 4*got[j] > 9*want[j] {
						t.Fatal(code, signs, arithmetic, price, forest, got, want)
					}
					if got[j] > want[j] {
						suboptimal++
					}
					if arithmetic && 4*without[j] > 9*want[j] {
						rootNeeded++
					}
				}
				count++
			}
		}
	}
	if count != 16384 || suboptimal == 0 || rootNeeded == 0 || signImproves == 0 {
		t.Fatal(count, suboptimal, rootNeeded, signImproves)
	}
}
