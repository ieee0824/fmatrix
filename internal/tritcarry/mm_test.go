package tritcarry

import (
	"slices"
	"testing"
)

// Exercise every possible stored quintet in both lanes. Avoid Pack and
// mulGo: the expected result comes directly from the original digits.
func checkMM(t *testing.T, dst []int32, z, b, w []int8, m, k, n int) {
	t.Helper()
	a := make([]int8, m*k)
	for row := 0; row < m; row += 10 {
		for j := range k {
			for lane := range 2 {
				index := (j*103 + lane*113 + row*7) % 243
				q := int8(-((256*(index-121)+121+243*128)/243 - 128))
				z[row/10*2*k+(j/8)*16+lane*8+j%8] = q
				for d := 4; d >= 0; d-- {
					a[(row+d*2+lane)*k+j] = int8(index%3) - 1
					index /= 3
				}
			}
		}
	}
	seed := uint32(2745007 + m*n*k)
	for i := range b {
		seed = seed*1664525 + 1013904223
		b[i] = int8(seed >> 24)
	}
	b[0], b[len(b)-1] = -128, 127
	for i := range dst {
		dst[i] = -111111111
	}
	if !mmBlocks(dst, z, b, w, m, k, n) {
		t.Skip("I8MM unavailable")
	}
	for j := range k {
		for c := range n {
			if w[(j/8)*8*n+c*8+j%8] != b[j*n+c] {
				t.Fatalf("wrong right transpose k=%d n=%d row=%d column=%d", k, n, j, c)
			}
		}
	}
	for r := range m {
		for c := range n {
			var want int64
			for j := range k {
				want += int64(a[r*k+j]) * int64(b[j*n+c])
			}
			if int64(dst[r*n+c]) != want {
				t.Fatalf("m=%d k=%d n=%d dst[%d,%d]=%d, want %d", m, k, n, r, c, dst[r*n+c], want)
			}
		}
	}
}

func TestMMCodes(t *testing.T) {
	for _, m := range []int{10, 20, 30, 40, 50} {
		for _, k := range []int{128, 256, 384, 1024} {
			for _, n := range []int{2, 4} {
				dst := make([]int32, m*n+2)
				z := make([]int8, m/5*k+1)[1:]
				b := make([]int8, n*k+3)[3:]
				w := make([]int8, n*k+6)
				dst[0], dst[len(dst)-1] = 123, -999
				w[4], w[len(w)-1] = 113, -127
				checkMM(t, dst[1:len(dst)-1], z, b, w[5:len(w)-1], m, k, n)
				if dst[0] != 123 || dst[len(dst)-1] != -999 || w[4] != 113 || w[len(w)-1] != -127 {
					t.Fatal("output or workspace overrun")
				}
			}
		}
	}
}

// q=127 and B=-128 make 3*U[0] overflow negative int32, but the
// subtraction restores a representable multiple of 256 before shifting.
func TestMMMaxInner(t *testing.T) {
	const m, k = 30, MaxInner
	z := make([]int8, m/5*k)
	for i := range z {
		z[i] = 127
		if (i/8)%2 == 1 {
			z[i] = -127
		}
	}
	for _, n := range []int{2, 4} {
		b := make([]int8, n*k)
		for i := range b {
			b[i] = [4]int8{-128, 127, 1, -1}[i%n]
		}
		dst, w := make([]int32, n*m), make([]int8, n*k)
		if !mmBlocks(dst, z, b, w, m, k, n) {
			t.Skip("I8MM unavailable")
		}
		for r := range m {
			for c := range n {
				want := int32(b[c]) * k
				if r%2 == 0 {
					want = -want
				}
				if dst[r*n+c] != want {
					t.Fatalf("row %d col %d got=%d want=%d", r, c, dst[r*n+c], want)
				}
			}
		}
		before := slices.Clone(dst)
		if alloc := testing.AllocsPerRun(2, func() { mmBlocks(dst, z, b, w, m, k, n) }); alloc != 0 || !slices.Equal(dst, before) {
			t.Fatal("non-repeatable or allocating multiply")
		}
	}
}
