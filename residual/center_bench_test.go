package residual

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

// Vary the signs and sizes of the outliers, so there is no constant
// multiplier across the sparse part. The dense background is allowed
// to vary by inner coordinate.
func centerBenchInputs(h, k, d int) (a, b []float32) {
	rng := rand.New(rand.NewPCG(9, 249))
	a, b = make([]float32, h*k), make([]float32, k*h)
	for s, x := range [][]float32{a, b} {
		for t := range k {
			step, pos := 1, t*h
			if s == 0 {
				step, pos = k, t
			}
			c := float32(rng.IntN(15)-7) / 4
			for i := range h {
				x[pos+i*step] = c
			}
			for _, i := range rng.Perm(h / 2)[:d] {
				v := float32(rng.IntN(7)+1) / 4
				if rng.IntN(2) == 1 {
					v = -v
				}
				x[pos+2*i*step] += v
			}
		}
	}
	return
}

func BenchmarkDenseCenters(b *testing.B) {
	const h = 1024
	for _, d := range []int{1, 8, 32, 64} {
		b.Run(fmt.Sprintf("d%d", d), func(b *testing.B) {
			a, x := centerBenchInputs(h, h, d)
			all := Budget{math.MaxInt64, math.MaxInt64}
			p, ok := TryCentered(a, x, h, h, h, all)
			if !ok {
				b.Fatal("rejected")
			}
			c, w := make([]float32, h*h), make([]float32, p.WorkFloats())
			b.Run("build", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, ok := TryCentered(a, x, h, h, h, all); !ok {
						b.Fatal("rejected")
					}
				}
			})
			b.Run("grid", func(b *testing.B) {
				for b.Loop() {
					p.ProductGrid()
				}
			})
			b.Run("mul", func(b *testing.B) {
				for b.Loop() {
					p.Mul(c, w, nil)
				}
			})
		})
	}
}
