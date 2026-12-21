//go:build !purego

package fmatrix

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

type kernel func(*float32, *float32, *float32, int, int, int, int, int)

var kernels = []struct {
	h, w int
	f    kernel
}{
	{6, 16, tile6x4}, {5, 16, tile5x4}, {4, 16, tile4x4}, {3, 16, tile3x4}, {2, 16, tile2x4}, {1, 16, tile1x4}, {4, 24, tile4x6}, {5, 20, tile5x5}, {7, 12, tile7x3}, {8, 8, tile8x2}, {8, 4, tile8x1}, {4, 8, tile4x2}, {4, 4, tile4x1}, {4, 12, tile4x3}, {3, 24, tile3x6}, {2, 24, tile2x6}, {1, 24, tile1x6},
}

func TestTile(t *testing.T) {
	for _, p := range kernels {
		for k := 1; k <= 33; k++ {
			a, b, c := make([]float32, 8*40), make([]float32, 40*33), make([]float32, 8*35)
			for i := range a {
				a[i] = float32(rand.IntN(11) - 5)
			}
			for i := range b {
				b[i] = float32(rand.IntN(11) - 5)
			}
			for add := 0; add <= 1; add++ {
				p.f(&c[0], &a[0], &b[0], k, 40*4, 33*4, 35*4, add)
				for i := range c {
					r, j := i/35, i%35
					var s float32
					if r < p.h && j < p.w {
						for l := 0; l < k; l++ {
							s += a[r*40+l] * b[l*33+j]
						}
					}
					if c[i] != s*float32(add+1) {
						t.Fatalf("%dx%d k%d index%d %v want %v", p.h, p.w, k, i, c[i], s)
					}
				}
			}
		}
	}
}
func BenchmarkTile(b *testing.B) {
	for _, k := range []int{16, 64, 256} {
		for _, p := range kernels {
			b.Run(fmt.Sprintf("%dx%d/k%d", p.h, p.w, k), func(b *testing.B) {
				a, v, c := make([]float32, 8*k), make([]float32, k*p.w), make([]float32, 8*p.w)
				for b.Loop() {
					p.f(&c[0], &a[0], &v[0], k, k*4, p.w*4, p.w*4, 0)
				}
				b.ReportMetric(float64(2*p.h*p.w*k*b.N)/float64(b.Elapsed()), "GF/s")
			})
		}
	}
}
