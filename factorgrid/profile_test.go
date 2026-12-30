package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func materializeProfile(s *Radial, weights []int64) []int64 {
	l := s.l
	masks := layerMasks(l.k, l.r)
	a := make([]int64, len(l.rows)*len(l.cols))
	for i, x := range l.rows {
		for j, y := range l.cols {
			d := bits.OnesCount(uint(masks[x.index()] &^ masks[y.index()]))
			a[i*len(l.cols)+j] = x.scale * y.scale * weights[d]
		}
	}
	return a
}

func TestRadialAPI(t *testing.T) {
	rng := rand.New(rand.NewPCG(245, 42))
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			a, x, y := radialFixture(rng, k, []uint64{5, 11, 3, 7, 4, 2}[:r+1], k%3, r%4)
			m, n := len(x), len(y)
			input := slices.Clone(a)
			s, err := RecognizeRadial(input, m, n)
			if err != nil || s.GroundSize() != k || s.Weight() != r {
				t.Fatal(k, r, err)
			}
			clear(input)
			clear(s.Profile())
			p, err := s.Compile(SubsetSums)
			if err != nil || p.Base() != 0 {
				t.Fatal(err)
			}
			checkArithmetic(t, a, m, n, rng, p)
			weights := []int64{0, math.MinInt64, 0, math.MaxInt64, -1, 5}[:r+1]
			expected := materializeProfile(s, weights)
			b, err := s.CompileProfile(weights, SubsetSums)
			if err != nil {
				t.Fatal(err)
			}
			clear(weights)
			checkArithmetic(t, expected, m, n, rng, b)
		}
	}
	a := []int64{math.MinInt64, -1, -1, math.MinInt64}
	s, err := RecognizeRadial(a, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Compile(SubsetSums)
	checkArithmetic(t, a, 2, 2, rng, p)
	b, err := s.CompileProfile([]int64{2, 1}, SubsetSums)
	if err != nil || b.Stats().Multiplies != 4 {
		t.Fatal(b, err)
	}
	if _, err := s.CompileProfile(nil, SubsetSums); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := s.Compile(255); err != ErrLayerMethod {
		t.Fatal(err)
	}
	if _, err := (*Radial)(nil).Compile(SubsetSums); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := RecognizeRadial(a, 3, 2); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := RecognizeRadial([]int64{-1, 0, 1, 1}, 2, 2); err != ErrSign {
		t.Fatal(err)
	}
	if _, err := RecognizeRadial([]int64{1, 1, 1, 1}, 2, 2); err != ErrJohnson {
		t.Fatal(err)
	}
}
