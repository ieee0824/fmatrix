package tritcarry

import (
	"slices"
	"testing"
)

func checkShortMM(t *testing.T, dst []int32, z, w []int8, m, k, n int) {
	t.Helper()
	want := make([]int32, len(dst))
	for j := range k {
		for c := range n {
			b := int8(91*j + 17*c + j*c - 128)
			if k == MaxInner {
				b = [2]int8{-128, 127}[c%2]
			}
			w[(j/8)*8*n+c*8+j%8] = b
		}
		for i := 0; i < m; i += 10 {
			for r := range 2 {
				idx := (137*j + 41*r + 19*i) % 243
				if k == MaxInner {
					idx = 242 * r
				}
				p := 0
				for d, weight := range [5]int{1, 3, 9, 27, 84} {
					a := int32(idx%3 - 1)
					idx /= 3
					p += int(a) * weight
					for c := range n {
						want[(i+2*d+r)*n+c] += a * int32(w[(j/8)*8*n+c*8+j%8])
					}
				}
				z[(i/10)*2*k+(j/8)*16+8*r+j%8] = int8(p)
			}
		}
	}
	wideShortGo(dst, z, w, m, k, n)
	if !slices.Equal(dst, want) {
		t.Fatalf("portable mismatch m=%d k=%d n=%d", m, k, n)
	}
	for j := range dst {
		dst[j] = 10101010
	}
	if !wideShort(dst, z, w, m, k, n) {
		return // The portable path was checked for all shapes.
	}
	for i, x := range dst {
		if x != want[i] {
			t.Fatalf("m=%d k=%d n=%d dst[%d]=%d, want %d", m, k, n, i, x, want[i])
		}
	}
}

func TestShortMM(t *testing.T) {
	for _, n := range []int{4, 6, 8} {
		for _, mk := range [][2]int{{10, 128}, {20, 256}, {30, 384}, {10, 1024}, {10, MaxInner}} {
			m, k := mk[0], mk[1]
			d := make([]int32, m*n+2)
			d[0], d[len(d)-1] = -1717, 91919
			checkShortMM(t, d[1:len(d)-1], make([]int8, m*k/5+3)[3:], make([]int8, k*n+1)[1:], m, k, n)
			if d[0] != -1717 || d[len(d)-1] != 91919 {
				t.Fatal("sentinel")
			}
		}
	}
}
