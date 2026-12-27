//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func TestRecutListsIntegerLimits(t *testing.T) {
	// At 65535 rows the score of a full pair is exactly 0xffffffff.
	// The following row count takes the general path.
	for _, m := range []int{65534, 65535, 65536} {
		a := make([]int8, m*4)
		for i := range a {
			a[i] = 1
		}
		for _, mode := range []RecutMode{RecutUnitMany, RecutUnitTwo} {
			p, _ := compareCompact(t, a, m, 4, mode)
			if !p.Encoded() || p.Rules() != 3-p.Width()/2 {
				t.Fatal("boundary", m, mode, p.Rules())
			}
		}
	}
	for _, a := range [][]int8{nil, {0}, {0, 2}, {1, -1}} {
		if p, e := PackRecutLists(a, 1, 2, RecutMany); e != ErrShape || p != nil {
			t.Fatal("shape", a, e)
		}
	}
}

// Exercise subsets of eight columns, repetitions and overlapping active/short
// groups. Reconstruct every physical posting and every score at each
// step using the forward lists, including after a slot is reused.
func TestRecutListsScratch(t *testing.T) {
	for _, width := range []int{0, 2, 3} {
		for seed := 1; seed <= 12; seed++ {
			const k = 8
			var a []int8
			for j := 1; j < 1<<k; j++ {
				if bits.OnesCount(uint(j)) > 5 && seed%2 == 0 {
					continue
				}
				for range (seed*j + 3) % 7 {
					for u := range k {
						a = append(a, int8(j>>u&1))
					}
				}
			}
			d := new(recutLists)
			d.width, d.floor = width, 1
			if !d.units(a, len(a)/k, k) {
				t.Fatal("initial encoding")
			}
			excess := d.index()
			for j := range d.best {
				d.refresh(byte(j))
			}
			for step := 0; excess > 0 && step < 512; step++ {
				var want [256][]uint16
				var scores [256][256]uint32
				var x, y byte
				var best uint32
				for row, off := range d.at {
					n := int(d.rows[off] & 127)
					inc := uint32(1)
					if n > width {
						inc += 1 << 16
					}
					line := d.rows[off+1 : off+n+1]
					for j, b := range line {
						want[b] = append(want[b], uint16(row))
						for _, a := range line[:j] {
							if d.gen[a] >= d.gen[b] {
								t.Fatal("bad birth order")
							}
							scores[a][b] += inc
							v := scores[a][b]
							if v > best || v == best && (d.gen[a] < d.gen[x] || d.gen[a] == d.gen[x] && d.gen[b] < d.gen[y]) {
								best, x, y = v, a, b
							}
						}
					}
				}
				for i, p := range d.post {
					if !slices.Equal(p, want[i]) || d.use[i] != len(p) || cap(p) != len(p) {
						t.Fatal("postings", width, seed, step, i)
					}
				}
				i, j, v := d.nextList()
				if v != best || v != 0 && (x != i || y != j) {
					t.Fatalf("choice %d/%d/%d got %d,%d,%x want %d,%d,%x", width, seed, step, i, j, v, x, y, best)
				}
				if best>>16 == 0 {
					break
				}
				dst, ok := d.place(i, j, int(v&65535))
				if !ok {
					break
				}
				d.replaceLists(i, j, dst, step)
				excess -= int(v >> 16)
			}
		}
	}
}
