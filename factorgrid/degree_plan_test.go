package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent polynomial evaluation, in deficit order.
func degreeWeights(d int, mask uint64) []int64 {
	w := make([]int64, d+1)
	for t := 0; t <= d; t++ {
		for j := 0; j <= t; j++ {
			if mask>>j&1 != 0 {
				w[d-t] += smallPascal(t, j)
			}
		}
	}
	return w
}

func TestDegreeProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(291, 912))
	count := 0
	for k := 2; k <= 9; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				a, row, col := crossFixture(rng, k, r, s, []uint64{3, 7, 2, 15, 31, 4}, count%5, count%7)
				l, err := RecognizeLayers(a, len(row), len(col))
				if err != nil {
					t.Fatal(k, r, s, err)
				}
				original, err := l.CompileDegrees()
				if err != nil {
					t.Fatal(err)
				}
				checkArithmetic(t, a, len(row), len(col), rng, original)
				d := min(r, s)
				for mask := uint64(1); mask < uint64(2)<<d; mask++ {
					w := degreeWeights(d, mask)
					p, err := l.CompileDegreeProfile(w)
					if err != nil || !slices.Equal(p.Passes(), []uint64{mask}) {
						t.Fatal(k, r, s, mask, err)
					}
					ref := betweenReference(k, r, s, w, l.rows, l.cols)
					checkArithmetic(t, ref, len(row), len(col), rng, p)
					if p.Stats().Multiplies != len(row)+len(col) || p.RetainedBytes() == 0 || p.Stats().Additions-p.TransposeStats().Additions != len(col)-len(row) {
						t.Fatal(p.Stats())
					}
					count++
				}
			}
		}
	}
	t.Log("physical products", count)
}

func verifyDegreePartition(t *testing.T, p *DegreePlan, w []int64, cols int) {
	t.Helper()
	full, err := CompileBetween(p.k, p.r, p.s, w)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(291, 19))
	for _, tr := range []bool{false, true} {
		in, out := p.Cols(), p.Rows()
		run, base := p.Mul, full.Mul
		if tr {
			run, base, in, out = p.MulTranspose, full.MulTranspose, out, in
		}
		x := make([]int64, in*cols)
		for i := range x {
			x[i] = int64(rng.Uint64())
		}
		y, z := make([]int64, out*cols), make([]int64, out*cols)
		for i := range y {
			y[i] = -1234
		}
		v := make([]int64, p.WorkLen())
		if base(z, x, cols, make([]int64, full.WorkLen())) != nil || run(y, x, cols, v) != nil || !slices.Equal(y, z) {
			t.Fatal("full plan", p.k, p.r, p.s, tr)
		}
		if out == in {
			if p.InPlaceWorkLen() > len(v) && run(x, x, cols, v) != ErrWork {
				t.Fatal("in place size")
			}
			if run(x, x, cols, make([]int64, p.InPlaceWorkLen())) != nil || !slices.Equal(x, z) {
				t.Fatal("alias")
			}
		}
	}
}

func TestDegreeGaps(t *testing.T) {
	const d = 1 | 1<<3 | 1<<7
	w := degreeWeights(8, d)
	p, err := CompileDegrees(18, 8, 8, w)
	if err != nil || p.WorkLen() != 33000 || p.Stats().Additions != 965389 {
		t.Fatal(err, p)
	}
	verifyDegreePartition(t, p, w, 2)
	q, err := p.partition([]uint64{1 | 1<<3, 1 << 7})
	if err != nil {
		t.Fatal(err)
	}
	verifyDegreePartition(t, q, w, 2)
	for _, groups := range [][]uint64{{0, d}, {d, d}, {1, 1 << 3}, {1, 1<<3 | 1<<6 | 1<<7}, {d | 1<<53}} {
		if _, err := p.partition(groups); err != ErrShape {
			t.Fatal(groups)
		}
	}

	for _, example := range []struct{ r, adds int }{{5, 25339}, {6, 32267}} {
		r := example.r
		f := degreeWeights(r, 62)
		a, e := CompileDegrees(12, r, 6, f)
		if e != nil {
			t.Fatal(e)
		}
		b, e := a.partition([]uint64{26, 36})
		if e != nil || b.WorkLen() != 910 || b.Stats().Additions != example.adds {
			t.Fatal(e, b)
		}
		verifyDegreePartition(t, b, f, 3)
	}
	for _, f := range [][]int64{{0, 0, 0}, {1, 1, 1}, {-1 << 63, 2, -1}, {5, 0, 5}, {1, 0, 0}} {
		a, e := CompileDegrees(16, 2, 8, f)
		if e != nil {
			t.Fatal(e)
		}
		verifyDegreePartition(t, a, f, 3)
	}
}
