package blockquant

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSameTreeFromMerges(t *testing.T) {
	rng := rand.New(rand.NewPCG(751, 129))
	for _, shape := range [][2]int{{1, 1}, {3, 17}, {7, 61}, {8, 100}, {11, 128}, {15, 129}, {24, 512}, {25, 1131}, {32, 4096}} {
		m, k := shape[0], shape[1]
		x := make([]float32, m*k)
		for i := range x {
			z := float32(rng.IntN(23) - 11)
			switch i / k % 5 {
			case 0:
				z = 0
			case 1:
				z = float32(rng.NormFloat64())
			case 2:
				if i%19 != 0 {
					z = 0
				}
			case 3:
				if (i%k)/16%3 != 0 {
					z = 0
				}
			}
			x[i] = z
		}
		strips := (m + 7) / 8
		for _, extra := range []int{0, 1, 2, 4, 33, strips * ((k + 15) / 16)} {
			a, err := analyze(x, m, k, 16, strips+extra, Chord, true)
			if err != nil {
				t.Fatal(err)
			}
			b, err := analyze(x, m, k, 16, strips+extra, Chord, false)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(a.root.err2, b.root.err2) {
				t.Fatal("objective", m, k, extra)
			}
			if a.p.ordered != nil || a.p.work != nil || a.p.sums != nil {
				t.Fatal("workspace retained")
			}
			for _, n := range []int{0, extra / 2, extra} {
				p, err := a.AtMost(strips + n)
				if err != nil {
					t.Fatal(err)
				}
				q, err := b.AtMost(strips + n)
				if err != nil || p.SquaredError != q.SquaredError || !slices.Equal(p.Digits, q.Digits) || !slices.Equal(p.Segments, q.Segments) {
					t.Fatal("merge disagreed with individual sorts", m, k, n, extra)
				}
			}
		}
	}
}
