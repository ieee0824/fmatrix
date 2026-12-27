//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestShortMaskAll(t *testing.T) {
	for n := 20; n <= 22; n++ {
		cols := allHoleSupports(n)
		m := len(cols) / 16
		b := make([]int8, 4*256)
		for j := range b {
			b[j] = int8(49*j + j/29)
		}
		want := make([]int32, 4*m)
		for i, x := range cols {
			for j := range 4 {
				want[4*(i/16)+j] += int32(b[4*int(x)+j])
			}
		}
		out := make([]int32, 4*m)
		for g := 2; g <= 4; g++ {
			p, err := PackShortMask(cols, m, 256, g)
			if err != nil || p.Bytes() != n+3*m {
				t.Fatal(n, g, err)
			}
			w := make([]uint32, p.WorkLen4()+1)[1:]
			if p.Mul4(out, b, w[1:]) != ErrShape || p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape {
				t.Fatal("shape")
			}
			clear(out)
			if p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
				t.Fatal(n, g)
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
	if (*ShortMask)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	for _, g := range []int{1, 5} {
		if _, err := PackShortMask(nil, 12, 20, g); err != ErrShape {
			t.Fatal(g)
		}
	}
	if _, err := PackShortMask(make([]byte, 16), 1, 20, 3); err != ErrShape {
		t.Fatal("invalid")
	}
}
