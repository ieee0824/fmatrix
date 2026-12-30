package factorgrid

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func reference(a, x []int64, m, n, w int, tr bool) []int64 {
	r := m
	if tr {
		r = n
	}
	y := make([]int64, r*w)
	for i := range m {
		for j := range n {
			u, v := i, j
			if tr {
				u, v = j, i
			}
			for k := range w {
				y[u*w+k] += a[i*n+j] * x[v*w+k]
			}
		}
	}
	return y
}
func checkRun(t *testing.T, a []int64, m, n int, rng *rand.Rand) {
	t.Helper()
	raw := slices.Clone(a)
	p, err := Compile(raw, m, n)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	if p.live != max(p.h, p.w) {
		t.Fatal("unexpected buffer growth")
	}
	checkApplication(t, a, m, n, rng, p)
}
func checkApplication(t *testing.T, a []int64, m, n int, rng *rand.Rand, p *Matrix) {
	t.Helper()
	if p.live < max(p.h, p.w) || p.WorkLen() > p.live+min(m, n) || p.RetainedBytes() == 0 {
		t.Fatal("size")
	}
	checkArithmetic(t, a, m, n, rng, p)
}

type integerCircuit interface {
	Mul([]int64, []int64, int, []int64) error
	MulTranspose([]int64, []int64, int, []int64) error
	WorkLen() int
	Stats() Stats
}

func checkArithmetic(t *testing.T, a []int64, m, n int, rng *rand.Rand, p integerCircuit) {
	t.Helper()
	work := make([]int64, p.WorkLen())
	for i := range work {
		work[i] = int64(rng.Uint64())
	}
	for _, tr := range []bool{true, false} {
		apply := p.Mul
		h, w := m, n
		if tr {
			h, w = n, m
			apply = p.MulTranspose
		}
		for _, k := range []int{1, 4, 7} {
			x := make([]int64, w*k)
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			y := make([]int64, h*k)
			want := reference(a, x, m, n, k, tr)
			if err := apply(y, x, k, work); err != nil || !slices.Equal(y, want) {
				t.Fatal("wrong output", m, n, k, tr, p.Stats(), err)
			}
			if !errors.Is(apply(y, x, k, work[:len(work)-1]), ErrWork) || !errors.Is(apply(y, x[1:], k, work), ErrShape) {
				t.Fatal("unchecked input")
			}
			if m == n {
				if err := apply(x, x, k, work); err != nil || !slices.Equal(x, want) {
					t.Fatal("in place")
				}
			}
		}
	}
}

func TestApply(t *testing.T) {
	rng := rand.New(rand.NewPCG(191, 23))
	for z := range 40 {
		for _, axes := range [][]Axis{nil, {{2, 3}, {3, 2}}, {{3, 2}, {5, 3}, {2, 7}}, {{2, 2}, {2, 2}, {3, 5}, {5, 2}}, {{5, 3}, {2, 2}, {3, 5}}} {
			a, m, n := planted(rng, axes, z%4, z%5)
			checkRun(t, a, m, n, rng)
		}
	}
	for _, shape := range [][2]int{{1, 1}, {1, 13}, {21, 1}, {4, 4}, {13, 19}, {64, 64}} {
		m, n := shape[0], shape[1]
		a := make([]int64, m*n)
		for i := range a {
			a[i] = -1 - rng.Int64N(math.MaxInt64)
		}
		a[0] = math.MinInt64
		checkRun(t, a, m, n, rng)
	}
	checkRun(t, []int64{1, 2, 2, 8, 2, 1, 4, 4, 2, 4, 1, 4, 2, 1, 1, 1}, 4, 4, rng)
}

func TestWorkspace(t *testing.T) {
	rng := rand.New(rand.NewPCG(191, 32))
	a, m, n := planted(rng, []Axis{{2, 5}, {5, 2}}, 0, 0)
	p, err := Compile(a, m, n)
	if err != nil || p.WorkLen() != 12 || p.Stats().Coefficients != 40 || p.TransposeStats().Additions != 26 {
		t.Fatal(err, p)
	}
	work := make([]int64, 12)
	x := make([]int64, 40)
	f := func() {
		if p.Mul(x, x, 4, work) != nil || p.MulTranspose(x, x, 4, work) != nil {
			panic("valid product failed")
		}
	}
	if n := testing.AllocsPerRun(100, f); n != 0 {
		t.Fatal("allocations", n)
	}
	if !errors.Is(p.Mul(nil, nil, 0, nil), ErrShape) || !errors.Is((*Matrix)(nil).Mul(nil, nil, 0, nil), ErrShape) {
		t.Fatal("shape")
	}
}
