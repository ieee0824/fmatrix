package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMatchingReducesWork(t *testing.T) {
	const m, k, n = 64, 7, 64
	// A and B^T have coordinates of alternating support. The correct pairs
	// are (0,2) and (1,3). The last three coordinates are identically zero.
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for l := range 4 {
			if l%2 == i/32 {
				a[i*k+l] = float32(l + 1)
				b[l*n+i] = float32(l + 1)
			}
		}
	}
	p, _ := PackPairedBytes(a, b, m, k, n, true)
	q, ok := PackMatchedBytes(a, b, m, k, n, true)
	if !ok || q.WireDepth() != 4 || q.OrderBytes() != 8 || q.Shared() != 2 || q.Bytes() >= p.Bytes() {
		t.Fatal(q)
	}
	a0, b0 := p.Updates()
	a1, b1 := q.Updates()
	if a0 != 6144 || b0 != 8192 || a1 != 2048 || b1 != 2048 {
		t.Fatal(a0, b0, a1, b1)
	}
	x, y := make([]float32, len(a)), make([]float32, len(b))
	q.Unpack(x, y)
	if !slices.Equal(x, a) || !slices.Equal(y, b) {
		t.Fatal("round trip")
	}
}

func TestMatchingProperties(t *testing.T) {
	rng := rand.New(rand.NewPCG(4921, 13))
	for it := range 175 {
		m, n, k := 1+rng.IntN(132), 1+rng.IntN(136), 1+rng.IntN(33)
		switch it {
		case 0:
			m, n, k = 1, 1, 8192
		case 1:
			m, n, k = 8192, 1, 5
		case 2:
			m, n, k = 1, 8192, 7
		case 3:
			m, n, k = 127, 127, 131
		case 4:
			m, n, k = 23, 19, 1
		case 5:
			m, n, k = 1, 1, 1
		}
		if it%4 == 0 && it > 5 {
			n = m
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, v := range [][]float32{a, b} {
			for i := range v {
				if it%13 != 0 && rng.IntN(12) < it%12 {
					v[i] = float32(1 + rng.IntN(255))
				}
			}
		}
		for l := range k {
			if rng.IntN(5) == 0 {
				for i := range m {
					a[i*k+l] = 0
				}
				clear(b[l*n : (l+1)*n])
			}
		}
		end := min(m, n, (it%5)*32)
		for i := range end {
			for l := range k {
				b[l*n+i] = a[i*k+l]
			}
		}
		share := it%7 != 0
		p, _ := PackPairedBytes(a, b, m, k, n, share)
		q, ok := PackMatchedBytes(a, b, m, k, n, share)
		if !ok || q.Shared() != p.Shared() || q.Bytes() > p.Bytes() ||
			q.WireDepth() < 1 || q.WireDepth() > k || q.OrderBytes() > 2*k ||
			len(q.AppendTo(nil)) != q.Bytes() {
			t.Fatal("layout", it)
		}
		u, _ := p.Updates()
		v, _ := q.Updates()
		if v > u {
			t.Fatal(it, u, v)
		}
		x, y := make([]float32, len(a)), make([]float32, len(b))
		for i := range x {
			x[i] = -1
		}
		for i := range y {
			y[i] = -1
		}
		q.Unpack(x, y)
		if !slices.Equal(x, a) || !slices.Equal(y, b) {
			t.Fatal("unpack", it)
		}
		expected, actual := make([]float32, m*n), make([]float32, m*n)
		p.MulFull(expected)
		for _, mul := range []func([]float32){q.Mul, q.MulFull} {
			mul(actual)
			if !slices.Equal(actual, expected) {
				t.Fatal("product", it)
			}
		}
		d := q.WireDepth()
		compactA, compactB := make([]float32, m*d), make([]float32, d*n)
		for l := range d {
			src := q.original(l)
			for i := range m {
				compactA[i*d+l] = a[i*k+src]
			}
			copy(compactB[l*n:(l+1)*n], b[src*n:(src+1)*n])
		}
		raw, _ := PackPairedBytes(compactA, compactB, m, d, n, share)
		if !slices.Equal(raw.AppendTo(nil), q.AppendTo(nil)) {
			t.Fatal("wire", it)
		}
	}
}

func TestMatchingRejects(t *testing.T) {
	for _, f := range []float32{-1, math.Float32frombits(1 << 31), 1.5, 256, float32(math.NaN())} {
		if _, ok := PackMatchedBytes([]float32{f}, []float32{0}, 1, 1, 1, true); ok {
			t.Fatal(f)
		}
	}
}
