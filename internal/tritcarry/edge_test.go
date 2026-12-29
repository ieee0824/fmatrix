package tritcarry

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestEdgeDecision(t *testing.T) {
	var selected [5]int
	for _, s := range [][2]int{{36, 384}, {54, 2048}, {90, 896}, {90, 1152}, {126, 8192}, {432, 2048}, {900, 512}, {1440, 2048}} {
		for r := range 18 {
			m, k := s[0]+r, s[1]
			for _, n := range []int{1, 2, 4} {
				got := edgeCover(m, k, n)
				want := r == 16 || r == 17
				if k >= 1024 {
					want = want || r >= 8 && r <= 12 || n != 2 && r >= 13 && r <= 15
				}
				if got != want {
					t.Fatal(m, k, n, got)
				}
				if got {
					selected[n]++
					if _, ok := coverLayout(m); !ok {
						t.Fatal("unavailable cover", m)
					}
				}
			}
		}
	}
	if selected != [5]int{0, 56, 41, 0, 56} {
		t.Fatal(selected)
	}
}

func TestEdgeMul(t *testing.T) {
	r := rand.New(rand.NewPCG(2026122911, 35))
	for _, s := range [][2]int{{1, 128}, {16, 128}, {17, 1024}, {36, 384}, {52, 384}, {62, 1024}, {67, 1024}, {68, 896}, {71, 1152}, {144, 128}} {
		m, k := s[0], s[1]
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(r.IntN(3)) - 1
		}
		base, err := PackNine(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{1, 2, 4} {
			input := slices.Clone(a)
			p, err := PackEdge(input, m, k, n)
			if err != nil {
				t.Fatal(err)
			}
			clear(input)
			if (p.nine == nil) == (p.cover == nil) || p.Bytes() > base.Bytes() || p.WorkLen() != base.WorkLen(n) {
				t.Fatal(m, k, n, p)
			}
			b, w := make([]int8, k*n), make([]int8, p.WorkLen())
			dst, want := make([]int32, m*n), make([]int32, m*n)
			for rep := range 2 {
				clear(want)
				for j := range b {
					b[j] = int8(r.Uint32())
					if rep == 0 {
						b[j] = -128
					}
				}
				for i, x := range a {
					for j := range n {
						want[(i/k)*n+j] += int32(x) * int32(b[(i%k)*n+j])
					}
				}
				if err = p.Mul(dst, b, w); err != nil || !slices.Equal(dst, want) {
					t.Fatal(m, k, n, rep, err)
				}
			}
			if p.Mul(dst[1:], b, w) != ErrShape || p.Mul(dst, b[1:], w) != ErrShape ||
				len(w) > 0 && p.Mul(dst, b, w[1:]) != ErrShape {
				t.Fatal("shape")
			}
			if testing.AllocsPerRun(5, func() {
				if p.Mul(dst, b, w) != nil {
					panic("bad product")
				}
			}) != 0 {
				t.Fatal("allocated")
			}
			last := a[len(a)-1]
			a[len(a)-1] = 2
			if _, err = PackEdge(a, m, k, n); err != ErrTrit {
				t.Fatal("bad trit", m, k, n, err)
			}
			a[len(a)-1] = last
		}
	}
	if (*EdgePlan)(nil).Mul(nil, nil, nil) != ErrShape || new(EdgePlan).Mul(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, s := range [][3]int{{0, 128, 1}, {1, 128, 3}, {1, 127, 2}, {3, 128, 4}, {-1, 128, 2}} {
		if _, err := PackEdge(make([]int8, 128), s[0], s[1], s[2]); err != ErrShape {
			t.Fatal(s)
		}
	}
}
