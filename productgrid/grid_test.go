package productgrid

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func generate(axes []Axis, seed uint64) ([]int64, int) {
	n := 1
	for _, f := range axes {
		n *= f.Width
	}
	a := make([]int64, n*n)
	rng := rand.New(rand.NewPCG(seed, 7))
	u, v := rng.Perm(n), rng.Perm(n)
	for i, x := range u {
		for j, y := range v {
			q := int64(6*(1+3*i)) * int64(10*(1+5*j))
			if i%3 == 0 {
				q = -q
			}
			if j%4 < 2 {
				q = -q
			}
			stride := 1
			for _, f := range axes {
				if x/stride%f.Width == y/stride%f.Width {
					q *= f.Delta + 1
				}
				stride *= f.Width
			}
			a[i*n+j] = q
		}
	}
	return a, n
}

func checkProducts(t *testing.T, a []int64, n int, p interface {
	WorkLen() int
	Mul([]int64, []int64, int, []int64) error
	MulTranspose([]int64, []int64, int, []int64) error
}) {
	t.Helper()
	in := rand.New(rand.NewPCG(33, 55))
	for _, cols := range []int{1, 4} {
		x := make([]int64, n*cols)
		for i := range x {
			x[i] = int64(in.Uint64())
		}
		for rev, mul := range []func([]int64, []int64, int, []int64) error{p.Mul, p.MulTranspose} {
			got, want := slices.Clone(x), make([]int64, len(x))
			for i := range n {
				for j := range n {
					ij := i*n + j
					if rev == 1 {
						ij = j*n + i
					}
					for q := range cols {
						want[i*cols+q] += a[ij] * x[j*cols+q]
					}
				}
			}
			if err := mul(got, got, cols, make([]int64, p.WorkLen())); err != nil || !slices.Equal(got, want) {
				t.Fatalf("n=%d rev=%d width=%d err=%v", n, rev, cols, err)
			}
		}
	}
}
func TestDiscover(t *testing.T) {
	for _, axes := range [][]Axis{
		{{2, 1}}, {{7, 5}}, {{2, 1}, {2, 1}}, {{3, 1}, {2, 1}, {4, 3}},
		{{5, 19}, {2, 1}, {3, 9}, {2, 1}}, {{3, 1}, {3, 2}, {3, 5}},
		{{2, 1}, {2, 1}, {2, 1}, {2, 1}, {2, 1}, {2, 1}, {2, 1}, {2, 1}},
	} {
		for seed := range uint64(5) {
			a, n := generate(axes, seed)
			c := slices.Clone(a)
			p, err := Compile(c, n)
			if err != nil || !slices.Equal(c, a) {
				t.Fatal(axes, seed, err)
			}
			clear(c)
			got := p.Axes()
			if len(got) != len(axes) {
				t.Fatal(got, axes)
			}
			stats := Stats{Order: n, Axes: len(axes), Multiplies: 2 * n}
			for _, f := range axes {
				i := slices.Index(got, f)
				if i < 0 {
					t.Fatal(got, axes)
				}
				got = slices.Delete(got, i, i+1)
				stats.Additions += 2*n - n/f.Width
				if f.Delta > 1 {
					stats.Multiplies += n
				}
			}
			if p.Stats() != stats || p.WorkLen() != n || p.RetainedBytes() == 0 {
				t.Fatal(p.Stats(), stats)
			}
			checkProducts(t, a, n, p)
		}
	}
}

func TestExtremalAndInvalid(t *testing.T) {
	for _, a := range [][]int64{{math.MinInt64, 1, 1, math.MinInt64}, {math.MaxInt64, 1, -1, -math.MaxInt64}, {1, -2, 2, -1}, {-15, 48, 20, -16}} {
		p, err := Compile(a, 2)
		if err != nil {
			t.Fatal(a, err)
		}
		checkProducts(t, a, 2, p)
	}
	a, n := generate([]Axis{{2, 2}, {3, 1}, {5, 5}}, 1)
	for i, v := range a {
		for _, bad := range []int64{-v, 0, v + 1} {
			a[i] = bad
			if _, err := Compile(a, n); !errors.Is(err, ErrGrid) {
				t.Fatal(i, bad, err)
			}
		}
		a[i] = v
	}
	for _, s := range []int{-1, 0, 1, 2, math.MaxInt} {
		if _, err := Compile(a, s); !errors.Is(err, ErrShape) {
			t.Fatal(s, err)
		}
	}
	p, err := Compile(a, n)
	if err != nil {
		t.Fatal(err)
	}
	x, y, w := make([]int64, n), make([]int64, n), make([]int64, n)
	if p.Mul(y, x, 1, w[1:]) != ErrWork || p.Mul(y, x, 2, w) != ErrShape || p.Mul(y, x, math.MaxInt, w) != ErrShape || p.MulTranspose(y, x[1:], 1, w) != ErrShape {
		t.Fatal("shape")
	}
	if alloc := testing.AllocsPerRun(20, func() {
		if err := p.Mul(y, x, 1, w); err != nil {
			panic(err)
		}
	}); alloc != 0 {
		t.Fatal(alloc)
	}
}
