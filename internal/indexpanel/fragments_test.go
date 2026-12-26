//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestFragments(t *testing.T) {
	full := circleBoundary()
	cases := [][]byte{full, full[56*16 : 64*16], quotaColumns(1), quotaColumns(129), quotaColumns(4096), allQuartetColumns(t)}
	for j := 0; j < 16; j++ {
		cases = append(cases, full[(64*j+56)*16:(64*j+57)*16])
	}
	for _, cols := range cases {
		m := len(cols) / 16
		base, err := PackBands(cols, m, 128, 16, BandRadius)
		if err != nil {
			t.Fatal(err)
		}
		for _, width := range []int{4, 8, 16} {
			f, err := PackFragments(cols, m, 128, 16, width)
			if err != nil || f.Bytes() != m*12+2*len(f.starts)+1 || f.WorkLen4() > base.WorkLen4() {
				t.Fatal(width, err)
			}
			if m == 8192 && (f.WorkLen4() != 14464 || len(f.starts) != 56*128/width || !f.last) {
				t.Fatal("incomplete full cover")
			}
			var starts []uint16
			var need [56][32]bool
			for j := 0; j < m; j++ {
				for _, id := range adjacentIDs(base.words[j*3:]) {
					d := base.ds[id/128]
					if d < 57 {
						need[d-1][int(id%128)/width] = true
					}
				}
			}
			for d, parts := range need {
				for j, used := range parts {
					if used {
						x := j * width
						starts = append(starts, uint16(x|(x+d+1)<<8))
					}
				}
			}
			if !slices.Equal(f.starts, starts) {
				t.Fatal("wrong selection", m, width)
			}
			w, ref := make([]uint32, f.WorkLen4()), make([]uint32, f.WorkLen4())
			b := make([]int8, 512)
			for i := range b {
				b[i] = int8(i + i/17)
			}
			f.fill(w, b, quotaNative(b, w))
			f.fill(ref, b, false)
			if !slices.Equal(w, ref) {
				t.Fatal("wrong interval", m, width)
			}
			checkNarrowProduct(t, m, cols, f)
		}
	}
	for _, width := range []int{-1, 0, 1, 3, 5, 32, 64} {
		if _, err := PackFragments(quotaColumns(1), 1, 128, 16, width); err != ErrShape {
			t.Fatal(width)
		}
	}
	x := quotaColumns(1)
	x[15] = 128
	if _, err := PackFragments(x, 1, 128, 16, 8); err != ErrShape {
		t.Fatal("invalid column")
	}
}
