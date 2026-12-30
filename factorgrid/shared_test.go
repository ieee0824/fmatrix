package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkShared(t *testing.T, a []int64, m, n int, rng *rand.Rand) *Matrix {
	t.Helper()
	b := slices.Clone(a)
	p, err := Compile(b, m, n)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := CompileShared(b, m, n)
	if err != nil {
		t.Fatal(err)
	}
	clear(b)
	checkApplication(t, a, m, n, rng, shared)
	checkPaths(t, a, m, n, shared)
	if shared.WorkLen() != p.WorkLen() || shared.RetainedBytes() > p.RetainedBytes() {
		t.Fatal("storage")
	}
	for _, pair := range [][2]Stats{{p.Stats(), shared.Stats()}, {p.TransposeStats(), shared.TransposeStats()}} {
		x, y := pair[0], pair[1]
		if x.Multiplies != y.Multiplies || x.Additions != y.Additions || y.Coefficients*8+y.IndexBytes > x.Coefficients*8 {
			t.Fatal("changed arithmetic or storage", x, y)
		}
	}
	for i, s := range p.stages {
		k := s.Rows * s.Cols
		z := shared.stages[i]
		for j := range s.prefix * s.suffix {
			pos := z.index(j)
			if !slices.Equal(s.coeff[j*k:(j+1)*k], z.coeff[pos*k:(pos+1)*k]) {
				t.Fatal("changed table", i, j)
			}
		}
	}
	return shared
}

func TestSharing(t *testing.T) {
	rng := rand.New(rand.NewPCG(200, 10))
	for i := range 100 {
		a, m, n := planted(rng, []Axis{{2, 3}, {3, 2}, {5, 2}}, i%5, i%2)
		// The column multipliers can interact with row GCDs.
		// Check those cases too, without assuming full sharing.
		checkShared(t, a, m, n, rng)
		for j := range a {
			a[j] /= int64(j%n%7 + 1)
		}
		p := checkShared(t, a, m, n, rng)
		if p.Stats().Coefficients != 22 || p.Stats().IndexBytes != 0 {
			t.Fatal(p.Stats())
		}
	}
	for k := 1; k <= 7; k++ {
		n := 1 << k
		for z := range 8 {
			f := rng.Perm(n)
			a := gaugeCube(k, func(i int) int { return f[i] & 1 })
			if z == 0 {
				a = extremal(k)
			}
			p := checkShared(t, a, n, n, rng)
			if z == 0 {
				t.Log(n, p.Stats())
			}
		}
	}
}
