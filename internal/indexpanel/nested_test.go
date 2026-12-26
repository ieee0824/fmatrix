//go:build !armprobe || nestedprobe

package indexpanel

import "testing"

// Independent group endpoints. Check both the run order and all pair IDs.
func TestNestedRanks(t *testing.T) {
	var h nestedRanks
	h.init()
	ends := [][]int{{14, 28, 43, 57, 71, 86, 107, 128}, {28, 43, 71, 86, 128}, {43, 86, 128}, {128}}
	counts := [4]int{994, 1827, 2667, 8128}
	for level, end := range ends {
		a := 0
		for _, b := range end {
			for j := a; j < b; j++ {
				if int(h.start[level][j]) != a {
					t.Fatal(level, j)
				}
			}
			a = b
		}
	}
	var seen [128][128]bool
	next := 0
	for j, r := range nestedRuns {
		for i := range r.rows {
			for k := range r.width + i*r.step {
				x, y := r.x+k, r.y+i
				if x >= y || seen[x][y] || h.rank(byte(x), byte(y)) != uint32(next) {
					t.Fatal("wrong ID", j, x, y, next)
				}
				seen[x][y] = true
				for level, n := range counts {
					if (next < n) != (int(h.start[level][y]) <= x) {
						t.Fatal("stage", level, x, y)
					}
				}
				next++
			}
		}
	}
	if next != 8128 {
		t.Fatal(next)
	}
}

func TestNestedOccupancy(t *testing.T) {
	var h nestedRanks
	h.init()
	var edge [8128]uint16
	for y := 0; y < 128; y++ {
		for x := 0; x < y; x++ {
			edge[h.rank(byte(x), byte(y))] = uint16(x) | uint16(y)<<8
		}
	}
	ends := [9]int{0, 14, 28, 43, 57, 71, 86, 107, 128}
	var row [16]byte
	seen := 0
	var visit func(int, int)
	visit = func(g, n int) {
		if n == 16 {
			seen++
			for p := 7; p <= 8; p++ {
				x, y, z := h.encode(row, p)
				if z >= 1<<24 {
					t.Fatal("tail too wide")
				}
				a := [8]uint32{x & 1023, x >> 10 & 1023, y & 1023, z & 1023, y >> 10 & 2047, y >> 21, x >> 20, z >> 10}
				var have, want [2]uint64
				add := func(j byte) { have[j>>6] |= 1 << (j & 63) }
				for _, j := range row {
					want[j>>6] |= 1 << (j & 63)
				}
				for i, id := range a[:p] {
					if id >= [8]uint32{994, 994, 994, 994, 1827, 1827, 2667, 8128}[i] {
						t.Fatal("wrong stage", row, i, id)
					}
					pair := edge[id]
					add(byte(pair))
					add(byte(pair >> 8))
				}
				if p == 7 {
					add(byte(z >> 10 & 127))
					add(byte(z >> 17))
				}
				if have != want {
					t.Fatal("coordinates changed", row, p)
				}
			}
			return
		}
		if g == 8 {
			return
		}
		for w := 0; w <= min(16-n, ends[g+1]-ends[g]); w++ {
			if w > 0 {
				row[n+w-1] = byte(ends[g] + w - 1)
			}
			visit(g+1, n+w)
		}
	}
	visit(0, 0)
	// C(23,7) minus four width-14 and two width-15 violations.
	if seen != 245157-4*8-2 {
		t.Fatal("missing configurations", seen)
	}
}

func TestNestedProduct(t *testing.T) {
	for _, m := range []int{1, 2, 17, 63, 64, 65, 129, 513, 4096} {
		cols := quotaColumns(m)
		for _, pairs := range []int{7, 8} {
			var wide *Nested
			for _, narrow := range []bool{false, true} {
				p, err := PackNested(cols, m, 128, 16, pairs, narrow)
				if err != nil || p.Bytes() != map[bool]int{false: 12, true: 11}[narrow]*m || p.WorkLen4() != map[int]int{7: 5334, 8: 16256}[pairs] {
					t.Fatal(err)
				}
				if !narrow {
					wide = p
				}
				for i := range m {
					x, y, z := p.row(i)
					if x != wide.words[3*i] || y != wide.words[3*i+1] || z != wide.words[3*i+2] {
						t.Fatal("width changed row")
					}
				}
				checkNarrowProduct(t, m, cols, p)
			}
		}
	}
	c := quotaColumns(1)
	if _, err := PackNested(c, 1, 128, 16, 6, true); err != ErrShape {
		t.Fatal("wrong pair count")
	}
	c[1] = c[0]
	if _, err := PackNested(c, 1, 128, 16, 7, false); err != ErrShape {
		t.Fatal("duplicate")
	}
}
