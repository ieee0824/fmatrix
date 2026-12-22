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

// Include the largest removal count, 128, which must be widened as
// unsigned before subtracting it from the length of a 64-term product.
func TestSignTileEdges(t *testing.T) {
	const m = 5
	for _, k := range []int{33, 36, 40, 56, 63, 64} {
		for _, n := range []int{1, 7, 8, 9, 16, 23, 32, 39} {
			a, b := make([]float32, m*k), make([]float32, k*n)
			for i := range m {
				for l := range k {
					a[i*k+l] = 1
					if i != 0 && (l*i+13)%5 < 2 {
						a[i*k+l] = -1
					}
					if i == 4 && l < 64-k {
						a[i*k+l] = 0
					}
				}
			}
			for l := range k {
				for j := range n {
					b[l*n+j] = -1
					if j > 0 && (l+j*3)%7 < 4 {
						b[l*n+j] = 1
					}
				}
			}
			s, ok := PackSigns(a, b, m, k, n)
			if !ok || s.masks != 0 || s.words != 2 {
				t.Fatal(k, n)
			}
			out := make([]float32, m*n+4)
			for i := range out {
				out[i] = 9999
			}
			s.Mul(out[2 : len(out)-2])
			for i := range m {
				for j := range n {
					var want float32
					for l := range k {
						want += a[i*k+l] * b[l*n+j]
					}
					if out[2+i*n+j] != want {
						t.Fatal(k, n, i, j, want, out[2+i*n+j])
					}
				}
			}
			for _, z := range []int{0, 1, m*n + 2, m*n + 3} {
				if out[z] != 9999 {
					t.Fatal("overrun", z)
				}
			}
		}
	}
}

func TestBinaryWordStrips(t *testing.T) {
	const m = 5
	for _, k := range []int{96, 97, 127, 128, 129, 225, 256, 513, 1024, 1899, 1920, 3937, 3968, 3969, 4096} {
		for _, n := range []int{3, 4, 5, 8, 11} {
			a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
			for i := range m {
				for t := range k {
					a[i*k+t] = 1
					if i > 0 && (i*37+t*13)%31 < 9 {
						a[i*k+t] = -1
					}
				}
			}
			for t := range k {
				for j := range n {
					b[t*n+j] = -1
					if j > 0 && (t*3+j*7)%17 < 11 {
						b[t*n+j] = 1
					}
				}
			}
			s, ok := PackSigns(a, b, m, k, n)
			if !ok || s.Mixed() != 0 {
				t.Fatal(k, n)
			}
			s.Mul(c)
			for i, v := range c {
				var want float32
				for l := range k {
					want += a[i/n*k+l] * b[l*n+i%n]
				}
				if v != want {
					t.Fatal(k, n, i, v, want)
				}
			}
		}
	}
}
