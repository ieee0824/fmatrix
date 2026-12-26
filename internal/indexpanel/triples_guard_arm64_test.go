//go:build !purego && (darwin || linux) && !armprobe

package indexpanel

import "testing"

func TestTripleProtected(t *testing.T) {
	for _, m := range []int{1, 2, 3, 8, 15, 16, 31, 32, 33, 129, 257} {
		cols := bounded(t, quotaColumns(m))
		for _, reads := range []int{7, 8} {
			p, err := PackTriples(cols, m, 128, 16, reads)
			if err != nil {
				t.Fatal(err)
			}
			p.words = bounded(t, p.words)
			out := bounded(t, make([]int32, 4*m))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			b := bounded(t, make([]int8, 512))
			for j := range b {
				b[j] = int8(23*j + j/7)
			}
			if err := p.Mul4(out, b, w); err != nil {
				t.Fatal(err)
			}
			for i, got := range out {
				var sum int32
				for _, x := range cols[16*(i/4) : 16*(i/4+1)] {
					sum += int32(b[4*int(x)+i%4])
				}
				if got != sum {
					t.Fatal(m, reads, i, got, sum)
				}
			}
		}
	}
}
