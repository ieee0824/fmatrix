//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestHolesLastByte(t *testing.T) {
	for n := 20; n <= 22; n++ {
		cols := allHoleSupports(n)
		for _, plain := range []bool{true, false} {
			p, err := PackHoles(cols, len(cols)/16, 256, plain)
			if err != nil {
				t.Fatal(err)
			}
			p.active = bounded(t, p.active)
			p.recipes = bounded(t, p.recipes)
			for _, count := range []int{1, 2, 3, 4, 7, 8, 9} {
				for _, six := range []bool{false, true} {
					t.Run("guard", func(t *testing.T) {
						temp := *p
						temp.m = count
						temp.six = six
						temp.data = bounded(t, make([]byte, p.stride*count))
						// Place the lowest/highest valid pair at both ends,
						// independent of whether the original stream uses it.
						last := len(p.recipes) - 1 - p.second
						for i := range count {
							if p.stride == 2 {
								temp.data[i*2+1] = byte(last)
							} else {
								temp.data[i*3+1] = byte(last << 4)
								temp.data[i*3+2] = byte(last >> 4)
							}
						}
						w := bounded(t, make([]uint32, temp.WorkLen4()))
						b := bounded(t, make([]int8, 1024))
						for i := range b {
							b[i] = int8(i*13 + i/8)
						}
						out := bounded(t, make([]int32, 4*count))
						if temp.Mul4(out, b, w) != nil {
							t.Fatal("shape")
						}
						for i := 1; i < count; i++ {
							if !slices.Equal(out[:4], out[4*i:4*i+4]) {
								t.Fatal("boundary", n, plain, six, count)
							}
						}
					})
				}
			}
		}
	}
}
