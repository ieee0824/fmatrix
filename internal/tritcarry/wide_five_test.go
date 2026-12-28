package tritcarry

import (
	"slices"
	"testing"
)

func checkFiveMM(t *testing.T, dst []int32, z, w []int8, m, k, n int) {
	t.Helper()
	// Use all 243 quintets in both lanes and compute an oracle directly
	// from the trits. The SMMLA path receives no original matrix.
	a := make([]int8, m*k)
	for i := 0; i < m; i += 10 {
		for lane := range 2 {
			for depth := range k {
				code := (137*depth + i*5 + 29*lane) % 243
				p := 0
				for j, weight := range [5]int{1, 3, 9, 27, 87} {
					x := code%3 - 1
					code /= 3
					a[(i+2*j+lane)*k+depth] = int8(x)
					p += weight * x
				}
				z[i/10*2*k+16*(depth/8)+8*lane+depth%8] = int8(p)
			}
		}
	}
	b := make([]int8, n*k)
	seed := uint32(m*k*n + 1234)
	for i := range b {
		seed = 1664525*seed + 1013904223
		b[i] = int8(seed >> 24)
	}
	b[0], b[len(b)-1] = -128, 127
	rightGo(w, b, k, n)
	for i := range dst {
		dst[i] = 2121212
	}
	want := make([]int32, m*n)
	wideGo(want, z, w, m, k, n, true)
	for i := range m {
		for j := range n {
			var sum int64
			for h := range k {
				sum += int64(a[i*k+h]) * int64(b[h*n+j])
			}
			if int64(want[i*n+j]) != sum {
				t.Fatalf("Go result m=%d k=%d n=%d C[%d,%d]", m, k, n, i, j)
			}
		}
	}
	if !wideFive(dst, z, w, m, k, n) {
		t.Skip("I8MM unavailable")
	}
	if !slices.Equal(want, dst) {
		for i, v := range dst {
			if v != want[i] {
				t.Fatalf("m=%d k=%d n=%d dst[%d]=%d, want %d", m, k, n, i, v, want[i])
			}
		}
	}
}

func TestFiveMM(t *testing.T) {
	for _, n := range []int{4, 6, 8} {
		for _, m := range []int{10, 20, 30} {
			for _, k := range []int{128, 256, 384, 1024} {
				dst := make([]int32, m*n+2)
				z := make([]int8, m*k/5+1)[1:]
				w := make([]int8, n*k+5)[5:]
				dst[0], dst[len(dst)-1] = -912301, 42202
				checkFiveMM(t, dst[1:len(dst)-1], z, w, m, k, n)
				if dst[0] != -912301 || dst[len(dst)-1] != 42202 {
					t.Fatalf("guard m=%d k=%d n=%d", m, k, n)
				}
			}
		}
	}
}
