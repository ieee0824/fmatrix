//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Independent of packNineGo. Consecutive groups of 2*k codes cover
// all 3^9 patterns once m*k/9 reaches 19683.
func nineStreamData(z []int8, m, k int) []int8 {
	a := make([]int8, m*k)
	for start := 0; start < m; start += 18 {
		for lane := range 2 {
			for j := range k {
				id := (start/9+lane)*k + j
				if k == MaxInner {
					// Equal signs, W=±124 and H=±125. Products with 3W
					// and 5H test the signed high half and modular MLA.
					id = [...]int{0, 19682, 26, 19656, 14768, 4914}[(start/9+lane)%6]
				}
				var x [9]int
				for h := range x {
					x[h] = id%3 - 1
					id /= 3
					a[(start+2*h+lane)*k+j] = int8(x[h])
				}
				at := (start/18)*4*k + (j/8)*32 + lane*8 + j%8
				z[at] = int8(x[0] - 3*x[1] - 9*x[2] - 64*x[3] + 18*x[8])
				z[at+16] = int8(2*x[4] - 10*x[5] - 28*x[6] - 86*x[7] + x[8])
			}
		}
	}
	return a
}

func checkNineStream(t *testing.T, dst []int32, z, b []int8, m, k, n int) {
	t.Helper()
	if n == 1 && !cpu.ARM64.HasASIMDDP || n == 2 && !cpu.ARM64.HasI8MM {
		t.Skip("required SIMD unavailable")
	}
	a := nineStreamData(z, m, k)
	for i := range b {
		b[i] = int8(97*i + 33*(i/n) + i*i + i/7 - 128)
		if k == MaxInner {
			b[i] = [2]int8{-128, 127}[i%n]
		}
	}
	if k != MaxInner {
		b[len(b)-1] = 127
	}
	savedZ, savedB := slices.Clone(z), slices.Clone(b)
	want := streamReference(a, b, m, k, n)
	for _, rows := range []int{18, 36} {
		for i := range dst {
			dst[i] = 123456789
		}
		if !streamNine(dst, z, b, m, k, n, rows) {
			t.Fatal("skipped supported reader")
		}
		for i, got := range dst {
			if want[i] != got {
				t.Fatalf("m=%d k=%d n=%d rows=%d index=%d got=%d want=%d",
					m, k, n, rows, i, got, want[i])
			}
		}
		if !slices.Equal(savedZ, z) || !slices.Equal(savedB, b) {
			t.Fatal("changed an input")
		}
	}
}

func TestNineStreamNative(t *testing.T) {
	for _, mk := range [][2]int{{18, 128}, {36, 128}, {54, 128}, {72, 256}, {90, 384},
		{108, 128}, {144, 1024}, {54, 3328}, {54, MaxInner}} {
		m, k := mk[0], mk[1]
		for _, n := range []int{1, 2} {
			z, b := make([]int8, m/9*2*k+3)[3:], make([]int8, k*n+1)[1:]
			dst := make([]int32, m*n+2)
			dst[0], dst[len(dst)-1] = -12345, 98767
			checkNineStream(t, dst[1:len(dst)-1], z, b, m, k, n)
			if dst[0] != -12345 || dst[len(dst)-1] != 98767 {
				t.Fatal("output guard")
			}
		}
	}
}

func TestNineStreamBasis(t *testing.T) {
	const m, k = 90, 128
	z := make([]int8, m/9*2*k)
	a := nineStreamData(z, m, k)
	for _, n := range []int{1, 2} {
		b, dst := make([]int8, k*n), make([]int32, m*n)
		for p := range b {
			b[p] = int8(41*p - 128)
			if b[p] == 0 {
				b[p] = 127
			}
			if !streamNine(dst, z, b, m, k, n, 36) {
				t.Skip("required SIMD unavailable")
			}
			for i, v := range dst {
				var want int32
				if i%n == p%n {
					want = int32(a[i/n*k+p/n]) * int32(b[p])
				}
				if v != want {
					t.Fatalf("n=%d b=%d dst=%d got=%d want=%d", n, p, i, v, want)
				}
			}
			b[p] = 0
		}
	}
}

func TestNineStreamReject(t *testing.T) {
	if streamNine(nil, nil, nil, 18, 128, 4, 36) || streamNine(nil, nil, nil, 18, 128, 1, 30) {
		t.Fatal("unsupported dimensions accepted")
	}
}
