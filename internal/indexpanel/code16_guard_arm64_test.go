//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestCode16PageEnd(t *testing.T) {
	all, _ := codeRows(t)
	b := bounded(t, make([]int8, 512))
	for j := range b {
		b[j] = int8(j*137 - 109)
	}
	for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 16, 31, 64, 125, 127, 128, 129, 255} {
		a := make([]int8, 128*m)
		want := make([]int32, 4*m)
		for i := range m {
			v := 65535 - i*239
			row := a[128*i : 128*i+128]
			copy(row, all[128*v:128*v+128])
			if i%17 == 5 {
				clear(row)
				row[6], row[9], row[12] = 1, 1, 1
			}
			for j, x := range row {
				if x != 0 {
					for c := range 4 {
						want[4*i+c] += int32(b[4*j+c])
					}
				}
			}
		}
		for mode := CodeFlat; mode <= Code24; mode++ {
			p, err := PackCode16(a, m, 128, mode, m)
			if err != nil {
				t.Fatal(err)
			}
			out := bounded(t, make([]int32, 4*m))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			p.data = bounded(t, p.data)
			if p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
				t.Fatal(m, mode)
			}
		}
	}
}
