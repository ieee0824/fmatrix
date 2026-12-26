//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestHolesControls(t *testing.T) {
	for n := 20; n <= 22; n++ {
		supports := allHoleSupports(n)
		// Twice in a different order, with a partial third repetition.
		distinct := len(supports) / 16
		for _, limit := range []int{min(256, distinct), min(65536, distinct), distinct} {
			span := supports[:16*limit]
			// The first supports may not yet use every column. For small
			// samples, pick a roughly uniform stride across all supports.
			if limit < distinct {
				span = make([]byte, 16*limit)
				for i := range limit {
					j := i * distinct / limit
					copy(span[16*i:], supports[16*j:16*(j+1)])
				}
			}
			cols := slices.Clone(span)
			for i := limit - 1; i >= 0; i-- {
				cols = append(cols, span[16*i:16*(i+1)]...)
			}
			cols = append(cols, span[:16]...)
			m := len(cols) / 16
			u, err := PackUniqueHoles(cols, m, 256)
			width := 2
			if limit > 65536 {
				width = 3
			}
			if err != nil || u.base.m != limit || u.width != width || u.Bytes() != width*m+u.base.Bytes() || u.WorkLen4() != u.base.WorkLen4()+2*limit {
				t.Fatal(n, m, err)
			}
			s, err := PackSkips(cols, m, 256)
			if err != nil || s.Bytes() != n+(n-16)*m || s.WorkLen4() != 2*n {
				t.Fatal(n, m, err)
			}
			b := make([]int8, 1025)[1:]
			for i := range b {
				b[i] = int8(i*57 + i/7)
			}
			want := make([]int32, 4*m)
			for i, x := range cols {
				for j := range 4 {
					want[4*(i/16)+j] += int32(b[4*int(x)+j])
				}
			}
			clear(cols)
			for _, p := range []Product{u, s} {
				out := make([]int32, 4*m)
				w := make([]uint32, p.WorkLen4()+1)[1:]
				if p.Mul4(out, b, w[1:]) != ErrShape || p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape {
					t.Fatal("shape")
				}
				if p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
					t.Fatalf("%T n=%d m=%d", p, n, m)
				}
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(out, b, w) != nil {
						t.Fatal("shape")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
	for _, p := range []Product{(*UniqueHoles)(nil), (*Skips)(nil), &Skips{}, &UniqueHoles{}} {
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("empty")
		}
	}
}
