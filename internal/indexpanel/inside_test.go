//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestInsidePlacement(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 1802))
	n := 0
	var dst, ref []int32
	check := func(m, q int) {
		if len(dst) < 4*m+2 {
			dst = make([]int32, 4*m+2)
			ref = make([]int32, 4*m)
		}
		dst[0], dst[4*m+1] = 37, -201
		out := dst[1 : 4*m+1]
		hi, lo := insideTables(out, q)
		if len(hi) != 2*((m+q-1)/q) || len(lo) != 2*q {
			t.Fatal(m, q, len(hi), len(lo))
		}
		// Nonzero contents, unaligned 8-byte starts and two different
		// orders of stores are intentional.
		full := make([]uint32, len(hi)+len(lo))
		for i := range full {
			low, high := int16(rng.IntN(16384)-8192), int16(rng.IntN(16384)-8192)
			full[i] = uint32(uint16(low)) | uint32(uint16(high))<<16
		}
		h, l := full[:len(hi)], full[len(hi):]
		for i := range m {
			for j := range 4 {
				r := i / q
				a := int16(h[2*r+j/2] >> (16 * (j & 1)))
				b := int16(l[2*(i%q)+j/2] >> (16 * (j & 1)))
				ref[4*i+j] = int32(a) + int32(b)
			}
		}
		for mode := range 3 {
			copy(lo, l)
			copy(hi, h)
			insideCross(out, hi, lo, mode != 0, mode == 2)
			if !slices.Equal(out, ref[:4*m]) || dst[0] != 37 || dst[4*m+1] != -201 {
				t.Fatal("overwritten", m, q, mode)
			}
		}
		n++
	}
	for m := 3; m <= 192; m++ {
		for q := 2; q < m; q++ {
			check(m, q)
		}
	}
	for _, q := range []int{2, 3, 4, 5, 7, 8, 9, 12, 16, 18, 23, 24, 25, 27, 29, 31, 32, 33, 63, 64, 65, 127, 217, 255, 256, 257, 4096, 32767, 32768, 65534} {
		check(65535, q)
	}
	t.Log("placements per backend", n)
}

func TestInsideProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 1803))
	test := func(p *InsidePlan, m, k int, x []int8) {
		if p.Encoded() && p.WorkLen4() != 0 {
			t.Fatal("scratch")
		}
		expectColumnProduct(t, p, m, k, p.p.data, x)
	}
	for _, m := range []int{1, 2, 3, 5, 11, 29, 64, 73, 120, 231, 256, 257, 413, 841} {
		k := min(m+2, 128)
		x := make([]int8, m*k)
		for i := range m {
			for j := range k {
				v := int8((i / (1 + (j%3)*4)) % 2)
				if j%3 == 1 {
					v = 1 - v
				}
				if rng.IntN(57) == 0 {
					v ^= 1
				}
				x[i*k+j] = v
			}
		}
		for _, mode := range []AxisMode{AxisMin, AxisMinGo, AxisWork} {
			a, e := PackRagged(x, m, k, mode)
			if e != nil {
				t.Fatal(e)
			}
			for _, quick := range []bool{false, true} {
				test(a.Inside(quick), m, k, x)
			}
		}
		for _, mode := range []RadixMode{RadixMin, RadixWork, RadixPlain, RadixGo} {
			a, e := PackTail(x, m, k, mode)
			if e != nil {
				t.Fatal(e)
			}
			for _, quick := range []bool{false, true} {
				test(a.Inside(quick), m, k, x)
			}
		}
	}
}
