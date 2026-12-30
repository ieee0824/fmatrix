//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

// Compute the real score directly from assigned rows and emitted
// recipes. The optimizer's transformed fees are deliberately absent.
func (s *bundleStats) direct(mask uint16, singles bool) int {
	if s.total == 0 {
		return 0
	}
	used, rows, pairs, slots := 0, 0, 0, 0
	for h, c := range s.free {
		if mask&(1<<h) != 0 {
			rows += s.rows[h]
			pairs += s.pairs[h]
			used++
			slots += c - s.pairs[h]
		}
	}
	if singles {
		more := min(s.total-rows, slots)
		rows += more
		pairs += more
	}
	gain := 13*rows - 10*pairs - 61*used
	if rows == s.total {
		gain += 33 + 6*((s.m+255)/256)
	}
	return gain
}

func (s *bundleStats) check(t *testing.T) {
	t.Helper()
	var all, locked uint16
	for h, c := range s.free {
		if c > 0 {
			all |= 1 << h
		}
		if s.pairs[h] > 0 {
			locked |= 1 << h
		}
	}
	var want [3]int
	want[1] = s.direct(locked, true)
	for mask := all; ; mask = (mask - 1) & all {
		full := s.direct(mask, true)
		want[0] = max(want[0], full)
		if mask&locked == locked {
			want[1] = max(want[1], full)
		}
		want[2] = max(want[2], s.direct(mask, false))
		if mask == 0 {
			break
		}
	}
	for j := range 3 {
		var mask uint16
		var score int
		if j == 2 {
			mask, score = s.trim()
		} else {
			mask, score = s.choose(j == 1)
		}
		if mask&^all != 0 || j == 1 && mask&locked != locked ||
			score != want[j] || s.direct(mask, j != 2) != score {
			t.Fatalf("mode %d selected %x gain %d want %v stats %+v", j, mask, score, want, s)
		}
	}
}

func TestBundleOptimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(73, 291))
	for trial := range 4800 {
		var s bundleStats
		n := 1 + rng.IntN(10)
		for j := range n {
			h := (trial + j) % 16
			s.free[h] = rng.IntN(27)
			a := rng.IntN(min(s.free[h], 5) + 1)
			s.pairs[h] = a
			for range a {
				s.rows[h] += 2 + rng.IntN(4)
			}
			s.total += s.rows[h]
		}
		if trial%4 > 0 {
			s.total += rng.IntN(151)
		}
		s.m = max(1, s.total+rng.IntN(2049))
		s.check(t)
	}
	var s bundleStats
	s.m, s.total = 65536, 65536
	for h := 1; h <= 15; h++ {
		s.free[h] = 255
	}
	s.check(t) // all 915 fees and the highest mask bit
	s.rows[15], s.pairs[15] = 65536, 1
	s.check(t) // effective capacity above 65535
	s.rows[15] = 65535
	s.check(t)
	s = bundleStats{m: 256, total: 20}
	s.free[1] = 22
	s.check(t) // taking 20 singles pays only because the stream closes
	s.total, s.free[1] = 21, 20
	s.check(t) // -1 when we cannot close
}

func TestBundleFrozenAssignments(t *testing.T) {
	// Exhaust tiny choices with and without each individual repeat,
	// including allocating a singleton instead of a repeated pair.
	for a := 2; a <= 6; a++ {
		for b := 2; b <= 6; b++ {
			for c := 2; c <= 6; c++ {
				for left := 0; left <= 9; left++ {
					s := bundleStats{total: a + b + c + left, m: 512}
					s.free[0], s.free[2] = 4, 3
					s.rows[0], s.rows[2] = a+b, c
					s.pairs[0], s.pairs[2] = 2, 1
					best := 0
					for choice := range 8 {
						x, y, z := choice&1, choice>>1&1, choice>>2
						for u := 0; u <= 4-x-y; u++ {
							for v := 0; v <= 3-z; v++ {
								n := x*a + y*b + z*c + u + v
								if n > s.total {
									continue
								}
								gain := 13*n - 10*(x+y+z+u+v)
								if x+y+u > 0 {
									gain -= 61
								}
								if z+v > 0 {
									gain -= 61
								}
								if n == s.total {
									gain += 45
								}
								best = max(best, gain)
							}
						}
					}
					if _, got := s.choose(false); got != best {
						t.Fatal(a, b, c, left, got, best)
					}
				}
			}
		}
	}
}
