package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBanded(t *testing.T) {
	rng := rand.New(rand.NewPCG(266, 513))
	id := func(n int) []place {
		a := make([]place, n)
		for i := range a {
			a[i] = place{i, 1}
		}
		return a
	}
	programs := 0
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				w := make([]int64, min(r, s)+1)
				for i := range w {
					w[i] = int64(rng.Uint64())
				}
				if k%2 == 0 {
					w[0] = math.MinInt64
					w[1] = 0
				}
				input := slices.Clone(w)
				p, err := CompileBanded(k, r, s, input)
				if err != nil {
					t.Fatal(err)
				}
				clear(input)
				m, n := p.Rows(), p.Cols()
				a := betweenReference(k, r, s, w, id(m), id(n))
				checkArithmetic(t, a, m, n, rng, p)
				f, b := p.Stats(), p.TransposeStats()
				l, d := p.row.lo, p.row.hi
				adds := bitBandCost(k, s, l, d) + bitBandCost(k, r, l, d) + p.row.values - m
				if f.Additions != adds || b.Additions != adds+m-n || f.Multiplies != b.Multiplies || p.RetainedBytes() == 0 {
					t.Fatal(k, r, s, f, b)
				}
				value, x, y := crossFixture(rng, k, r, s, []uint64{3, 7, 2, 15, 31, 4}, programs%5, programs%11)
				layers, err := RecognizeLayers(value, len(x), len(y))
				if err != nil {
					t.Fatal(k, r, s, err)
				}
				q, err := layers.CompileBanded()
				if err != nil || q.Rows() != len(x) || q.Cols() != len(y) {
					t.Fatal(err)
				}
				checkArithmetic(t, value, len(x), len(y), rng, q)
				q, err = layers.CompileBandedProfile(w)
				if err != nil {
					t.Fatal(err)
				}
				data := betweenReference(k, r, s, w, layers.rows, layers.cols)
				checkArithmetic(t, data, len(x), len(y), rng, q)
				in, out, work := make([]int64, len(y)), make([]int64, len(x)), make([]int64, q.WorkLen())
				if got := testing.AllocsPerRun(5, func() {
					if q.Mul(out, in, 1, work) != nil || q.MulTranspose(in, out, 1, work) != nil {
						panic("shape")
					}
				}); got != 0 {
					t.Fatal(k, r, s, got)
				}
				programs += 3
			}
		}
	}
	t.Log("programs", programs)
}

func TestBandedBounds(t *testing.T) {
	if err := (*Banded)(nil).Mul(nil, nil, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := (*Layers)(nil).CompileBanded(); err != ErrShape {
		t.Fatal(err)
	}
	for _, q := range [][3]int{{1, 1, 1}, {4, 0, 2}, {4, 1, 0}, {4, 1, 3}, {4, 3, 1}, {2, 0, 0}, {16, 2, 2}, {math.MaxInt, 1, 1}, {5000, 1, 18}} {
		if _, err := CompileBanded(q[0], q[1], q[2], []int64{1, 3}); err != ErrShape {
			t.Fatal(q, err)
		}
	}
}

func TestBandedWide(t *testing.T) {
	var rng = rand.New(rand.NewPCG(278, 16))
	for _, w := range [][]int64{{7, 5, 2}, {1, 0, 0}, {2, 1, 0}, {4, 4, 4}, {5, 3, 3}, {0, 0, 0}} {
		p, err := CompileBanded(16, 2, 8, w)
		if err != nil {
			t.Fatal(err)
		}
		full, err := CompileBetween(16, 2, 8, w)
		if err != nil {
			t.Fatal(err)
		}
		for _, tr := range []bool{false, true} {
			m, n := p.Rows(), p.Cols()
			eval, base := p.Mul, full.Mul
			if tr {
				m, n = n, m
				eval, base = p.MulTranspose, full.MulTranspose
			}
			x, y, z := make([]int64, 2*n), make([]int64, 2*m), make([]int64, 2*m)
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			for i := range y {
				y[i] = 1
			}
			if eval(y, x, 2, make([]int64, p.WorkLen())) != nil || base(z, x, 2, make([]int64, full.WorkLen())) != nil || !slices.Equal(y, z) {
				t.Fatal(w, tr)
			}
		}
		if w[0] == 7 && (p.WorkLen() != 230 || p.Stats().Additions != 69598 || p.TransposeStats().Additions != 56848) {
			t.Fatal(p.WorkLen(), p.Stats(), p.TransposeStats())
		}
		t.Log(w, p.WorkLen(), full.WorkLen(), p.Stats().Additions, full.Stats().Additions, p.TransposeStats().Additions, full.TransposeStats().Additions)
	}
}
