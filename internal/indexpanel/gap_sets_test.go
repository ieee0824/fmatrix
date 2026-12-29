//go:build !armprobe

package indexpanel

import "testing"

// A cold cache, 128 sets, 4-way LRU. One distinct line per table
// repeats every row. Excludes all non-table traffic and table setup.
func gapRepeatMisses(keys [9]int, rows int) int {
	var tags [128][4]int
	misses := 0
	for range rows {
		for _, line := range keys {
			ways := &tags[line%128]
			tag := line + 1
			i := 0
			for i < 4 && ways[i] != tag {
				i++
			}
			if i == 4 {
				misses++
				i--
			}
			copy(ways[1:], ways[:i])
			ways[0] = tag
		}
	}
	return misses
}

func TestGapSetConflict(t *testing.T) {
	const rows = 11
	for shift := range 129 {
		for a := range 64 {
			for b := range 64 {
				var keys [9]int
				for j := range keys {
					keys[j] = j*64 + a
					if j >= 5 {
						keys[j] = j*64 + shift + b
					}
				}
				// 3 and 2 lines in the first two sets. The last
				// four add either 0 or 2 lines to each of them.
				want := 9
				if (shift+b-a)%64 == 0 {
					want += 5 * (rows - 1)
				}
				if got := gapRepeatMisses(keys, rows); got != want {
					t.Fatal(a, b, shift, got, want)
				}
			}
		}
	}
}

func TestGapWindowBound(t *testing.T) {
	for shift := range 129 {
		for start := range 64 {
			var occupancy [128]int
			for width := 1; width <= 64; width++ {
				for j := range 9 {
					line := 64*j + (start+width-1)%64
					if j >= 5 {
						line += shift
					}
					occupancy[line%128]++
				}
				peak := 0
				for _, count := range occupancy {
					peak = max(peak, count)
				}
				d := shift % 64
				want := 3
				if width > min(d, 64-d) {
					want = 5
				}
				if peak != want {
					t.Fatal(shift, start, width, peak, want)
				}
			}
		}
	}
}
