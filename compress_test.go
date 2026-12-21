package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func verifyEncoding(t *testing.T, d *Dictionary, a []float32) {
	t.Helper()
	if len(d.groups) == 0 {
		if !slices.EqualFunc(a, d.raw, func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }) {
			t.Fatal("dense fallback")
		}
		return
	}
	off, start := 0, 0
	for j, g := range d.groups {
		for i := 0; i < d.m; i++ {
			v := d.codes[i*len(d.groups)+j]
			for l := 0; l < g.width; l++ {
				got := g.rows[(int(v.index)-off)*g.width+l] * v.factor
				want := a[i*d.k+start+l]
				if math.Float32bits(got) != math.Float32bits(want) {
					t.Fatalf("round trip row %d col %d: %g != %g", i, start+l, got, want)
				}
			}
		}
		off += len(g.rows) / g.width
		start += g.width
	}
	if start != d.k || off != d.count {
		t.Fatal("incomplete encoding")
	}
}
func TestCompressed(t *testing.T) {
	rng := rand.New(rand.NewPCG(37, 11))
	for _, k := range []int{0, 1, 16, 32, 47, 64, 128, 259} {
		for _, m := range []int{0, 1, 67, 145} {
			a := make([]float32, m*k)
			for i := range m {
				for l := range k {
					s := []float32{-2, 1, 2, 4}[i%4]
					a[i*k+l] = s * float32((l+(i%7)*(l/32+1))%17-8)
				}
			}
			for _, fn := range []func([]float32, int, int, int) *Dictionary{Compress, Literal, Scaled} {
				d := fn(a, m, k, 16)
				verifyEncoding(t, d, a)
				for _, n := range []int{0, 1, 15, 31, 32, 33, 64, 99} {
					b, c := make([]float32, k*n), make([]float32, m*n)
					for i := range b {
						b[i] = float32(rng.IntN(7) - 3)
					}
					want := make([]float32, len(c))
					Mul(want, a, b, m, k, n)
					d.Mul(c, b, n)
					if !slices.Equal(c, want) {
						t.Fatalf("product mismatch %dx%dx%d groups %d", m, k, n, d.Groups())
					}
				}
			}
		}
	}
}
func TestPatch(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 34))
	for _, width := range []int{1, 11, 16, 32, 64, 128, 259} {
		m, k := 129, 259
		a := make([]float32, m*k)
		for i := range m {
			for j := range k {
				s := []float32{-4, 1, 2, .5}[i%4]
				a[i*k+j] = float32(40+(i%3+j)%15) * s
				if rng.IntN(49) == 0 {
					a[i*k+j] += 0.125
				}
			}
		}
		d := Patch(a, m, k, width)
		if width == 128 && (len(d.offsets) == 0 || len(d.codes) <= m*d.Groups()) {
			t.Fatal("missing residuals")
		}
		for _, n := range []int{0, 1, 31, 32, 33, 65, 128} {
			b, c := make([]float32, k*n), make([]float32, m*n)
			for i := range b {
				b[i] = float32(rng.IntN(7) - 3)
			}
			want := make([]float32, len(c))
			Blocked(want, a, b, m, k, n)
			d.Mul(c, b, n)
			if !slices.Equal(c, want) {
				t.Fatalf("patch width %d n %d", width, n)
			}
		}
	}
}
