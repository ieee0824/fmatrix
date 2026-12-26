//go:build !purego && (darwin || linux) && !armprobe

package indexpanel

import "testing"

func TestIntervalLastStore(t *testing.T) {
	for _, m := range []int{1, 2, 5, 31, 32, 63, 64, 257} {
		c := bounded(t, quotaColumns(m))
		for mode := FreeFour; mode <= FewestSlots; mode++ {
			p, err := PackIntervals(c, m, 128, 16, mode)
			if err != nil {
				t.Fatal(err)
			}
			var f *Fragments
			switch v := p.(type) {
			case *Fragments:
				f = v
			case *overlapPlan:
				f = &v.Fragments
			}
			f.starts = bounded(t, f.starts)
			f.words = bounded(t, f.words)
			w := bounded(t, make([]uint32, p.WorkLen4()))
			b := bounded(t, make([]int8, 512))
			dst := bounded(t, make([]int32, 4*m))
			for j := range b {
				b[j] = int8(j*87 - 79)
			}
			if err := p.Mul4(dst, b, w); err != nil {
				t.Fatal(err)
			}
			for i, v := range dst {
				var want int32
				for _, x := range c[16*(i/4) : 16*(i/4+1)] {
					want += int32(b[int(x)*4+i%4])
				}
				if v != want {
					t.Fatal("last store", i)
				}
			}
		}
	}
}
