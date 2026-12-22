package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestQuadReorder(t *testing.T) {
	rng := rand.New(rand.NewPCG(7165, 1986))
	for _, shape := range [][3]int{{1, 1, 1}, {3, 21, 9}, {7, 64, 5}, {8, 16, 16}, {9, 33, 16}, {15, 116, 48}, {16, 784, 32}, {24, 1280, 512}, {31, 4480, 4480}} {
		m, k, g := shape[0], shape[1], shape[2]
		n := 1 + (k-1)/g
		w, x := make([]int8, m*k), make([]int8, k)
		for i := range x {
			x[i] = int8(rng.Uint32())
		}
		sc := make([]float32, n*m)
		for i := range sc {
			sc[i] = rng.Float32()
		}
		for _, bal := range []bool{false, true} {
			for i := range w {
				if bal {
					w[i] = int8(rng.IntN(15) - 7)
				} else {
					w[i] = int8(rng.IntN(16) - 8)
				}
			}
			l, _ := PackLeft(w, m, k, 4)
			s, _ := l.WithScales(g, sc)
			expect := make([]float32, m)
			sums := make([]int32, n)
			if s.MulVec(expect, x, nil, sums) != nil {
				t.Fatal("original")
			}
			q, err := s.Quad()
			if err != nil {
				t.Fatal(err)
			}
			if again, err := q.Quad(); err != nil || q != again {
				t.Fatal("idempotence")
			}
			if bal {
				q, err = q.Balance()
				b, _ := s.Balance()
				other, _ := b.Quad()
				if err != nil || !slices.Equal(other.layout.data, q.layout.data) {
					t.Fatal("commutation")
				}
				sums = nil
			}
			got := make([]float32, m)
			if q.Bytes() != s.Bytes() || q.MulVec(got, x, nil, sums) != nil || !slices.Equal(got, expect) {
				t.Fatal("result", shape, bal, expect, got)
			}
			if testing.AllocsPerRun(3, func() { q.MulVec(got, x, nil, sums) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}
