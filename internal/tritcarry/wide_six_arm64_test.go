//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// An independent negative-code and right-octet fixture. Each vector
// covers a different pair of rows or pair of columns. The large case
// checks both signs across the int32 multiply wrap in the same call.
func sixFixture(m, k, n int) ([]int8, []int8, []int32) {
	z, w := make([]int8, 2*k*(m/10)+2), make([]int8, n*k+4)
	z[0], z[len(z)-1], w[0], w[1], w[2], w[len(w)-1] = 101, 102, 103, 104, 105, 106
	want := make([]int32, m*n)
	for t := range k {
		for h := range n {
			b := int8((31*t+17*h+43*t*h+57*(t/8))%256 - 128)
			if k == MaxInner {
				b = [...]int8{-128, 127, -127, 126, -125, 124, -3, 1}[h]
			}
			w[3+(t/8)*8*n+8*h+t%8] = b
		}
		for i := 0; i < m; i += 10 {
			for r := range 2 {
				x := (i*29+t*2+r)%243 - 121
				if k == MaxInner {
					x = 121 * (2*r - 1)
				}
				// Go integer division truncates towards zero.
				v := 256 * x
				if v < 0 {
					v -= 121
				} else {
					v += 121
				}
				z[1+i/10*2*k+(t/8)*16+8*r+t%8] = -int8(v / 243)
				u := x + 121
				for d := 4; d >= 0; d-- {
					a := int32(u%3 - 1)
					for h := range n {
						want[(i+2*d+r)*n+h] += a * int32(w[3+(t/8)*8*n+8*h+t%8])
					}
					u /= 3
				}
			}
		}
	}
	return z, w, want
}

func TestWideSixNative(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("requires I8MM")
	}
	for _, shape := range [][2]int{{10, 128}, {20, 256}, {30, 384}, {50, 1024}, {10, MaxInner}} {
		m, k := shape[0], shape[1]
		for _, n := range []int{4, 6, 8} {
			z, w, want := sixFixture(m, k, n)
			beforeZ, beforeW := slices.Clone(z), slices.Clone(w)
			out := make([]int32, m*n+2)
			out[0], out[m*n+1] = 1<<30, -1<<30
			if !wideSix(out[1:m*n+1], z[1:len(z)-1], w[3:len(w)-1], m, k, n) {
				t.Fatal("skipped", shape, n)
			}
			for i, v := range want {
				if out[i+1] != v {
					t.Fatal(m, k, n, i, out[i+1], v)
				}
			}
			if out[0] != 1<<30 || out[m*n+1] != -1<<30 || !slices.Equal(z, beforeZ) || !slices.Equal(w, beforeW) {
				t.Fatal("bounds", shape, n)
			}
		}
	}
}

func TestWideSixBasis(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("requires I8MM")
	}
	const m, k = 20, 128
	a, z := make([]int8, m*k), make([]int8, 2*k*(m/10))
	for i := range a {
		a[i] = int8((i*17+i/7+i/k*11)%37%3) - 1
	}
	if !packGo(z, a, m, k) {
		t.Fatal("fixture")
	}
	for _, n := range []int{4, 6, 8} {
		out := make([]int32, m*n)
		w := make([]int8, k*n)
		for j := range k {
			for h := range n {
				at := (j/8)*8*n + 8*h + j%8
				w[at] = int8(-128 + (j+h)%2*255)
				if !wideSix(out, z, w, m, k, n) {
					t.Fatal("skipped native")
				}
				for i := range out {
					want := int32(0)
					if i%n == h {
						want = int32(a[i/n*k+j]) * int32(w[at])
					}
					if out[i] != want {
						t.Fatal(n, j, h, i, out[i], want)
					}
				}
				w[at] = 0
			}
		}
	}
}
