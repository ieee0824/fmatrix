package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func checkPairPrograms(t *testing.T, m JohnsonMethod, start int, q int64) {
	t.Helper()
	rng := rand.New(rand.NewPCG(238, uint64(q)))
	for r := start; r <= 5; r++ {
		for _, copies := range [][2]int{{0, 0}, {5, 3}} {
			a, x, y := plantedLayer(rng, 2*r, r, q, copies[0], copies[1])
			p, err := CompileJohnsonMethod(a, len(x), len(y), m)
			if err != nil {
				t.Fatal(r, m, err)
			}
			checkArithmetic(t, a, len(x), len(y), rng, p)
			f, b := p.Stats(), p.TransposeStats()
			if p.WorkLen() != 1<<(2*r-1) || f.Additions-b.Additions != len(y)-len(x) || f.Multiplies != b.Multiplies {
				t.Fatal(r, f, b)
			}
			if r == 4 && m == ComplementPairs && q == 2 && (f.Additions != 671+copies[1] || f.Multiplies != 39+len(x)+len(y) || len(p.f.runs) != 53) {
				t.Fatal(f, len(p.f.runs))
			}
			tx, ty, tw := make([]int64, len(x)), make([]int64, len(y)), make([]int64, p.WorkLen())
			if testing.AllocsPerRun(10, func() {
				if p.Mul(tx, ty, 1, tw) != nil || p.MulTranspose(ty, tx, 1, tw) != nil {
					panic("invalid")
				}
			}) != 0 {
				t.Fatal(r, m)
			}
			if copies[0] == 0 {
				t.Log("k weight base method core adds mult work", 2*r, r, q, m, f.Additions, f.Multiplies-2*len(x), p.WorkLen())
			}
		}
	}
}
func TestPairPrograms(t *testing.T) {
	checkPairPrograms(t, ComplementPairs, 1, 2)
	rng := rand.New(rand.NewPCG(238, 55))
	for _, c := range []struct {
		k, r int
		q    int64
	}{{7, 3, 2}, {6, 3, 3}} {
		a, x, y := plantedLayer(rng, c.k, c.r, c.q, 0, 0)
		if _, err := CompileJohnsonMethod(a, len(x), len(y), ComplementPairs); err != ErrLayerMethod {
			t.Fatal(c, err)
		}
	}
}
