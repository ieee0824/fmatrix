//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestCircleFourProfiles(t *testing.T) {
	var e quartetEncoder
	e.init()
	var all [][8]uint32
	var a [8]uint32
	var visit func(int, int)
	visit = func(i, budget int) {
		if i < 8 {
			start := 0
			if i > 0 {
				start = int(a[i-1] >> 8)
			}
			for h := start; h <= budget; h++ {
				a[i] = uint32(h<<8 | (i*29+budget*3)&255)
				visit(i+1, budget-h)
			}
			return
		}
		all = append(all, a)
	}
	visit(0, 28)
	if len(all) != 10660 {
		t.Fatal(len(all))
	}
	table := make([]uint32, 8192*2)
	for j := range table {
		table[j] = uint32(j) * 0x9e3779b9 & 0x0fff0fff
	}
	for _, overlap := range []bool{false, true} {
		for _, expanded := range []bool{false, true} {
			p := &CircleFour{overlap: overlap}
			p.dictionary(expanded)
			seen := map[uint16]bool{}
			for i, want := range all {
				low, tag := e.encode(want, overlap)
				if seen[tag] {
					t.Fatal("tag reused for distinct profiles", i, tag)
				}
				seen[tag] = true
				p.low = append(p.low, low)
				p.tag = append(p.tag, tag)
				got := p.ids(i)
				slices.Sort(got[:])
				slices.Sort(want[:])
				if got != want {
					t.Fatal("profile", i, got, want)
				}
			}
			if !quartetVariants {
				continue
			}
			var small *uint32
			var wide *uint64
			if expanded {
				wide = &p.wide[0]
			} else {
				small = &p.high[0]
			}
			dst := make([]int32, 4*len(all))
			layout := 0
			if overlap {
				layout = 1
			}
			circleFourRows(&dst[0], &p.low[0], &p.tag[0], small, wide, &table[0], len(all), layout)
			for i, row := range all {
				for lane := range 4 {
					want := int32(0)
					for _, id := range row {
						want += int32(int16(table[int(id)*2+lane/2] >> (16 * (lane % 2))))
					}
					if dst[4*i+lane] != want {
						t.Fatal("native", i, overlap, expanded, lane, dst[4*i+lane], want)
					}
				}
			}
		}
	}
}

func TestCircleFourProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 7, 129, 513, 8192} {
		cols := quotaColumns(m)
		if m == 8192 {
			cols = circleBoundary()
		}
		old, err := PackCircle(cols, m, 128, 16, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, overlap := range []bool{false, true} {
			n := 336
			if overlap {
				n = 464
			}
			for _, expanded := range []bool{false, true} {
				width := 4
				if expanded {
					width = 8
				}
				raw := slices.Clone(cols)
				p, err := PackCircleFour(raw, m, 128, 16, overlap, expanded)
				if err != nil || p.Bytes() != m*10+n*width || p.WorkLen4() != 14464 {
					t.Fatal(err)
				}
				clear(raw)
				for i := range m {
					a, b := p.ids(i), adjacentIDs(old.words[3*i:])
					slices.Sort(a[:])
					slices.Sort(b[:])
					if a != b {
						t.Fatal(i, a, b)
					}
				}
				checkNarrowProduct(t, m, cols, p)
			}
		}
	}
	x := quotaColumns(3)
	x[15] = x[14]
	if _, err := PackCircleFour(x, 3, 128, 16, false, false); err != ErrShape {
		t.Fatal(err)
	}
}
