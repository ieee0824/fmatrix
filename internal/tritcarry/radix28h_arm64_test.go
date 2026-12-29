//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func has28H(n int) bool {
	return n == 1 && cpu.ARM64.HasASIMDDP || n == 2 && cpu.ARM64.HasI8MM
}

// Compute the expected inner products from the uncompressed trits.
// The input order exercises every word, including P = -1,-2 (index 64).
func fixture28H(m, k, n int) ([]int8, []int8, []int32) {
	z, b := make([]int8, m/5*k+2), make([]int8, k*n+4)
	z[0], z[len(z)-1], b[2], b[len(b)-1] = -73, 77, -63, 67
	out := make([]int32, m*n)
	for i := range k {
		for j := range n {
			b[3+i*n+j] = int8((111*i+53*i*j+71*j+i/7)%256 - 128)
			if k == MaxInner {
				b[3+i*n+j] = [...]int8{-128, 127}[j]
			}
		}
	}
	for i := 0; i < m; i += 10 {
		for r := range 2 {
			for t := range k {
				q := (19*i + 2*t + r) % 243
				if k == MaxInner {
					// Keep the inner sum unidirectional. Test signs of
					// the extreme digits in the bulk and final group.
					q = [...]int{0, 242, 6, 236, 18, 224, 54, 188}[(i/5+r)%8]
				}
				var p int
				for j, w := range [...]int{1, -3, 9, 28, 84} {
					v := q%3 - 1
					q /= 3
					p += w * v
					for h := range n {
						out[(i+2*j+r)*n+h] += int32(v) * int32(b[3+t*n+h])
					}
				}
				z[1+i/5*k+t/8*16+r*8+t%8] = int8(p)
			}
		}
	}
	return z, b, out
}

func TestRadix28HNative(t *testing.T) {
	for _, n := range []int{1, 2} {
		if !has28H(n) {
			continue
		}
		for _, shape := range [][2]int{
			{10, 128}, {20, 256}, {30, 128}, {40, 128}, {50, 384},
			{60, 128}, {70, 256}, {80, 128}, {90, 512}, {230, 128},
			{240, 1024}, {50, MaxInner},
		} {
			m, k := shape[0], shape[1]
			z, b, want := fixture28H(m, k, n)
			beforeZ, beforeB, beforeTable := slices.Clone(z), slices.Clone(b), table28
			out := make([]int32, len(want)+2)
			out[0], out[len(out)-1] = 1<<30, -1<<30
			for _, table := range []bool{true, false} {
				dst := out[1 : len(out)-1]
				for j := range dst {
					dst[j] = 12345678
				}
				if !stream28H(dst, z[1:len(z)-1], b[3:len(b)-1], m, k, n, table) {
					t.Fatal("skipped", shape, n, table)
				}
				for j, x := range want {
					if dst[j] != x {
						t.Fatalf("m=%d k=%d n=%d table=%t index=%d got=%d want=%d", m, k, n, table, j, dst[j], x)
					}
				}
				if out[0] != 1<<30 || out[len(out)-1] != -1<<30 ||
					!slices.Equal(beforeZ, z) || !slices.Equal(beforeB, b) || beforeTable != table28 {
					t.Fatal("bounds or mutation", shape, n, table)
				}
			}
		}
	}
}

// Isolate each byte of B. Over two passes every encoding is tested
// with -128 and +127 and all four ten-row accumulators are exercised.
func TestRadix28HSinglePosition(t *testing.T) {
	const m, k = 50, 128
	for _, n := range []int{1, 2} {
		if !has28H(n) {
			continue
		}
		z, _, _ := fixture28H(m, k, n)
		b, out := make([]int8, n*k), make([]int32, n*m)
		for j := range b {
			for _, coef := range []int8{-128, 127} {
				b[j] = coef
				for _, table := range []bool{false, true} {
					if !stream28H(out, z[1:len(z)-1], b, m, k, n, table) {
						t.Fatal("skipped native")
					}
					for i, got := range out {
						row := i / n
						pattern := (19*(row/10*10) + 2*(j/n) + row%2) % 243
						var want int32
						if i%n == j%n {
							digit := pattern/[5]int{1, 3, 9, 27, 81}[row%10/2]%3 - 1
							want = int32(digit) * int32(coef)
						}
						if got != want {
							t.Fatal(n, table, i, j, coef, got, want)
						}
					}
				}
			}
			b[j] = 0
		}
	}
}
