package fmatrix

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAdaptiveRightPanelBytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(301, 124))
	for _, k := range []int{0, 1, 3, 9, 63, 64, 65, 129} {
		for _, n := range []int{0, 1, 7, 8, 9, 13, 24, 35, 129} {
			b := make([]float32, k*n)
			for i := range b {
				switch (i / n) / 64 {
				case 0:
					b[i] = float32(rng.IntN(120)-60) / 32
				case 1:
					b[i] = math.Float32frombits(rng.Uint32())
				}
			}
			lens := AdaptiveRightPanelBytes(b, k, n)
			if len(lens) != (n+7)/8 {
				t.Fatal(k, n)
			}
			for begin := range lens {
				total := 0
				for end := begin; end < len(lens); end++ {
					total += lens[end]
					w := min(8*(end+1), n) - 8*begin
					buf := make([]float32, w*k)
					for i := 0; i < k; i++ {
						copy(buf[i*w:][:w], b[i*n+8*begin:])
					}
					if got := PackRightAdaptive(buf, k, w).Bytes(); got != total {
						t.Fatalf("%dx%d panels %d..%d: %d != %d", k, n, begin, end, got, total)
					}
				}
			}
		}
	}
}
