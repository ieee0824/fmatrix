package blockquant

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Deliberately use a different expression: take the maximum affine
// function over the eight possible codes separately for every element.
func envelope(x []float32, s float64) float64 {
	var h float64
	for _, v := range x {
		var best float64
		for d := 1; d <= 7; d++ {
			best = max(best, 2*float64(d)*float64(v)-float64(d*d)*s)
		}
		h += best
	}
	return h
}

func TestChordUpper(t *testing.T) {
	r := rand.New(rand.NewPCG(113, 769))
	for h := range 160 {
		x := make([]float32, 1+h%56)
		for i := range x {
			x[i] = float32(1+r.IntN(127)) / 64
		}
		a := point{s: r.Float64() * 2}
		b := point{s: a.s + 2*r.Float64()}
		a.h = envelope(x, a.s)
		b.h = envelope(x, b.s)
		bound := chordUpper(&a, &b)
		for j := range 129 {
			s := a.s + (b.s-a.s)*float64(j)/128
			if g := s * envelope(x, s); g > bound+1e-12*float64(len(x)) {
				t.Fatal("missed", bound, g, s, a, b)
			}
		}
	}
}

func TestChordSweepAgreement(t *testing.T) {
	r := rand.New(rand.NewPCG(933, 475))
	for _, n := range []int{1, 2, 3, 8, 16, 17, 31, 32, 64, 128, 256, 512, 784, 1280, 4096, 4480, 131072} {
		x, w := make([]float32, n), make([]float32, n)
		sums := make([]float64, n+1)
		for trial := range 32 {
			if n > 10000 && trial > 5 {
				break
			}
			var l2 float64
			for i := range x {
				z := float32(r.NormFloat64())
				switch trial % 8 {
				case 1:
					z = float32(r.IntN(63) - 31)
				case 2:
					z = math.Float32frombits(r.Uint32() & 0xff7f0000)
				case 3:
					z = math.Float32frombits(r.Uint32() & 0x7f)
				case 4:
					z = math.Float32frombits(0x7f7fffff - r.Uint32()%256)
				case 5:
					z = math.Float32frombits(math.Float32bits(z) & 0xffff0000)
				case 6:
					if r.IntN(16) != 0 {
						z = 0
					}
				case 7:
					z = math.Float32frombits(math.Float32bits(float32(r.IntN(8)+1)) + uint32(r.IntN(5)-2))
				}
				x[i] = z
				l2 += float64(z) * float64(z)
			}
			ref, old := fitWithSums(x, LeastSquares, w, nil)
			now, cost := fitWithSums(x, Chord, w, sums)
			if !(math.Abs(old-cost) <= 1e-12*l2) || now < 0 || math.IsNaN(float64(now)) {
				t.Fatal(n, trial, ref, now, old, cost, l2)
			}
		}
	}
}

func TestChordEdgeEvents(t *testing.T) {
	// Enumerate multisets of four positive values on a small grid.
	// Include tied thresholds and arbitrarily small rescalings.
	var x [4]float32
	var sums [5]float64
	for a := 1; a <= 8; a++ {
		for b := a; b <= 8; b++ {
			for c := b; c <= 8; c++ {
				for d := c; d <= 8; d++ {
					for _, scale := range []float32{1, 1.0 / 7, math.SmallestNonzeroFloat32, math.MaxFloat32 / 8} {
						x = [4]float32{float32(a) * scale, float32(b) * scale, float32(c) * scale, float32(d) * scale}
						best := bruteScale(x[:])
						s := chord(x[:], sums[:])
						u := cost(x[:], s, Chord)
						if math.IsNaN(u) || math.Abs(best-u) > best*1e-12 {
							t.Fatal(x, s, best, u)
						}
					}
				}
			}
		}
	}
}

func BenchmarkScaleSearch(b *testing.B) {
	r := rand.New(rand.NewPCG(513, 999))
	for _, n := range []int{16, 32, 64, 128, 256, 512, 1280, 4096} {
		var samples [64][]float32
		for j := range samples {
			a := make([]float32, n)
			for i := range a {
				a[i] = float32(0.01 + math.Abs(r.NormFloat64()))
			}
			slices.Sort(a)
			samples[j] = a
		}
		sums := make([]float64, n+1)
		b.Run(fmt.Sprintf("%d/sweep", n), func(b *testing.B) {
			i := 0
			for b.Loop() {
				sweep(samples[i&63])
				i++
			}
		})
		b.Run(fmt.Sprintf("%d/chord", n), func(b *testing.B) {
			i := 0
			for b.Loop() {
				chord(samples[i&63], sums)
				i++
			}
		})
	}
}
