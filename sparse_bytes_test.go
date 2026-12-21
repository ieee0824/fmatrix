package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

type sparseByteProduct interface {
	Mul([]float32)
	Bytes() int
	LeftBytes() int
	AppendTo([]byte) []byte
	Unpack([]float32, []float32)
}

func TestSparseBytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(619, 5))
	for _, shape := range [][3]int{{1, 1, 1}, {9, 11, 13}, {17, 1, 33}, {33, 4, 33}, {128, 41, 71}, {75, 67, 129}, {159, 5, 159}, {3, 8192, 4}, {2, 7, 8192}} {
		m, k, n := shape[0], shape[1], shape[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, v := range [][]float32{a, b} {
			for i := range v {
				if rng.Uint32()%4 == 0 {
					v[i] = float32(1 + rng.IntN(255))
				}
			}
		}
		for i := range min(m, n) {
			for l := range k {
				b[l*n+i] = a[i*k+l]
			}
		}
		if k == 8192 {
			for i := range k {
				a[i] = 255
				b[i*n] = 255
			}
			a[k-1] = 254
		}
		golden := make([]float32, m*n)
		for i := range m {
			for j := range n {
				var dot int64
				for l := range k {
					dot += int64(a[i*k+l]) * int64(b[l*n+j])
				}
				golden[i*n+j] = float32(dot)
			}
		}
		check := func(pair sparseByteProduct) {
			t.Helper()
			if pair.Bytes()+3 != len(pair.AppendTo([]byte{4, 5, 6})) || pair.LeftBytes() > pair.Bytes() {
				t.Fatal("incorrect encoded length")
			}
			x, y := make([]float32, len(a)), make([]float32, len(b))
			for _, v := range [][]float32{x, y} {
				for i := range v {
					v[i] = -5
				}
			}
			pair.Unpack(x, y)
			if !slices.Equal(a, x) || !slices.Equal(b, y) {
				t.Fatal(shape, "unpack")
			}
			c := make([]float32, m*n)
			for i := range c {
				c[i] = -1
			}
			pair.Mul(c)
			if !slices.Equal(c, golden) {
				t.Fatalf("%T %v wrong product", pair, shape)
			}
			if m*k*n <= 50000 && testing.AllocsPerRun(3, func() { pair.Mul(c) }) != 0 {
				t.Fatalf("%T allocated", pair)
			}
		}
		csr, ok := PackCSRBytes(a, b, m, k, n)
		if !ok {
			t.Fatal(shape)
		}
		check(csr)
		for _, share := range []bool{false, true} {
			p, ok := PackPairedBytes(a, b, m, k, n, share)
			if !ok || !share && p.Shared() != 0 || share && m == n && p.Shared() != (m+31)/32 {
				t.Fatal(shape, share)
			}
			check(p)
			all := make([]float32, m*n)
			p.MulFull(all)
			if !slices.Equal(all, golden) {
				t.Fatal(shape, "paired full product")
			}
		}
		for _, w := range []int{16, 32, 64, 128} {
			for _, share := range []bool{false, true} {
				p, ok := PackTileBytes(a, b, m, k, n, w, share)
				if !ok {
					t.Fatal(shape, w)
				}
				if !share && p.Shared() != 0 || share && m == n && p.Shared() != (m+w-1)/w {
					t.Fatal(shape, w, share, p.Shared())
				}
				check(p)
			}
		}
	}
}

func TestSparseReject(t *testing.T) {
	a := []float32{0, 3, 255, 2}
	for _, v := range []float32{-1, 0.5, 256, math.Float32frombits(1 << 31), float32(math.Inf(1)), float32(math.NaN())} {
		b := []float32{0, 0, v, 0}
		if _, ok := PackCSRBytes(a, b, 2, 2, 2); ok {
			t.Fatal(v)
		}
		if _, ok := PackTileBytes(b, a, 2, 2, 2, 32, true); ok {
			t.Fatal(v)
		}
		if _, ok := PackPairedBytes(a, b, 2, 2, 2, true); ok {
			t.Fatal(v)
		}
	}
	for _, w := range []int{0, 8, 48, 129, 256} {
		if _, ok := PackTileBytes(a, a, 2, 2, 2, w, true); ok {
			t.Fatal(w)
		}
	}
	// A single mismatch after a matching prefix must stop further reuse.
	x, y := make([]float32, 64), make([]float32, 64)
	y[16] = 1
	p, ok := PackTileBytes(x, y, 64, 1, 64, 16, true)
	if !ok || p.Shared() != 1 {
		t.Fatal("did not stop at first mismatch")
	}
}
