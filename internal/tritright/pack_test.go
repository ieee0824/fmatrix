package tritright

import (
	"math"
	"slices"
	"testing"
)

func verifyRight(t *testing.T, dst, b []int8, k, n int) {
	t.Helper()
	for r := range k {
		for c := range n {
			b[r*n+c] = int8(149*r + 43*c + 19*(r>>3) - 128)
		}
	}
	b[0], b[len(b)-1] = -128, 127
	saved := slices.Clone(b)
	if !Pack(dst, b, k, n) || !slices.Equal(saved, b) {
		t.Fatal("invalid return or source mutation", k, n)
	}
	for i, x := range dst {
		r := (i/(8*n))*8 + i%8
		c := (i / 8) % n
		if x != b[r*n+c] {
			t.Fatalf("k=%d n=%d i=%d got=%d want=%d", k, n, i, x, b[r*n+c])
		}
	}
}

func TestRightPacking(t *testing.T) {
	for _, n := range []int{4, 6, 8} {
		for _, k := range []int{128, 256, 384, 1024, 65408} {
			limit := 1
			if k == 128 {
				limit = 16
			}
			for srcOff := 1; srcOff <= limit; srcOff++ {
				for dstOff := 1; dstOff <= limit; dstOff++ {
					input := make([]int8, srcOff+k*n+1)
					output := make([]int8, dstOff+k*n+1)
					input[srcOff-1], input[len(input)-1] = 45, -89
					output[dstOff-1], output[len(output)-1] = 74, -114
					b, dst := input[srcOff:srcOff+k*n], output[dstOff:dstOff+k*n]
					verifyRight(t, dst, b, k, n)
					if input[srcOff-1] != 45 || input[len(input)-1] != -89 || output[dstOff-1] != 74 || output[len(output)-1] != -114 {
						t.Fatal("boundary", k, n, srcOff, dstOff)
					}
					if srcOff == 1 && dstOff == 1 && testing.AllocsPerRun(3, func() {
						if !Pack(dst, b, k, n) {
							panic("shape")
						}
					}) != 0 {
						t.Fatal("heap allocation", k, n)
					}
				}
			}
		}
	}
}

func TestRightShape(t *testing.T) {
	b := make([]int8, 8*128+1)
	d := make([]int8, len(b))
	for i := range d {
		d[i] = -99
	}
	for _, n := range []int{4, 6, 8} {
		l := n * 128
		for _, k := range []int{-128, 0, 1, 127, 129, 256, math.MaxInt &^ 127} {
			if Pack(d[:l], b[:l], k, n) {
				t.Fatal("accepted k", k)
			}
		}
		for _, s := range []int{0, l - 1, l + 1} {
			if Pack(d[:s], b[:l], 128, n) || Pack(d[:l], b[:s], 128, n) ||
				Pack(d[:s], b[:s], 128, n) {
				t.Fatal("accepted count", s, n)
			}
		}
	}
	for _, n := range []int{-1, 0, 1, 2, 3, 5, 7, 9, math.MaxInt} {
		if Pack(d, b, 128, n) {
			t.Fatal("accepted n", n)
		}
	}
	for _, v := range d {
		if v != -99 {
			t.Fatal("wrote on failure")
		}
	}
}
