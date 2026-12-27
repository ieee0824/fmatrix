package striporder

import (
	"math/rand"
	"slices"
	"testing"
)

func validate(t *testing.T, q []int, n, s, g Plan) {
	t.Helper()
	for _, p := range []Plan{n, s, g} {
		if end, ok := p.Size(q); !ok || p.Words != end {
			t.Fatal(q, p, end, ok)
		}
	}
	if s.Step < n.Step || g.Step < n.Step || s.Words > min(n.Words, g.Words) {
		t.Fatal(q, n, s, g)
	}
}

// Enumerate every permutation. For a fixed order the earliest possible
// endpoint is nondecreasing in p. Find the first feasible step by bisection,
// without relying on stripStep, the 2-list heuristic or subset transitions.
func enumerate(t *testing.T, q []int) {
	t.Helper()
	n, s, g, ok := Solve(q)
	if !ok {
		t.Fatal(q)
	}
	validate(t, q, n, s, g)
	expectedN, expectedS := Plan{Step: 257}, Plan{Words: 4097}
	var p Plan
	var visit func(int, int)
	visit = func(i, mask int) {
		if i == len(q) {
			lo, hi := 0, 256
			for lo < hi {
				p.Step = (lo + hi) / 2
				if _, ok := p.Size(q); ok {
					hi = p.Step
				} else {
					lo = p.Step + 1
				}
			}
			p.Step = lo
			p.Words, _ = p.Size(q)
			if p.Step < expectedN.Step || p.Step == expectedN.Step && p.Words < expectedN.Words {
				expectedN = p
			}
			if p.Words < expectedS.Words || p.Words == expectedS.Words && p.Step < expectedS.Step {
				expectedS = p
			}
			return
		}
		for k := range q {
			if mask>>k&1 == 0 {
				p.Order[i] = uint8(k)
				visit(i+1, mask|1<<k)
			}
		}
	}
	visit(0, 0)
	if n.Step != expectedN.Step || n.Words != expectedN.Words || s.Step != expectedS.Step || s.Words != expectedS.Words {
		t.Fatal(q, n, s, expectedN, expectedS)
	}
}

func TestSmall(t *testing.T) {
	rng := rand.New(rand.NewSource(272712))
	for n := 1; n <= 8; n++ {
		q := make([]int, n)
		for trial := range 12 {
			for i := range q {
				if trial < 3 {
					q[i] = []int{1, 2, 127, 128, 255, 256}[rng.Intn(6)]
				} else {
					q[i] = 1 + rng.Intn(256)
				}
			}
			enumerate(t, q)
		}
	}
	for _, q := range [][]int{{1}, {256}, {256, 1}, {255, 2}, {256, 256, 1}, {256, 1, 256, 1, 256}, {252, 251, 234, 52, 2, 1}} {
		enumerate(t, q)
	}
}

func TestEndpoints(t *testing.T) {
	many := func(n, a int) []int { return slices.Repeat([]int{a}, n) }
	for _, tc := range []struct {
		q                                  []int
		step, words, shortStep, shortWords int
	}{
		{append(append(many(2, 256), many(13, 255)...), 1), 255, 4081, 256, 3841},
		{append(many(9, 256), many(7, 1)...), 256, 3841, 256, 3841},
		{append(append(many(8, 256), 255), many(7, 1)...), 255, 4081, 256, 3841},
		{many(16, 256), 256, 4096, 256, 4096},
		{many(16, 1), 0, 16, 0, 16},
		{many(16, 16), 0, 256, 0, 256},
		{append(many(15, 16), 17), 1, 257, 1, 257},
	} {
		n, s, g, ok := Solve(tc.q)
		if !ok {
			t.Fatal(tc)
		}
		validate(t, tc.q, n, s, g)
		if n.Step != tc.step || n.Words != tc.words || s.Step != tc.shortStep || s.Words != tc.shortWords {
			t.Fatal(tc, n, s)
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, q := range [][]int{nil, {0}, {257}, {1, -1}, make([]int, 17)} {
		if _, _, _, ok := Solve(q); ok {
			t.Fatal(q)
		}
	}
	for _, p := range []Plan{{Step: -1}, {Step: 257}, {Order: [16]uint8{0, 0}}, {Order: [16]uint8{2, 0}}} {
		if _, ok := p.Size([]int{1, 1}); ok {
			t.Fatal(p)
		}
	}
}
