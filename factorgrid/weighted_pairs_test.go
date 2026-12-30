package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestWeightedPairs(t *testing.T) {
	rng := rand.New(rand.NewPCG(247, 147))
	count, rejected := 0, 0
	for r := 1; r <= 5; r++ {
		for _, copies := range [][2]int{{0, 0}, {5, 2}} {
			a, x, y := radialFixture(rng, 2*r, []uint64{7, 1, 11, 6, 13, 15}[:r+1], copies[0], copies[1])
			s, err := RecognizeRadial(a, len(x), len(y))
			if err != nil {
				t.Fatal(err)
			}
			for trial := 0; trial < 6; trial++ {
				w := make([]int64, r+1)
				for j := range w {
					w[j] = int64(rng.Uint64())
				}
				switch trial {
				case 0:
					clear(w)
				case 1:
					for j := range w {
						w[j] = math.MinInt64
					}
				case 2:
					for j := range w {
						w[j] &= ^int64(1)
					}
				case 3:
					for j := range w {
						w[j] &= ^int64(1)
					}
					w[0] = math.MaxInt64
				case 4:
					for j := range w {
						w[j] = 1 << j
					}
				}
				valid := true
				for i := 1; i < r; i++ {
					valid = valid && ((w[i]^w[r-i])&1 == 0)
				}
				expected := materializeProfile(s, w)
				for _, method := range []JohnsonMethod{ComplementPairs, PrunedPairs, SplitPairs} {
					weights := slices.Clone(w)
					p, err := s.CompileProfile(weights, method)
					if method == PrunedPairs && r < 3 || method == SplitPairs && (r < 2 || !valid) {
						if err != ErrLayerMethod {
							t.Fatal(method, r, w, err)
						}
						rejected++
						continue
					}
					if err != nil {
						t.Fatal(r, method, w, err)
					}
					clear(weights)
					checkArithmetic(t, expected, len(x), len(y), rng, p)
					count++
				}
			}
		}
	}
	t.Log("weighted programs", count, "unsupported", rejected)
}

func TestWeightedBases(t *testing.T) {
	rng := rand.New(rand.NewPCG(247, 193))
	for _, method := range []JohnsonMethod{ComplementPairs, PrunedPairs, SplitPairs} {
		start := map[JohnsonMethod]int{ComplementPairs: 1, PrunedPairs: 3, SplitPairs: 2}[method]
		for _, base := range []int64{3, 4, 257} {
			checkPairPrograms(t, method, start, base)
		}
		for _, base := range []int64{3, 4} {
			a, _, _ := plantedLayer(rng, 8, 4, base, 0, 0)
			p, err := CompileJohnsonMethod(a, 70, 70, method)
			if err != nil || p.Base() != uint64(base) {
				t.Fatal(err)
			}
			s := p.Stats()
			adds, mult := 629, 193
			if method == PrunedPairs {
				adds = 589
			}
			if method == SplitPairs {
				adds, mult = 573, 107
				if base == 4 {
					adds, mult = 608, 142
				}
			}
			if s.Additions != adds || s.Multiplies != mult+140 || s.Coefficients != 8 {
				t.Fatal(s, method, base)
			}
		}
	}
}
