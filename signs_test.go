package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSigns(t *testing.T) {
	rng := rand.New(rand.NewPCG(115, 213))
	const m, n = 7, 13
	for _, k := range []int{1, 2, 3, 15, 16, 17, 31, 32, 33, 36, 63, 64, 65, 92, 103, 127, 192, 255, 289, 1024, 8192} {
		columns := rng.Perm(k)
		for _, e := range []int{0, 1, 2, 3, 15, 16, 17, 27, 28, 29, 31, 32, 33, 63, 64, 65, k} {
			if e > k {
				continue
			}
			a, b := make([]float32, m*k), make([]float32, k*n)
			for _, x := range [][]float32{a, b} {
				for i := range x {
					x[i] = float32(2*rng.IntN(2) - 1)
				}
			}
			for j, l := range columns[:e] {
				if j%3 != 1 {
					a[rng.IntN(m)*k+l] = 0
				}
				if j%3 != 0 {
					b[l*n+rng.IntN(n)] = 0
				}
				if j%7 == 3 {
					for i := range m {
						a[i*k+l] = 0
					}
				}
			}
			ref := make([]float32, m*n)
			for i := range m {
				for z := range k {
					for j := range n {
						ref[i*n+j] += a[i*k+z] * b[z*n+j]
					}
				}
			}
			for id, fn := range []func([]float32, []float32, int, int, int) (*Signs, bool){PackTernary, PackSigns} {
				p, ok := fn(a, b, m, k, n)
				if !ok || id == 1 && p.Mixed() != e {
					t.Fatalf("k=%d e=%d variant=%d", k, e, id)
				}
				w := (k + 31) / 32
				want := 8 * w * (m + n)
				if id == 1 {
					zeros := (e + 31) / 32
					if e <= w*32-k {
						zeros = 0
					}
					want = 4 * (w + 1 + (w+zeros)*(m+n))
				}
				if want != p.Bytes() || len(p.AppendTo([]byte{0, 0, 0})) != want+3 {
					t.Fatal(want, p.Bytes())
				}
				aa, bb, c := make([]float32, len(a)), make([]float32, len(b)), make([]float32, len(ref))
				p.Unpack(aa, bb)
				if !slices.Equal(a, aa) || !slices.Equal(b, bb) {
					t.Fatalf("unpack k=%d e=%d variant=%d", k, e, id)
				}
				p.Mul(c)
				if !slices.Equal(c, ref) {
					t.Fatalf("product k=%d e=%d variant=%d got %v want %v", k, e, id, c, ref)
				}
				if k == 36 && e == 1 && testing.AllocsPerRun(20, func() { p.Mul(c) }) != 0 {
					t.Fatal("allocated in Mul")
				}
			}
		}
	}
}
func TestSignsReject(t *testing.T) {
	for _, x := range []float32{math.Float32frombits(0x80000000), .5, 2, float32(math.NaN()), float32(math.Inf(1))} {
		for _, fn := range []func([]float32, []float32, int, int, int) (*Signs, bool){PackTernary, PackSigns} {
			if _, ok := fn([]float32{1, x}, []float32{0, 1}, 1, 2, 1); ok {
				t.Fatal("left", x)
			}
			if _, ok := fn([]float32{1, 0}, []float32{x, 1}, 1, 2, 1); ok {
				t.Fatal("right", x)
			}
		}
	}
	if _, ok := PackSigns(nil, nil, 8193, 8193, 8193); ok {
		t.Fatal("shape")
	}
}
