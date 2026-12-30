package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestEdgeCircuits(t *testing.T) {
	rng := rand.New(rand.NewPCG(237, 16))
	cases := 0
	for k := 4; k <= 16; k++ {
		n := k * (k - 1) / 2
		a, x, y := plantedLayer(rng, k, 2, 2, 5, 3)
		for i, method := range []JohnsonMethod{EdgeDegrees, TwoAnchors, ThreeAnchors} {
			p, err := CompileJohnsonMethod(a, len(x), len(y), method)
			if k == 4 && method == ThreeAnchors {
				if err != ErrLayerMethod {
					t.Fatal(k, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(k, method, err)
			}
			checkArithmetic(t, a, len(x), len(y), rng, p)
			f, b := p.Stats(), p.TransposeStats()
			if p.WorkLen() != n+k || f.Multiplies != len(x)+len(y)+k || f.Additions != 3+4*n+k-2*(i+1) || b.Additions != f.Additions+2 {
				t.Fatal(k, method, f, b)
			}
			x1, y1, w := make([]int64, len(x)), make([]int64, len(y)), make([]int64, p.WorkLen())
			if testing.AllocsPerRun(10, func() {
				if p.Mul(x1, y1, 1, w) != nil || p.MulTranspose(y1, x1, 1, w) != nil {
					panic("invalid")
				}
			}) != 0 {
				t.Fatal(k, method)
			}
			cases++
		}
	}
	t.Log("checked edge programs", cases)
	for _, c := range []struct {
		k, r int
		q    int64
	}{{6, 2, 3}, {8, 3, 2}} {
		a, x, y := plantedLayer(rng, c.k, c.r, c.q, 0, 0)
		for _, method := range []JohnsonMethod{EdgeDegrees, TwoAnchors, ThreeAnchors, 255} {
			if _, err := CompileJohnsonMethod(a, len(x), len(y), method); err != ErrLayerMethod {
				t.Fatal(c, method, err)
			}
		}
	}
}
