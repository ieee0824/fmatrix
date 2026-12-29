//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkShortPayload(t *testing.T, a []int8, k, start int) {
	t.Helper()
	orig := slices.Clone(a)
	m := len(a) / k
	for _, extend := range []bool{false, true} {
		ref, err := PackPeel(a, m, k, start, extend)
		if err != nil {
			t.Fatal(err)
		}
		for mode := ShortFlat; mode <= ShortTrack; mode++ {
			if (mode < ShortPlain) != extend {
				continue
			}
			got, e := PackShorten(a, m, k, start, mode)
			if e != nil || got.Transformed() || !slices.Equal(ref.data, got.ordinary.data) || !slices.Equal(orig, a) {
				t.Fatalf("k=%d start=%d n=%d mode=%d: %v", k, start, m, mode, e)
			}
		}
	}
}

func TestShortPayload(t *testing.T) {
	g := rand.New(rand.NewPCG(69, 3))
	for k := 8; k <= 128; k += 8 {
		for trial, m := range []int{1, 199, 257, 513, 739, 1021, 1087, 1409, 2407} {
			a := make([]int8, k*m)
			for i := range m {
				for j := range k {
					v := g.Uint32() & 1
					switch trial {
					case 0:
						v = 0
					case 1:
						v = 1
					case 2:
						v = uint32(i) >> (j & 7) & 1
					case 3:
						if j%3 != 0 {
							v = 0
						}
					case 4:
						if i >= 217 {
							v = uint32(a[i%217*k+j])
						}
					case 5:
						if j < k/2 {
							v = uint32(i%247) >> (j & 7) & 1
						}
					case 6:
						if g.Uint32()%10 != 0 {
							v = 0
						}
					case 7:
						if j < k*2/3 {
							v = uint32(i%256) >> ((j / 3) & 7) & 1
						}
					}
					a[i*k+j] = int8(v)
				}
			}
			for _, start := range []int{0, k - 1, g.IntN(k)} {
				checkShortPayload(t, a, k, start)
			}
		}
	}
}
func TestShortLastWrap(t *testing.T) {
	// After the first 8 bits saturate 256 IDs, bit 8 is constant.
	// Bit 9 forces the second table, which must not pick up old bits.
	for start := range 16 {
		a := make([]int8, 257*16)
		for i := range 256 {
			for j := range 8 {
				a[16*i+(j+start)%16] = int8(i >> j & 1)
			}
		}
		a[16*256+(9+start)%16] = 1
		checkShortPayload(t, a, 16, start)
	}
}
func TestShortShape(t *testing.T) {
	for _, x := range []struct{ m, k, j int }{{1, 8, 8}, {1, 8, -1}, {1, 7, 0}, {65537, 128, 0}, {0, 8, 0}, {9, 8, 0}} {
		if _, err := PackShorten(make([]int8, 8), x.m, x.k, x.j, ShortTrack); err != ErrShape {
			t.Fatal(x, err)
		}
	}
	if _, err := PackShorten(make([]int8, 8), 1, 8, 0, ShortTrack+1); err != ErrShape {
		t.Fatal(err)
	}
	for _, v := range []int8{-128, -1, 2, 127} {
		a := make([]int8, 128)
		a[127] = v
		if _, err := PackShorten(a, 1, 128, 16, ShortPlain); err != ErrShape {
			t.Fatal(v, err)
		}
	}
}
