package fmatrix

import (
	"math"
	"math/rand/v2"
	"testing"
)

func checkAffine(t *testing.T, a, b []float32, m, k, n int) {
	t.Helper()
	p, ok := PackAffineBytes(a, b, m, k, n)
	if !ok {
		t.Fatalf("cannot encode %dx%dx%d", m, k, n)
	}
	if p.Bytes() != len(p.AppendTo(nil)) || p.LeftBytes() != 8*m+((m+1)&^1)*((k+3)&^3) {
		t.Fatal("length")
	}
	x, y := make([]float32, len(a)), make([]float32, len(b))
	p.Unpack(x, y)
	for z, src := range [][]float32{a, b} {
		for i, w := range src {
			if math.Float32bits(w) != math.Float32bits([][]float32{x, y}[z][i]) {
				t.Fatalf("lost value in %d at %d", z, i)
			}
		}
	}
	c := make([]float32, m*n)
	p.Mul(c)
	for i := range m {
		for j := range n {
			var ref float64
			for l := range k {
				ref += float64(a[i*k+l]) * float64(b[l*n+j])
			}
			if c[i*n+j] != float32(ref) {
				t.Fatalf("%dx%dx%d [%d,%d] %g want %g", m, k, n, i, j, c[i*n+j], float32(ref))
			}
		}
	}
	if k < 1000 && testing.AllocsPerRun(5, func() { p.Mul(c) }) != 0 {
		t.Fatal("unexpected heap allocation")
	}
}

func TestAffineBytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(401, 7))
	for _, s := range [][3]int{{1, 1, 1}, {3, 5, 7}, {8, 8, 8}, {17, 11, 19}, {8, 7, 9}, {9, 784, 13}, {9, 8192, 11}} {
		m, k, n := s[0], s[1], s[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, v := range [][]float32{a, b} {
			for j := range v {
				v[j] = float32(rng.IntN(256))
			}
		}
		for i := range m {
			for l := range k {
				a[i*k+l] = float32(math.Ldexp(float64(a[i*k+l])+float64(80*(i%6)-240), i%17-8))
			}
		}
		for j := range n {
			for l := range k {
				b[l*n+j] = float32(math.Ldexp(float64(b[l*n+j]), 4-j%9))
			}
		}
		checkAffine(t, a, b, m, k, n)
	}
	checkAffine(t, []float32{0, 255, 1, 3}, []float32{-.5, -2, 99, 0}, 2, 2, 2)
	checkAffine(t, []float32{0, 0, 0, 0}, []float32{0, 0, 0, 0}, 2, 2, 2)
}

func TestAffineExtreme(t *testing.T) {
	const k = 8192
	a, b := make([]float32, 8*k), make([]float32, k*8)
	for i := range 8 {
		for l := range k {
			a[i*k+l] = -511
			b[l*8+i] = 509
			if i%2 == 1 {
				b[l*8+i] = -511
			}
		}
	}
	// Beyond 2^24: converting the dot before the corrections can lose bits.
	for i := range 8 {
		a[i*k+3] += float32(i)
		b[3*8+i] -= float32(i%2 - 1)
	}
	checkAffine(t, a, b, 8, k, 8)
	for _, v := range [][]float32{
		{0, 1, 256}, {-512, -511, 0}, {1, 511, 510}, {1, -511, 255},
		{math.Float32frombits(1 << 31), 0, 1}, {math.SmallestNonzeroFloat32, 0, 1},
		{float32(math.Inf(1)), 0, 0}, {float32(math.NaN()), 0, 0},
		{0, float32(math.Ldexp(1, 97)), 0}} {
		if _, ok := PackAffineBytes(v, []float32{1, 1, 1}, 1, 3, 1); ok {
			t.Fatalf("accepted %v", v)
		}
	}
}
