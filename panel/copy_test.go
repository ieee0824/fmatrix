package panel

import (
	"slices"
	"testing"
)

func TestCopyPanelBoundaries(t *testing.T) {
	for _, rows := range []int{1, 2, 7, 8, 257} {
		for n := 1; n <= 19; n++ {
			for col := 0; col < n; col += 4 {
				width := min(4, n-col)
				for pad := range 4 {
					src := make([]int8, pad+n*rows)[pad+col:]
					for j := range src {
						src[j] = int8(35*j + 7)
					}
					for lead := range 4 {
						buf := make([]int8, lead+4*rows+2)
						for i := range buf {
							buf[i] = -71
						}
						want := slices.Clone(buf)
						for i := range rows {
							for j := range 4 {
								x := int8(0)
								if j < width {
									x = src[i*n+j]
								}
								want[lead+i*4+j] = x
							}
						}
						gather(buf[lead:lead+4*rows], src, n, width)
						if !slices.Equal(buf, want) {
							t.Fatal("gather", n, col, rows, pad, lead)
						}
					}
				}
				src := make([]int32, 4*rows)
				for i := range src {
					src[i] = int32(i*503 - 291)
				}
				dst := make([]int32, n*rows+1)
				want := slices.Clone(dst)
				for i := range rows {
					for j := range width {
						want[i*n+col+j] = src[4*i+j]
					}
				}
				scatter(dst[col:rows*n], src, n, width)
				if !slices.Equal(want, dst) {
					t.Fatal("scatter", n, col, rows)
				}
			}
		}
	}
}
