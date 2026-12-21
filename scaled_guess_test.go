package fmatrix

import (
	"fmatrix/internal/fixture"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

func TestCertifiedPrediction(t *testing.T) {
	const m, k, n = 256, 256, 256
	a, b := fixture.Axes(m, k, n, rand.New(rand.NewPCG(167, m*k+n)))
	s := ScaledBytes{m: m, k: k, n: n, e: predictAxes(a, b, m, k, n), data: make([]byte, (m+n)*k)}
	if s.e == nil || !s.certify(a, b, k) {
		t.Fatal("expected a valid maximum-based candidate")
	}
	checkPair(t, a, b, m, k, n)
	// A low-amplitude first feature of B makes the prediction fail
	// even though an all-zero exponent assignment is feasible.
	for i := range a {
		a[i] = 127
	}
	for j := range b {
		b[j] = 127
		if j < n {
			b[j] = 1
		}
	}
	s.e = predictAxes(a, b, m, k, n)
	if s.e == nil || s.certify(a, b, k) {
		t.Fatal("expected divisibility check to reject")
	}
	checkPair(t, a, b, m, k, n)
	for _, v := range []float32{math.Float32frombits(1 << 31), math.SmallestNonzeroFloat32, 0.33333334, float32(math.NaN()), float32(math.Inf(1))} {
		b[len(b)-1] = v
		if _, ok := PackScaledBytes(a, b, m, k, n); ok {
			t.Fatal("accepted invalid final entry", v)
		}
	}
}

func TestByteCertificate(t *testing.T) {
	for exp := 1; exp < 255; exp++ {
		for _, frac := range []uint32{0, 1, 1 << 16, 1 << 17, 0x7e0000, 0x7f0000, 0x7fffff} {
			for sign := range 2 {
				x := math.Float32frombits(uint32(sign)<<31 | uint32(exp)<<23 | frac)
				lo, hi := byteInterval(x)
				for h := exp - 136; h <= exp-125; h++ {
					v, ok := checkedByte(x, int16(h))
					if ok != (lo <= h && h <= hi) || ok && math.Ldexp(float64(int8(v)), h) != float64(x) {
						t.Fatalf("%g shift %d code %d ok=%v", x, h, int8(v), ok)
					}
				}
			}
		}
	}
}

func BenchmarkScaledBytes(b *testing.B) {
	for _, n := range []int{128, 256, 512, 1024} {
		x, y := fixture.Axes(n, n, n, rand.New(rand.NewPCG(167, uint64(n*n+n))))
		s, ok := PackScaledBytes(x, y, n, n, n)
		if !ok {
			b.Fatal(n)
		}
		out := make([]float32, n*n)
		b.Run(fmt.Sprintf("encode/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, ok := PackScaledBytes(x, y, n, n, n); !ok {
					b.Fatal(n)
				}
			}
		})
		b.Run(fmt.Sprintf("mul/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s.Mul(out)
			}
		})
	}
}
