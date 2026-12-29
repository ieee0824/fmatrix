//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestFringeGuard(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	left, codes, right, out := mmPage(t), mmPage(t), mmPage(t), mmPage(t)
	const k = 128
	for _, last := range []bool{false, true} {
		for h := 1; h <= 4; h++ {
			a := mmEdge[int8](left, h*k, last)
			z := mmEdge[int8](codes, h*k/4, last)
			for j := range a {
				a[j] = int8((j*7+j/5+j/127)%3) - 1
			}
			ref := make([]int8, len(z))
			if !packFringeBlock(z, a, h, k) || !packFringeGo(ref, a, h, k) || !slices.Equal(ref, z) {
				t.Fatal("guarded pack", h, last)
			}
			for _, n := range []int{1, 2, 4} {
				b := mmEdge[int8](right, k*n, last)
				dst := mmEdge[int32](out, h*n, last)
				clear(b)
				for pos := range b {
					b[pos] = int8(1 + pos*17)
					if b[pos] == 0 {
						b[pos] = -128
					}
					if !nativeFringe(dst, z, b, h, k, n) {
						t.Fatal("native dispatch")
					}
					for i, x := range dst {
						var want int32
						if pos%n == i%n {
							want = int32(a[(i/n)*k+pos/n]) * int32(b[pos])
						}
						if x != want {
							t.Fatal(h, n, pos, i, x, want)
						}
					}
					b[pos] = 0
				}
			}
		}
	}
}

// Exercise every legal dispatch with the first and last accessible
// byte adjacent to a protected page. A single nonzero right entry
// checks both the row and the column of every decoded coefficient.
func TestTogetherGuard(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	left, codes, right, out := mmPage(t), mmPage(t), mmPage(t), mmPage(t)
	const k = 128
	for _, last := range []bool{false, true} {
		for h := 1; h <= 17; h++ {
			a := mmEdge[int8](left, h*k, last)
			for j := range a {
				a[j] = int8((j*7+j/5+j/127)%3) - 1
			}
			plan, err := PackFringe(a, h, k)
			if err != nil {
				t.Fatal(err)
			}
			z := mmEdge[int8](codes, h*k/4, last)
			copy(z, plan.data)
			for _, n := range []int{1, 2, 4} {
				if h <= 4 && n != 4 || fringeRun(h, n, readAll) != h {
					continue
				}
				b := mmEdge[int8](right, k*n, last)
				dst := mmEdge[int32](out, h*n, last)
				clear(b)
				for pos := range b {
					b[pos] = int8(1 + pos*17)
					if b[pos] == 0 {
						b[pos] = -128
					}
					if !nativeTogether(dst, z, b, h, k, n) {
						t.Fatal("native dispatch")
					}
					for i, x := range dst {
						var want int32
						if pos%n == i%n {
							want = int32(a[(i/n)*k+pos/n]) * int32(b[pos])
						}
						if x != want {
							t.Fatal(h, n, pos, i, x, want)
						}
					}
					b[pos] = 0
				}
				if !slices.Equal(z, plan.data) {
					t.Fatal("changed packed data")
				}
			}
		}
	}
}
