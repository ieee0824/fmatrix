package residual

import (
	"math/rand/v2"
	"testing"
)

func TestCoordinateRanges(t *testing.T) {
	rng := rand.New(rand.NewPCG(990, 472))
	for trial := range 175 {
		h, k := 1+rng.IntN(4), 1+rng.IntN(7)
		cols := rng.IntN(2) == 0
		x := make([]float32, h*k)
		for i := range x {
			x[i] = float32(rng.IntN(5) - 2)
		}
		op := Graph{Signed: trial%2 == 0, Span: rng.IntN(h + 1), Radius: rng.IntN(h + 1)}
		g := makeGraph(x, h, k, cols, op)
		all := enumerate(x, h, k, cols, op)
		for j := range k {
			low, high := h, 0
			for _, tree := range all {
				low = min(low, tree.counts[j])
				high = max(high, tree.counts[j])
			}
			if g.lower[j] != int64(low) || g.upper[j] != int64(high) {
				t.Fatalf("trial %d axis %d expected %d..%d, got %d..%d", trial, j, low, high, g.lower[j], g.upper[j])
			}
		}
	}
}

func TestDisconnectedMatches(t *testing.T) {
	// Three unit entries alternate with zeros. Under radius one, none
	// of the units can be linked for free, despite just one value class.
	a := []float32{1, 0, 1, 0, 1}
	small := makeGraph(a, 5, 1, false, Graph{Radius: 1})
	full := makeGraph(a, 5, 1, false, Graph{})
	if small.lower[0] != 3 || small.upper[0] != 5 || full.lower[0] != 1 || full.upper[0] != 5 {
		t.Fatal(small.lower, small.upper, full.lower, full.upper)
	}
	// A potential match in the first coordinate may be impossible
	// because the second coordinate's subtraction rounds.
	g := makeGraph([]float32{1, 1, 1, 0x1p-30}, 2, 2, false, Graph{})
	if g.lower[0] != 2 || g.upper[0] != 2 {
		t.Fatal(g.lower, g.upper)
	}
}
