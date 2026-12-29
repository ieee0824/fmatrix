//go:build !armprobe

package indexpanel

import "testing"

// Counterexample to any positive guarantee when repeat bundles themselves
// may change. With both hosts at 255 entries, reversing the tie opens up
// two disjoint repeats covering nine rows and closes the entire stream.
func TestBundleHostOrder(t *testing.T) {
	const m = 264
	a := make([]int8, 128*m)
	i := 0
	add := func(x, y, z int) {
		for col, v := range [...]int{x, y, z} {
			for bit := range 8 {
				a[128*i+16+8*col+bit] = int8(v >> bit & 1)
			}
		}
		i++
	}
	for range 5 {
		add(1, 1, 1)
	}
	for j := 1; j <= 4; j++ {
		add(2, j, 1)
	}
	for j := 3; j <= 255; j++ {
		add(j, j, 0)
	}
	add(1, 2, 0)
	add(2, 1, 0)
	for _, backward := range []bool{false, true} {
		data, active, err := panelRows(a, m, 128)
		if err != nil || i != m {
			t.Fatal(i, err)
		}
		var s relayBuild
		var p shortBuilder
		for h, size := range []int{255, 255, 2} {
			s.groups[h], active = p.take(data, active, 128, 16, ShortTrack)
			if len(s.groups[h].terms) != size {
				t.Fatal("prefix split", h)
			}
		}
		if backward {
			s.groups[0], s.groups[1] = s.groups[1], s.groups[0]
		}
		s.drop = -1
		s.selectDrop(3)
		if active != (peelMask{}) || s.drop != 2 || s.events != 9 {
			t.Fatal("missing donor")
		}
		stats := bundleStats{m: m, total: s.events}
		s.repeatPass(3, data, &stats)
		mask, gain := stats.choose(false)
		if backward {
			if mask != 3 || gain != 20 || stats.rows[0] != 6 || stats.rows[1] != 3 {
				t.Fatal("B,A", mask, gain)
			}
		} else if mask != 0 || gain != 0 || stats.rows[0] != 5 || stats.rows[1] != 0 {
			t.Fatal("A,B", mask, gain)
		}
	}
}
