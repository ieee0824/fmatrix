package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestDualSums(t *testing.T) {
	rng := rand.New(rand.NewPCG(2541, 180))
	for r := 1; r <= 5; r++ {
		for _, q := range []int64{2, 3, 4} {
			a, x, y := plantedLayer(rng, 2*r, r, q, 3, 7)
			p, err := CompileJohnsonMethod(a, len(x), len(y), DualSums)
			if err != nil || p.Base() != uint64(q) {
				t.Fatal(r, q, err)
			}
			checkArithmetic(t, a, len(x), len(y), rng, p)
			if q == 2 && p.Stats().Multiplies != len(x)+len(y) {
				t.Fatal(r, p.Stats())
			}
		}
		a, x, y := radialFixture(rng, 2*r, []uint64{1, 9, 15, 3, 11, 5}[:r+1], 5, 3)
		s, err := RecognizeRadial(a, len(x), len(y))
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Compile(DualSums)
		if err != nil {
			t.Fatal(err)
		}
		checkArithmetic(t, a, len(x), len(y), rng, p)
	}
	a, x, y := plantedLayer(rng, 7, 3, 2, 0, 0)
	if _, err := CompileJohnsonMethod(a, len(x), len(y), DualSums); err != ErrLayerMethod {
		t.Fatal(err)
	}
}
