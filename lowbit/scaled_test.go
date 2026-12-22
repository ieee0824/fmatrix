package lowbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestScaledProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(526, 360))
	for _, shape := range [][3]int{{1, 1, 1}, {8, 31, 5}, {19, 64, 32}, {32, 129, 17}, {33, 131, 32}, {18, 1280, 512}, {19, 1280, 32}, {40, 4096, 4096}, {16, 4096, 512}, {13, 4480, 512}} {
		m, k, g := shape[0], shape[1], shape[2]
		groups := (k-1)/g + 1
		for _, w := range []int{1, 2, 4, 8} {
			a, x := make([]int8, m*k), make([]int8, k)
			for i := range a {
				a[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
			}
			if w == 4 {
				a = pairedFixture(m, k)
			}
			for i := range x {
				x[i] = int8(rng.Uint32())
			}
			scales := make([]float32, m*groups)
			for j := range scales {
				scales[j] = float32(math.Ldexp(rng.Float64(), rng.IntN(8)-12))
				if j%7 == 0 {
					scales[j] = 0
				}
			}
			expect := make([]float32, m)
			for i := range m {
				for h := range groups {
					var v int64
					for t := h * g; t < min((h+1)*g, k); t++ {
						v += int64(a[i*k+t]) * int64(x[t])
					}
					expect[i] += float32(float32(v) * scales[i*groups+h])
				}
			}
			l, _ := PackLeft(a, m, k, w)
			e, _ := l.Compress()
			p, _ := l.Index(6)
			q, _ := l.Index(0)
			if w == 4 {
				q, _ = l.IndexRows()
			}
			for _, init := range []func(int, []float32) (*ScaledLeft, error){l.WithScales, p.WithScales, e.WithScales, q.WithScales} {
				s, err := init(g, scales)
				if err != nil {
					t.Fatal("attach scales", m, k, g, w, err)
				}
				a, b := s.Workspace()
				for _, size := range []int{a, a + 11, 2*a + 1, m*k + 256} {
					work, sums := make([]int8, size), make([]int32, b)
					got := make([]float32, m)
					if err := s.MulVec(got, x, work, sums); err != nil || !slices.Equal(got, expect) {
						t.Fatal("scaled mismatch", shape, w, size, got, expect, err)
					}
					if testing.AllocsPerRun(2, func() { s.MulVec(got, x, work, sums) }) != 0 {
						t.Fatal("allocation", shape, w)
					}
				}
			}
		}
	}
}

func TestScaleChecks(t *testing.T) {
	l, _ := PackLeft(make([]int8, 16*96), 16, 96, 4)
	values := make([]float32, 48)
	for _, g := range []int{0, -1, 97} {
		if _, err := l.WithScales(g, values); err != ErrShape {
			t.Fatal("group", g)
		}
	}
	for _, v := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		values[0] = v
		if _, err := l.WithScales(32, values); err != ErrScale {
			t.Fatal("scale", v)
		}
	}
	values[0] = 1
	s, err := l.WithScales(32, values)
	if err != nil || s.Bytes() != int64(len(l.data))+4*int64(len(values)) {
		t.Fatal("bytes")
	}
	values[0] = 43
	if s.scales[0] != 1 {
		t.Fatal("alias")
	}
	c := make([]float32, 16)
	c[0] = 47
	x := make([]int8, 96)
	if s.MulVec(c, x, nil, nil) != ErrWorkspace || s.MulVec(c[1:], x, nil, nil) != ErrShape || s.MulVec(c, x[1:], nil, nil) != ErrShape || c[0] != 47 {
		t.Fatal("guard")
	}
}

func TestScaledRetainsNoRowSums(t *testing.T) {
	const m, k = 16, 64
	l, _ := PackLeft(pairedFixture(m, k), m, k, 4)
	e, _ := l.Compress()
	p, _ := l.IndexRows()
	for _, src := range []interface {
		Bytes() int64
		WithScales(int, []float32) (*ScaledLeft, error)
	}{l, e, p} {
		before := src.Bytes()
		q, err := src.WithScales(32, make([]float32, 2*m))
		if err != nil || q.Bytes() != before-4*m+4*2*m || src.Bytes() != before {
			t.Fatal("incorrect retained size", err)
		}
		if q.layout.sum != nil || q.index != nil && q.index.layout.sum != nil || q.entropy != nil && (q.entropy.sum != nil || q.entropy.table != e.table) {
			t.Fatal("retained unused sums or duplicated the decoder table")
		}
	}
}
