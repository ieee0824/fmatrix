package factorgrid

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Rebuild every magnitude from its unique path over Z, even when
// intermediate native-word arithmetic in the application would wrap.
func checkPaths(t *testing.T, a []int64, m, n int, p *Matrix) {
	t.Helper()
	var x, z big.Int
	for i, r := range p.rows {
		for j, c := range p.cols {
			x.SetUint64(abs(r.scale))
			z.SetUint64(abs(c.scale))
			x.Mul(&x, &z)
			for _, s := range p.stages {
				out := r.index() / (p.h / (s.prefix * s.Rows))
				row, col := out%s.Rows, (c.index()/s.suffix)%s.Cols
				pos := (out/s.Rows)*s.suffix + c.index()%s.suffix
				w := uint64(s.coeff[(s.index(pos)*s.Rows+row)*s.Cols+col])
				z.SetUint64(w)
				x.Mul(&x, &z)
			}
			if !x.IsUint64() || x.Uint64() != abs(a[i*n+j]) {
				t.Fatal("coefficient", m, n, i, j, &x, a[i*n+j])
			}
		}
	}
	if p.Stats().Coefficients > m*n {
		t.Fatal("too many coefficients")
	}
}

func TestPaths(t *testing.T) {
	rng := rand.New(rand.NewPCG(190, 22))
	for z := range 100 {
		for _, axes := range [][]Axis{nil, {{2, 3}, {3, 2}}, {{3, 2}, {5, 3}, {2, 7}}, {{2, 2}, {2, 2}, {3, 5}, {5, 2}}} {
			a, m, n := planted(rng, axes, z%4, z%5)
			p, err := Compile(a, m, n)
			if err != nil || p.Stats().Factors != len(axes) {
				t.Fatal(axes, z, err)
			}
			checkPaths(t, a, m, n, p)
		}
	}
}
func TestRationalScales(t *testing.T) {
	for _, a := range [][]int64{
		{1, 2, 2, 8, 2, 1, 4, 4, 2, 4, 1, 4, 2, 1, 1, 1},
		{math.MinInt64, -1, -3, -1, -1, -2, -3, -2, -1, -2, -3, -2, -2, -4, -6, -4},
		{math.MinInt64, math.MinInt64, math.MinInt64, math.MinInt64, -3, -3, -3, -3, -1, -1, -1, -1, -2, -2, -2, -2},
	} {
		p, err := Compile(a, 4, 4)
		if err != nil {
			t.Fatal(err)
		}
		checkPaths(t, a, 4, 4, p)
		t.Log(p.Stats())
	}
}
