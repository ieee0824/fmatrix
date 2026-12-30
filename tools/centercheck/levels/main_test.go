package main

import (
	"fmatrix/factorgrid"
	"math/rand/v2"
	"testing"
)

// Use the production compiler only as the subject under test.
// All witness choices and costs come from the standalone oracle.
func TestLevelBound(t *testing.T) {
	rng := rand.New(rand.NewPCG(8317, 14))
	test := func(e Example) {
		// Both compilers work on distinct physical labels here. Duplicated
		// columns are paid once before the search in the production code.
		unique := func(x []uint64) []uint64 {
			var z []uint64
			seen := make(map[uint64]bool)
			for _, u := range x {
				if !seen[u] {
					z = append(z, u)
					seen[u] = true
				}
			}
			return z
		}
		simple := e
		simple.Rows, simple.Cols = unique(e.Rows), unique(e.Cols)
		simple.Input, simple.Answer = nil, nil
		r := check(simple, false)
		if r.Skip != "" {
			t.Fatal(r.Skip)
		}
		p, err := factorgrid.CompileCentered(e.Rows, e.Cols, e.P, e.Q, e.F, factorgrid.CenterGuided, factorgrid.CenterLimits{})
		if err != nil {
			t.Fatal(e.Name, err)
		}
		if p.CutPrice() > uint64(r.ProjectedCost)+uint64(len(e.Cols)-len(simple.Cols)) || r.ProjectedCost > r.PhysicalCost {
			t.Fatal(e.Name, p.CutPrice(), r.ProjectedCost, r.PhysicalCost)
		}
	}
	for j, e := range examples() {
		golden(j, check(e, false))
		test(e)
	}
	for range 256 {
		mask := (uint64(1) << (1 + rng.IntN(maxBits))) - 1
		side := func() []uint64 {
			v := make([]uint64, 1+rng.IntN(16))
			for i := range v {
				v[i] = rng.Uint64() & mask
			}
			return v
		}
		test(fixture("random", side(), side(), rng.Uint64(), rng.Uint64()))
	}
}
